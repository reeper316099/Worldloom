# Phase 6: packaging, CI, removing the TypeScript code — and the final comparison

**Status:** done. Worldloom is now a Go application. The TypeScript server and the Electron app are gone; the last commit that has them is tagged **`ts-final`**.

## What changed in this phase
- **CI** (`.github/workflows/ci.yml`):
  - **On Linux, macOS and Windows:** the Node-free UI build, `go vet`, all Go tests and a `wails build` of the desktop app. Linux also runs the race detector.
  - **Hidden desktop smoke test:** on macOS and Linux, under xvfb. The app launches without a window and checks the token bridge and the in-process API.
  - **A separate web job:** lint, UI type-check, the block-editor tests, and the Playwright end-to-end suite.
- **Releases** (`release.yml`): on a `v*` tag, `wails build` for macOS (universal: Apple Silicon and Intel), Windows and Linux, attached to a draft GitHub release. Builds are still unsigned (see the README).
- **End-to-end tests** (`e2e/app.spec.ts`): Playwright can't drive the OS webview Wails uses. The suite runs the same Go server and embedded UI in headless Chromium, and `E2E_BROWSER=webkit` runs it in WebKit, the engine behind the macOS app. The desktop shell keeps its own hidden smoke test. All 5 flows pass:
  1. onboarding and spoiler hiding
  2. block-editor editing, rename and continuity
  3. timeline, graph and restart
  4. encryption
  5. world folders
- **Bugs the e2e tests found, all fixed:**
  - single-key shortcuts fired while typing in the block editor;
  - blocks inserted from the `/` menu left the cursor outside the new block;
  - four accessibility problems: contrast of the editor toggle, an invalid `aria-expanded` from the toolbar popup, folder-tree roles, and the label of the New folder button.
- **Removed:**
  - `packages/server`, `packages/shared`, `packages/jsonstore`, `packages/wikisyntax`
  - `apps/desktop` (Electron)
  - the TypeScript starter-world generator
  - the Electron build scripts
  - the TS benchmark scripts

  That's about **7,300 lines of TypeScript**. The starter worlds were already plain files and stay. The spoiler leak suite reads its secrets from a fixture exported once from the old definitions.
- **Scripts:**
  - `npm run dev` starts the Go server alongside Vite (Node is only needed for hot-reload UI work).
  - `npm run build` builds the UI and server with Go.
  - `npm run e2e` rebuilds, then tests.
- **Node dependencies:** the lockfile shrank from 942 to 366 packages. The UI build reads that lockfile and produced a **byte-identical bundle** after the change.
- **Docs:** README, ARCHITECTURE, DATA_FORMAT, SECURITY and SPOILERS now describe the Go app. The Phase 1–3 reports point to `ts-final` for re-running their TypeScript side.

## The whole port in numbers
Each line comes from the phase report named after it. The world is the same 5,000-page, 20,000-edge test world throughout, on the same Mac.

### Speed
| | TypeScript / Electron | Go / Wails | Go vs TS | Phase |
| --- | ---: | ---: | --- | :---: |
| Server start | 1,097 ms | 217 ms | **5× faster** | 3 |
| Open a 5,000-page world (cold disk) | 2,162 ms | 1,994 ms | 1.1× (disk-bound) | 3 |
| First reader search (build the spoiler-safe index) | 1,861 ms | 270 ms | **6.9×** | 3 |
| Search, reader | 17.8 ms | 2.2 ms | **8.1×** | 3 |
| Search, author | 8.6 ms | 2.1 ms | **4.0×** | 3 |
| Page view | 6.85 ms | 0.15 ms | **47×** | 3 |
| Backlinks | 2.07 ms | 0.11 ms | **19×** | 3 |
| Health report | 25.0 ms | 9.8 ms | **2.6×** | 3 |
| Full graph | 33.5 ms | 25.8 ms | 1.3× | 3 |
| Save a page | 11.8 ms | 8.0 ms | 1.5× | 3 |
| Render a rich page (engine only) | 605 µs | 132 µs | **4.6×** | 2 |
| Redact spoilers for search | 291 µs | 2.7 µs | **106×** | 2 |
| Decode a world file | 12.4 µs | 4.8 µs | **2.6×** | 1 |
| Build the web UI | 3.8 s (Vite) | 0.5 s | **7.6×** | 4 |

Two micro-operations were slower in Go and still are, though neither matters at app scale:
- field coercion: 756 ns vs 662 ns
- stable JSON writing: 3.5 µs vs 2.8 µs

### Size and memory
| | TypeScript / Electron | Go / Wails | Go vs TS | Phase |
| --- | ---: | ---: | --- | :---: |
| Desktop app (macOS) | 249 MB | 15.3 MB | **16× smaller** | 4 |
| Download (zipped) | 95 MB | 6.1 MB | **16× smaller** | 4 |
| Memory, app open on the home screen | 344 MB | 207 MB | **1.7× less** | 4 |
| Server memory, idle | 121 MB | 17 MB | **7.3× less** | 3 |
| Server memory, 5,000 pages loaded | 321 MB | 175 MB | **1.8× less** | 3 |
| Standalone server | Node (212 MB) + packages | one 16 MB binary (11 MB stripped) | | 3 |
| Needed to build | Node, npm, 710 MB `node_modules` | Go + Wails CLI (110 cached UI packages) | | 4 |
| Network port opened by the desktop app | 1 (127.0.0.1) | **none** | | 4 |

### Code
| | TypeScript | Go |
| --- | ---: | ---: |
| Back end + desktop shell, source and tests | 7,338 lines (removed in this phase) | 14,729 source + 3,862 test lines (includes the desktop shell and the build/benchmark tools) |

Go spells out what TypeScript packs into one-liners, so line counts are not a fair measure of complexity.

## How compatibility was checked
- **Same data:** an unchanged on-disk format, so worlds, encrypted worlds, revision history, sync state and bundles work in both versions. A cross-version decryption test confirms this.
- **Same answers:** before the TypeScript server was removed, 1,756 API requests across every read endpoint, viewer mode and continuity, plus a scripted edit session, gave identical responses from both servers.
- **Same files:** every starter page re-serializes byte for byte, so saving a page never rewrites what you didn't change.
- **Same safety:** the spoiler leak suite walks every GET route as a reader. It fails on any gated text, and fails if a new route hasn't been reviewed.

## New since the TypeScript version
- **Block editor** (Phase 4): AppFlowy/Notion-style, lossless to Markdown, with a Source view.
- **Nested world folders** (Phase 5): virtual, with drag and drop.
- **No network port** in the desktop app, a hash-verified Node-free UI build, and a long-poll events endpoint.

## Still open
- Signing and notarization of release builds, same as before the port.
- The first CI run on GitHub's Windows and Linux runners happens with this push. Locally, everything here was verified on macOS (Apple Silicon).
- Changing the UI's npm dependencies still needs npm to update the lockfile; building and running don't.
