# Phase 3: the server

**Status:** done. `go/internal/server` is a complete Go port of `packages/server`, and `go/cmd/worldloom-server` runs it as a standalone binary. It covers:

- **Worlds and pages:** world repos, page files, the file watcher, name/alias/redirect resolution, rename with link rewriting, and undoable transactions.
- **History and health:** revisions with diffs and restore, plus the health report.
- **Spoiler handling:** spoiler-filtered views, hover cards, backlinks and an incremental reader search index.
- **Visual tools:** graph, trees, breadcrumbs, timeline, tier ladders, multi-compare and boards.
- **Import and export:** JSON, Markdown vault, CSV, single-page HTML, whole-world HTML and static site. Import from Markdown/Obsidian, CSV or a JSON backup.
- **Sync:** bundle sync with three-way merge, sealed bundles and folder sync.
- **Encryption:** encrypted worlds with lock, unlock, change passphrase, auto-lock and crash recovery.
- **Lorekeeper link:** loopback-only, as before.
- **Other:** starter worlds, type packs, assets, and the full `/api/v1` HTTP API with the same auth, error shape, CSP and SSE.

A new long-poll endpoint (`GET /api/v1/events/poll`) carries live events for the desktop shell in Phase 4, where EventSource is not available.

On-disk formats are unchanged, so a data folder works with either version. That includes encrypted worlds, revision files, `sync-state.json` hashes and `.worldloom-sync` bundles.

## Compatibility with the TypeScript server
`go/cmd/wlparity` starts both servers on identical copies of the starter worlds and sends each one the same 1,756 requests:
- every read endpoint for every page, in reader, player and author views, for each continuity
- search with operators
- tier ladders at each arc and graph focus
- JSON, CSV and HTML exports
- a scripted editing session: create, invalid input, patch, rename with link rewriting, progress, reveal/undo, settings and delete

Volatile values (random page ids, timestamps, transaction ids and request ids) are normalised. Rendered HTML is compared by structure, with entities decoded and whitespace between tags ignored. Go's sanitizer writes `'` as `&#39;`, so byte-for-byte HTML would never match, and the browser shows the same thing either way.

**Result: 1,756 of 1,756 responses are identical.** That includes search scores, which match exactly (see below).

Getting there found real differences that are now fixed:
- **Search scores.** The Go index scored with plain BM25. It now copies MiniSearch's scoring exactly:
  - document frequency per field
  - field lengths counted as distinct raw tokens
  - MiniSearch's separator rules (tabs and symbols do not split words)
  - the final score multiplied by the number of query terms matched
- **Gated links lost `href="#"`.** bluemonday strips the empty fragment. It is put back after sanitizing.
- **List responses dropped empty `aliases`/`tags`.** Multi-compare wrote `null` where TS leaves a key out.
- **Validation messages** for settings now use zod's wording.

## Tests
All 12 TypeScript server test suites are ported to Go (`*_test.go`, about 2,700 lines) and pass, including with the race detector on:

| Suite | What it covers |
| --- | --- |
| Leak suite | Walks every registered GET route as a reader (608 URLs per pass on the series world, plus search and suggest terms) and checks that no gated text or title appears. A control check proves the secrets really exist in the author export, and a route-classification test fails when a new route is added without a spoiler review. The secrets come from `testdata/leak-fixture.json`, exported once from the TS starter definitions (`go/bench/gen-leak-fixture.ts`) so the suite keeps working after the TS code is removed. |
| API | auth, error shape, path traversal, pages, redirects, rename and undo, revisions, assets, search operators, server-side spoilers, hideTitles, live reload, corruption recovery, concurrent first open |
| Canon | continuity compare, citations, reference integrity, cascades, single primary |
| Encryption | encrypts every file, ids as file names, backup purge, lock/unlock, throttling, restart, tamper detection, passphrase change, interrupted migration, auto-lock, decrypt, delete while locked |
| Sync | bundles, merges, conflicts, deletions, same-title pages, spoiler-free and sealed bundles, folder sync across three devices, encrypted worlds |
| Transfer, visual, Lorekeeper, starters, static UI, page files | as in TS |
| Performance budget | 5,000 pages and 20,000 edges; same budgets as TS |

Porting the tests found three bugs in the Go port, all fixed:
- `SetCanon` could skip the check that blocks removing a source, arc or continuity that pages still use. The new list was decoded into a slice that shared memory with the live world config, which overwrote the old list before the comparison.
- Page files with Windows line endings (CRLF) kept `\r` in the body.
- A data race in the HTTP handler: the request body limit was written to a variable shared by all requests.

| | TypeScript (vitest) | Go (`go test`) |
| --- | ---: | ---: |
| Server test suites (wall clock) | 16.7 s (12 files run in parallel workers; 49.8 s of test time) | 26 s (one process) |

On this machine the TS run currently has 3 failing tests:
- **Two starter-world tests.** The iCloud-synced checkout has `name 2.md` duplicates, and the TS installer copies them into new worlds, where they cause duplicate-id errors. The Go installer skips those copies.
- **The TS performance budget.** The 5,000-page load took 3.5 s against a 3 s budget.

Most of the Go time is the encryption suite. It runs real scrypt and waits out the wrong-passphrase throttle and the auto-lock timer, about 9 s of sleeps.

## Speed
Same benchmark as Phase 0: `wlbench` drives each server over HTTP on a generated world with 5,000 pages and 20,000 relation edges. Each value is the median of 3 runs on the same machine. Timings are p50.

| | TypeScript (Node) | Go | Go vs TS |
| --- | ---: | ---: | --- |
| Server start (process launch → answering) | 1,097 ms | 217 ms | **5.0× faster** |
| First world open (cold disk cache) | 2,162 ms | 1,994 ms | 1.1× faster |
| First reader search (builds the spoiler-filtered index) | 1,861 ms | 270 ms | **6.9× faster** |
| Search, author | 8.6 ms | 2.1 ms | **4.0× faster** |
| Search, reader | 17.8 ms | 2.2 ms | **8.1× faster** |
| Page view (render, infobox, links) | 6.85 ms | 0.15 ms | **47× faster** |
| List 100 pages | 0.92 ms | 0.40 ms | **2.3× faster** |
| Backlinks | 2.07 ms | 0.11 ms | **19× faster** |
| Full graph (5,000 nodes, 20,000 edges) | 33.5 ms | 25.8 ms | 1.3× faster |
| Health report | 25.0 ms | 9.8 ms | **2.6× faster** |
| Save a page (PATCH) | 11.8 ms | 8.0 ms | 1.5× faster |
| Memory, idle | 121 MB | 17 MB | **7.3× less** |
| Memory, 5,000-page world loaded | 321 MB | 175 MB | **1.8× less** |

**Why the first world open is only slightly faster.** Most of that time is the operating system, not the app. Reading 5,000 freshly written files for the first time takes about 1.3 s even in a bare parallel read loop. With a warm disk cache, the Go repo opens the same world in 0.52 s, and parsing all 5,000 pages takes 0.19 s of that. Page files are read and parsed by a worker pool, then indexed in file order so results stay deterministic. The first version read files one at a time and took 9 s, because each `open()` on macOS waits on file scanning.

**Startup.** The TS server zips a launch backup of every world before it starts answering. Go now waits 20 seconds and then writes that backup in the background. An earlier Go run that zipped first showed a 1.0 s first world open, but only because the zip had just read every file into the disk cache.

Optimisations found with profiling during this phase:
- a cache from link name to page, reset whenever titles, aliases or entity types change
- cached insertion order (Go maps are unordered, and ordering is kept identical to TS's `Map`)
- precomputed sort keys for listings (2.3 ms → 0.26 ms)

## Size
| | TypeScript | Go |
| --- | ---: | ---: |
| What you need to run the server | Node (212 MB) + `node_modules` (710 MB in the repo; 14 runtime packages for the server alone) | **one 16.1 MB binary** (11.3 MB stripped with `-ldflags "-s -w"`) |
| Bundled server (`esbuild`, for comparison) | 3.3 MB of JS plus Node | n/a |
| Source lines (excluding tests) | 3,486 | 9,394 |
| Test lines | 1,695 | 2,733 |

The Go code has more lines because `gofmt` puts one statement per line and Go spells out error handling. The TS code packs a lot into long one-liners. Byte for byte the difference is smaller. The Go binary includes everything: the YAML parser, Markdown renderer, sanitizer, search index, crypto and HTTP server.

## Raw data
- Benchmarks: [data/go-server-1.json](data/go-server-1.json), [data/go-server-2.json](data/go-server-2.json), [data/go-server-3.json](data/go-server-3.json), compared against the Phase 0 `ts-baseline-*.json`.
- Parity: [data/phase3-parity.json](data/phase3-parity.json).
- Test log: [data/phase3-tests.txt](data/phase3-tests.txt).

Re-run everything with `go/bench/run-phase3.sh`. The parity harness needs the bundled TS server (`go/bin/ts-server.mjs`, see Phase 0).

> The TypeScript side of these benchmarks was removed in Phase 6; check out the `ts-final` tag to re-run it.
