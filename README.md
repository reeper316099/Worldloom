# Worldloom

A local-first desktop wiki builder for deep fictional lore: manhwa / manhua / anime / web & light novels, TTRPG campaigns, your own worlds.

- **Multi-continuity canon** — one page, different truths per continuity (Web Novel vs Anime vs …), with citations and confidence markers.
- **Spoiler protection from your real progress** — gates on pages, blocks, fields, relations, events and tiers; enforced **server-side** everywhere (search, graph, hover cards, exports).
- **Real wiki mechanics** — `[[links]]`, backlinks, aliases/redirects, red links, infoboxes, categories, page history, rename-with-link-rewrite (undoable).
- **Visual lore tools** — relationship graph, hierarchies, parallel-track timeline, power-tier ladders, compare tool, tier-list boards.
- **Private** — no accounts, no telemetry, **zero network calls** (the optional Lorekeeper link is loopback-only and off by default). Worlds are plain Markdown + JSON in your app-data folder, optionally **encrypted** per world.
- **Block editor** — an AppFlowy-style editor with a page icons and covers, a slash menu, a block menu, tables, toggles, an outline, `[[link]]` chips, drag handles and spoiler / continuity / DM blocks, saving to plain Markdown (with a Source view for raw editing).
- **The Nexus** — the home screen is a map of your universes (worlds): the most recently edited sit nearest the middle, a Continue panel takes you back to your last page, and Ctrl/Cmd+K jumps to any universe. Each universe wears one of five looks (Deep Space, Neon Noir, Blueprint, Retro Future, Paper Cutout) picked from its id, with its own emblem; text always sits on solid panels, and every look is contrast-checked in both themes ([details](docs/multiverse-redesign/README.md)).
- **World home pages** — a banner, pinned pages and a welcome page of your own for each world.
- **Bring a wiki with you** — import a Fandom / MediaWiki XML export: infoboxes become fields, redirects become aliases, and you preview before anything is written.
- **Share & sync without a cloud** — spoiler-safe bundles, three-way merges with conflict pages, shared-folder sync, and a Lorekeeper progress link ([details](docs/PRIVACY_AND_SYNC.md)).

| Reader mode (spoilers hidden) | Timeline (one track per continuity) |
| --- | --- |
| ![page](docs/screenshots/page-reader-mode.png) | ![timeline](docs/screenshots/timeline.png) |
| ![dashboard](docs/screenshots/dashboard.png) | ![graph](docs/screenshots/graph.png) |

| The Nexus (home screen) | Dashboard, light theme |
| --- | --- |
| ![the Nexus](docs/screenshots/nexus.png) | ![dashboard in the light theme](docs/screenshots/dashboard-light.png) |

*(Screenshots show the bundled, fully invented demo worlds and a few empty invented ones.)*

## Run it

You need **Go 1.26+** (and the [Wails CLI](https://wails.io) for the desktop app). No Node is needed to build or run Worldloom.

```bash
cd go
go run ./cmd/webbuild                 # build the web UI (downloads the locked UI packages once, checks their hashes)
go run ./cmd/worldloom-server         # API + UI in your browser at the printed port
cd desktop && wails build             # the desktop app (go/desktop/build/bin)
go test ./...                         # unit, API, spoiler-leak, sync, encryption and performance suites
```

For UI work with hot reload (this part uses Node 22): `npm install && npm run dev` runs the Go server on `127.0.0.1:4777` and Vite on `http://localhost:5173`. `npm run e2e` runs the Playwright end-to-end tests in headless Chromium against the Go server.

Open a **demo world** from the Nexus (the home screen), or create your own from a template. Sort worlds into **folders** (folders can be nested) from the sidebar on the home screen, and give each world a category and tags. Inside a world, the sidebar sorts **pages** into nested folders too.

## Where is my data?

`%APPDATA%\Worldloom` · `~/Library/Application Support/Worldloom` · `$XDG_CONFIG_HOME|~/.config/Worldloom` — override with `WORLDLOOM_DATA_DIR` or *Settings → Change folder*. See [docs/DATA_FORMAT.md](docs/DATA_FORMAT.md). Hand-edit any `.md`/`.json` while the app runs; it reloads live and never lets a broken edit overwrite memory.

Backups are zips in `backups/` inside that folder. *Settings → Backups* restores a world from one (never overwriting; you get a copy if it still exists) and deletes old ones.

## Docs

[ARCHITECTURE](docs/ARCHITECTURE.md) · [PRIVACY_AND_SYNC](docs/PRIVACY_AND_SYNC.md) · [DATA_FORMAT](docs/DATA_FORMAT.md) · [WIKI_SYNTAX](docs/WIKI_SYNTAX.md) · [SPOILERS](docs/SPOILERS.md) · [SECURITY](docs/SECURITY.md) · [DESIGN](docs/DESIGN.md) · [CHANGELOG](CHANGELOG.md) · [THIRD-PARTY LICENSES](THIRD-PARTY-LICENSES.md)

## Builds are unsigned

Release builds (macOS universal `.app`, Windows `.exe`, Linux binary) come from the release workflow and are not signed or notarized yet. On macOS right-click the app → Open, or allow it in System Settings → Privacy & Security; if macOS says the app is damaged (a quarantine flag on a downloaded copy), run `xattr -cr /Applications/Worldloom.app` once. Windows SmartScreen will warn (More info → Run anyway). The Linux build needs the system WebKitGTK 4.1 library (`libwebkit2gtk-4.1`).

## History

Worldloom started as a TypeScript/Electron app and was ported to Go in six phases; the reports with speed and size comparisons are in [docs/go-port](docs/go-port/). The last TypeScript version is tagged `ts-final`.

## License / content

Code: MIT. Everything in `starter-worlds/` is original, invented content. Your own worlds live only in your app-data folder.
