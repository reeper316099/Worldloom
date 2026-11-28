# Phase 4: desktop app without Electron or Node, and the new block editor

**Status:** done.
- `go/desktop` is the Worldloom desktop app, built with [Wails v2](https://wails.io).
- `go/cmd/webbuild` builds the React UI without Node.
- Pages are now edited in an AppFlowy/Notion-style block editor.

## The desktop shell
The Go server from Phase 3 runs **inside** the app. The page talks to `/api/v1` through Wails' in-process asset handler, so **no TCP port is opened**, unlike the Electron version which listened on `127.0.0.1`. Every request still carries a per-launch token. The page gets that token from a Go binding (`window.go.main.Desktop.Config()`), which takes the place of Electron's preload bridge.

What the Electron shell did, and the Go version of each:

| Electron (`apps/desktop`) | Wails (`go/desktop`) |
| --- | --- |
| native menus (File / Edit / View / Window / Help, same shortcuts) | same menus; actions reach the page as Wails events |
| window size and position saved and restored, maximised state | same (`window-state.json` in the app folder) |
| single instance; a second launch focuses the window | `SingleInstanceLock` |
| folder pickers, "Show data folder", choose a data folder and relaunch | `ChooseFolder`, `RevealDataDir`, `ChooseDataDir` bindings |
| live updates over SSE | Wails runtime events (the asset handler can't stream). SSE stays for the browser/dev server, and a long-poll endpoint exists for other clients |
| starter worlds shipped next to the app | embedded in the binary |
| network: every non-local request blocked by the session | nothing remote is loaded. The CSP is `connect-src 'self'` and there is no server to reach |

### Testing it without opening windows
`go/desktop/smoke.sh` launches the real app on a throwaway data folder with `WORLDLOOM_SMOKE_FILE` set. In that mode the window is never shown. The page:
1. loads in WebKit;
2. gets its token through the binding;
3. calls `/worlds` and `/starter-worlds` through the in-process handler;
4. checks that React rendered;
5. reports back to Go, and the app quits.

It passes. `go/desktop/measure.sh` uses the same mode for the numbers below.

## The Node-free web build
`go run ./cmd/webbuild`:
- reads `package-lock.json`;
- works out which locked packages the UI actually needs (production dependencies only: **110 packages**);
- downloads each from its `resolved` URL (https only) and checks it against the lockfile's `integrity` hash;
- caches the tarballs by hash, so later builds work offline;
- unpacks them into `.webvendor/` and bundles the app with **esbuild's Go API**.

Imports from the app resolve **only** from that verified vendor tree. The build also checks esbuild's metafile and fails if any input came from another `node_modules` folder. That guard matters: before it existed, a test build quietly used the repo's own Node install. Output file names are content-hashed, so the long-term cache on `assets/` is safe.

`wails build` runs `webbuild` and `syncstarters` as its frontend step. The final measurement build ran with **no `node` on `PATH`** and succeeded. Node and npm are now needed only to *change* UI dependencies (to update the lockfile), not to build or run the app.

## The block editor
The CodeMirror text editor is replaced by a block editor built on TipTap/ProseMirror, modelled on AppFlowy's editor. AppFlowy's own editor is a Flutter widget and cannot run inside a React UI, so this is a React equivalent.

- **Blocks:** text, headings, bulleted/numbered/to-do lists, quotes, code, dividers, and Worldloom's own blocks:
  - **spoiler**: the gate is picked with the same source/arc picker as the rest of the app, and the block header shows "until Web Novel chapter 120"
  - **continuity**: continuity checkboxes
  - **continuity diff**: side-by-side continuity blocks
  - **DM-only**
  - **callout**
  - **infobox**, **table of contents** and **embed**
- **Slash menu:** type `/` and filter by name (`/spo` finds the spoiler block).
- **Page links:** typing `[[` opens page autocomplete from the server's suggest endpoint. Links show as chips, and so do citations (`{{src: …}}`) and claim markers. Double-click a chip to edit its text; typing `]]` or `}}` turns it back into a chip.
- **Drag handles:** hover a block to get `+` (insert below) and `⋮⋮` (drag to move).
- **Selection toolbar:** bold, italic, strike, code, wrap in a `[[link]]`, web link.
- **Markdown shortcuts** while typing (`## `, `- `, `> `, `**bold**`, …).
- **Source view:** a "Blocks | Source" switch keeps the CodeMirror Markdown editor, with Vim mode and the live preview, for anything you'd rather type by hand.

**Pages are still the same Markdown files.** The converter (`apps/web/src/blockeditor/markdown.ts`) has a round-trip guard: a Markdown block becomes a rich block only if turning it back into Markdown gives exactly the same text. Anything else (tables, footnotes, nested list items, odd spacing) becomes an editable "Markdown" block and is saved as written. The spacing between blocks is remembered too, so opening and saving a page never reflows it.

Tests (`apps/web/test/blockmarkdown.test.ts`):
- all 68 starter pages convert to blocks and back **byte for byte**
- **0 of 201** top-level blocks fall back to raw Markdown
- unusual Markdown is preserved
- nested lists and multi-paragraph quotes the editor creates serialize correctly

Tried by hand in the browser:
- inserted a spoiler block with `/spo`
- linked Orrin Vale with `[[`
- dragged a paragraph and undid it
- switched to Source and back

The saved file differed from the original only by the new block.

### A Phase 3 bug found on the way
Saving through the Go server rewrote parts of page files that hadn't changed:
- it sorted keys inside `fields`
- it wrote `at: !!float 100`
- it quoted dates

Phase 3's comparison only checked API responses, not the files on disk. Now:
- parsing records the key order of nested field maps and saving keeps it;
- whole numbers are written as ints and dates stay unquoted;
- strings that need quoting use double quotes, as the TS writer did.

`TestStarterPagesSerializeIdentically` checks that every starter page re-serializes byte for byte. A test save now changes only `updatedAt`. The full Go suite and the 1,756-request parity check still pass.

## Speed and size
Electron numbers are from Phase 0 or were measured the same way. The Go app was measured with `go/desktop/measure.sh`, median of 5 hidden launches, on the same Mac.

| | Electron + Node | Go + Wails | Go vs TS |
| --- | ---: | ---: | --- |
| App bundle (macOS, arm64) | 249 MB | **15.3 MB** | **16× smaller** |
| Zipped for download | 95 MB | **6.1 MB** | **16× smaller** |
| Memory with the home screen open | 344 MB (4 processes: main, GPU, network, renderer) | **207 MB** (app 115 MB + WebKit content process 92 MB) | **1.7× less** |
| Launch → first API response in the page | n/a (server alone took 1.1 s to start, Phase 0) | **~0.5 s** (1.0 s measured, including a deliberate 0.5 s wait in smoke mode) | |
| Build the web UI | Vite: 3.8 s | webbuild: **0.5 s** warm, 1.8 s with an empty cache (downloads included) | **7.6× faster** warm |
| Build the whole desktop app | `npm run pack` (electron-builder) | `wails build -clean`: **9 s** | |
| What a developer needs to build | Node, npm, 710 MB `node_modules` | Go, Wails CLI (and the 110 cached UI packages, 6 MB) | |
| Web bundle | 1.9 MB | 1.9 MB (2.0 MB raw; includes the new editor) | same |

Wails uses the operating system's webview (WebKit on macOS, WebView2 on Windows, WebKitGTK on Linux) instead of shipping Chromium. That is most of the size difference. Memory for both versions comes from `ps` RSS of the app's own processes. WebKit's small shared networking and GPU helpers aren't counted for Wails, so the real difference is a little smaller than 1.7×.

**Known issue for Phase 6:** the ad-hoc code-signing step rejects files in this iCloud-synced folder ("resource fork, Finder information, or similar detritus not allowed"). This is the same problem the Electron build had. `measure.sh` clears the extended attributes first. Release builds in CI won't run inside iCloud.

## Raw data and how to re-run
- `go/desktop/measure.sh` builds without Node on `PATH`, prints the sizes and runs 5 hidden launches.
- `go/desktop/smoke.sh` runs the hidden end-to-end check.
- `npx vitest run apps/web/test` runs the block-editor conversion tests. They still use Node for now; Phase 6 decides how the UI tests run without it.
