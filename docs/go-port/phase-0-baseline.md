# Phase 0: plan and TypeScript baseline

**Status:** done. This phase adds the plan ([PLAN.md](PLAN.md)), the Go module in `go/`, and `wlbench`, one benchmark tool that drives either server over the same HTTP API with the same synthetic world. It also records the numbers the Go version will be compared against.

There is no Go server yet, so there is nothing to compare in this phase. Every later report compares against the tables below.

## How it was measured
- **Machine:** Apple Silicon Mac (arm64), macOS. Node 22.15, Electron 34.5.8.
- **Workload:** `wlbench` writes the same world as `packages/server/test/perf.test.ts`: 5,000 character pages, 20,000 relation-field edges, 10,000 body links, and a heading and a spoiler block on every page. Progress is set so about half of the spoiler blocks are hidden in reader mode.
- **TypeScript server:** `packages/server/src/dev.ts` bundled with esbuild and run with plain `node`, which is the same code Electron runs inside its main process. Starting through `npx tsx` instead adds roughly 2 s of transpiling, so I didn't use it.
- **Runs:** 3, reported as medians. Raw JSON is in [data/](data/).

## TypeScript baseline (5,000 pages)
| Metric | Value |
| --- | --- |
| Process start → API ready | 1097 ms |
| First request (opens and indexes the world) | 2162 ms |
| First reader-mode search (builds the spoiler-filtered index) | 1861 ms |
| Memory, idle after start | 121 MB |
| Memory, world loaded and exercised | 321 MB |

| Request (warm) | p50 ms | p95 ms |
| --- | --- | --- |
| search (author) | 8.6 | 11.0 |
| search (reader) | 17.8 | 19.6 |
| page view (reader) | 6.9 | 9.6 |
| list pages (100) | 0.9 | 1.7 |
| backlinks | 2.1 | 2.6 |
| graph (all) | 33.5 | 46.3 |
| health report | 25.0 | 33.7 |
| save page (PATCH) | 11.8 | 16.8 |

## TypeScript size baseline (macOS arm64)
| Artifact | Size |
| --- | --- |
| `Worldloom.app` (unpacked) | 249 MB |
| …of which the Electron framework | 240 MB |
| Compressed download (zip of the .app) | 95 MB |
| `apps/desktop/dist` (our own JS, UI and starter worlds) | 5.2 MB |
| `node_modules` (dev install) | 711 MB |
| Source lines (TS/TSX, excluding tests) | ≈7,500 |

The download is almost entirely Electron itself. Worldloom's own code is about 5 MB of it.

## Note about the project folder
The project lives under `~/Desktop`, which iCloud "Desktop & Documents" syncs. That explains files like `brinemouth 2.md`, `relations 2.json` and `desktop 2.cjs` appearing on their own: iCloud makes conflict copies. It also explains `node_modules` binaries going missing (iCloud evicts files to save space) and the `codesign` failure during packaging (iCloud adds extended attributes). None of this is caused by the code. Moving the repo out of `~/Desktop`/`~/Documents`, or excluding it from iCloud, avoids it. I haven't deleted the duplicate files.
