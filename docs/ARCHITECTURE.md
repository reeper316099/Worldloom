# Architecture

```
go/internal/shared      data model, validation, slugs, the spoiler reveal evaluator, field coercion, APP_NAME
go/internal/jsonstore   storage engine: atomic writes, per-key locks, encryption codec, backups, watcher, migrations
go/internal/wikisyntax  Markdown + wiki extensions (goldmark): render (sanitized), redact, link extract/rewrite, claims
go/internal/server      worlds, pages, search, spoiler filtering, visual tools, import/export, sync, encryption,
                        Lorekeeper link, world folders, and the /api/v1 HTTP API
go/internal/ui          the built web UI, embedded into the binaries
go/cmd/worldloom-server the API + UI as a standalone server (browser use, development, e2e)
go/desktop              the desktop app (Wails v2, OS webview)
go/cmd/webbuild         Node-free UI build: locked npm packages (hash-checked) + esbuild's Go API
apps/web                React 18 UI (TanStack Query, Zustand, TipTap block editor, CodeMirror 6, sigma.js)
starter-worlds          original demo worlds (plain Markdown + JSON) and type packs
e2e                     Playwright tests: the Go server + UI in headless Chromium
```

## Runtime (desktop)
1. `go/desktop` resolves the data folder (`WORLDLOOM_DATA_DIR`, the folder chosen in Settings, or the OS app-data folder), takes the instance lock, unpacks the embedded starter worlds and starts the world manager.
2. The UI and `/api/v1` are served **in-process** through Wails' asset handler, so no TCP port is opened. Every API request still carries a per-launch random bearer token, which the page gets from a Go binding (`window.go.main.Desktop.Config()`).
3. Live updates (`page-changed`, `world-changed`, `folders-changed`, …) are pushed as Wails runtime events; they carry ids only. In a browser (`worldloom-server`) the same events arrive over SSE.
4. Native menus send actions to the page as events; folder pickers, "show data folder" and "change data folder" are bindings. Window geometry is saved in `window-state.json`.

## Server
- `manager.go` owns the data folder: worlds (one `WorldRepo` each; concurrent first opens share one load), settings, starter installs, backup import, encryption (lock/unlock/enable/disable, auto-lock) and **world folders** (`folders.go`, `config/folders.json`; worlds stay flat on disk).
- `repo.go` / `repo_write.go` are the core: page files ⇄ in-memory maps (loaded with a parallel reader), name/alias/redirect resolution with a cache, incremental link index, the BM25 search index (author index + per-viewer reader indexes updated incrementally; scores match MiniSearch), revisions, undo journals, rename with link rewrite, health report and imports. Each repo serializes its operations with one mutex.
- `visibility.go`, `visual.go` and `transfer.go` apply the spoiler model to every read path (see SPOILERS.md). Every route takes a `mode` (`reader` by default, `author` explicitly); `leaks_test.go` walks every GET route as a reader and fails on any gated text, and fails when a new route is not classified.
- All writes go through `jsonstore` (temp file → fsync → rename, per-key lock). Corrupt JSON is quarantined and restored from rolling backups; invalid hand edits are reported with file and line and never replace in-memory state. Saving a page keeps untouched frontmatter byte-for-byte (key order, number and date formatting).

## Frontend
Hash-routed SPA. Content queries are keyed by mode and continuity, so switching spoiler mode refetches from the server. Page bodies are edited in a block editor (`apps/web/src/blockeditor`) that converts Markdown to blocks and back losslessly: any block it cannot round-trip exactly is kept as an editable raw-Markdown block.

## Build / release
`go run ./cmd/webbuild` reads `package-lock.json`, downloads only the UI's production packages from their `resolved` URLs, checks every tarball against the lockfile integrity hash, and bundles the UI with esbuild into `go/internal/ui/dist` (hashed file names). `wails build` (in `go/desktop`) runs that and `syncstarters`, then compiles the app. The release workflow builds macOS (universal), Windows and Linux.

## Performance (`go/internal/server/perf_test.go`, 5,000 pages / 20,000 edges)
Open ≈ 1.4 s (≈ 0.5 s with a warm disk cache), author/reader search ≈ 2 ms, page view ≈ 0.05 ms, backlinks ≈ 10 ms, full graph ≈ 20 ms, health report ≈ 10 ms, save ≈ 10 ms. Comparisons with the TypeScript version are in [go-port](go-port/).
