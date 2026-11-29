# Go port plan

Goal: replace Electron + Node with Go, keep every feature and the on-disk format, and add virtual folders for worlds. Each phase ends with a report in this folder (`phase-N-*.md`) that says what changed and how much faster and smaller the Go version is than the TypeScript one.

## Decisions
- **Desktop shell:** [Wails v2](https://wails.io) with the OS webview (WebKit on macOS, WebView2 on Windows, WebKitGTK on Linux), so no bundled Chromium.
- **UI:** the existing React app in `apps/web` is kept. It is bundled by **esbuild's Go API**, and npm packages are downloaded straight from the registry by a small Go tool (`go/cmd/webbuild`) that checks the lockfile hashes. Node is not needed to run or build the app.
- **API:** the same `/api/v1` HTTP contract. Inside Wails the API is served in-process through the asset handler: no TCP port is opened and requests still carry the per-launch token. Live updates use long-polling there (SSE is kept for browser/dev mode).
- **Data format:** unchanged, so worlds created by either version open in the other, including encrypted worlds, bundles and sync files.
- **Folders for worlds:** virtual. Worlds stay flat on disk; nested folder membership lives in `config/folders.json`.
- **Page editor (added during Phase 3):** the CodeMirror Markdown editor is replaced by an AppFlowy/Notion-style block editor built in React on TipTap/ProseMirror: slash menu, drag handles, `[[link]]` chips with autocomplete, and spoiler/continuity/DM/callout blocks as real blocks. AppFlowy's own editor is a Flutter widget and cannot run in the React UI, so it is the model, not the component. Pages are still saved as the same Markdown files, and a "Source" toggle keeps raw Markdown editing (with Vim mode) for anything the block view can't express.
- **Repo:** Go code lives in `go/` beside the TypeScript code. The TS version is the benchmark baseline until the last phase, which deletes it.

## Phases
| Phase | Scope | Done when |
| --- | --- | --- |
| 0 | Plan, Go module skeleton, `wlbench` (one benchmark tool that drives either implementation over HTTP), TypeScript baseline numbers | baseline report written |
| 1 | `shared` (schemas, slug, reveal evaluator, field coercion) and `jsonstore` (atomic writes, per-key mutex, codec/encryption, backups, watcher, migrations, instance lock) | ported unit tests pass |
| 2 | `wikisyntax`: wiki links, directives (spoiler/continuity/dm/diff/callout), claims, citations, toc/infobox/embed, sanitizer, link extract/rewrite, redact | tests pass, and the starter worlds render to equivalent HTML |
| 3 | Server: manager, repo, search, visibility, infobox, visual tools, transfer, sync, encryption, Lorekeeper link, all routes | ported API and leak suites pass; the same black-box HTTP parity script passes against both servers |
| 4 | Wails desktop shell, menus, window state, single instance, token bridge, Node-free web build, AppFlowy-style block editor | the app runs from `wails build`, with no Node anywhere; Markdown round-trips losslessly through the block editor for every starter page |
| 5 | Virtual nested folders for worlds (API + UI) | tests and an e2e check pass |
| 6 | Packaging for 3 OSes + CI, e2e against the Go app, remove the TypeScript/Electron code, final docs | done: see phase-6-final.md |
