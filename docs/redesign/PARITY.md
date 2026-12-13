# Feature Parity Map

Redesign rule: nothing the app does today may be lost. This map lists every destination, control group, shortcut and menu item, where it lives in the new shell, and the evidence it still works. All checks ran on the demo world only.

**Control inventory (the main proof).** `e2e` cannot click everything, so the 2.2.0 build and the redesign build were both driven through all 17 screens and every interactive element (links, buttons, fields, selects, by role and accessible name) was recorded and diffed.
Result: 890 controls before, 895 after. Exactly **one** was removed: the sidebar button named "Search". Its job (open the command palette) is done by the top-bar jump field ("Open command palette") and `Cmd/Ctrl+K`, both of which were already there or still are. Added: the "Worlds" rail link in the library and the "Editing" crumb on the editor. No Go code, API, data format or desktop shell file changed in the redesign (`git diff a32c316 -- go/` is empty).

| # | Feature | Where it lives now | Evidence |
|---|---|---|---|
| 1 | Worlds library: search, sort, group by category, folders, categories, tags | Library screen | Inventory (library); e2e "world folders: nest, move..." |
| 2 | Create, edit, delete a world; demo worlds; import backup; join synced world | Library screen and dialogs | e2e "first run...", "delete: confirm in the app..."; inventory |
| 3 | World dashboard: customize, pins, explore tiles, recent, progress panel, wiki health, search, random, new page | Dashboard | Inventory (dashboard); screens suite |
| 4 | Page reader: infobox, contents, backlinks, spoiler reveal, rename, compare continuities, edit | Page screen | e2e "first run..." (spoiler hiding, reveal); inventory |
| 5 | Editor: blocks/source, preview, spellcheck, focus, rename, properties, `[[` autocomplete, autosave | Editor screen | e2e "editing: block editor, [[ autocomplete, autosave, rename..." |
| 6 | New page, search results | `/new`, `/search` | Screens suite; inventory |
| 7 | Timeline, graph (PNG/SVG export), trees | Section tabs | e2e "timeline and graph render; restart persists everything"; inventory |
| 8 | Tiers, compare, tier lists (boards) | Section tabs | Screens suite; inventory |
| 9 | Canon (continuities, sources, arcs), types and templates (import/export pack) | Section tabs | Screens suite; inventory |
| 10 | Import/export, share and sync, encryption | Import / Export tab | e2e "encrypted world: encrypt, lock, unlock (UI)..." |
| 11 | Settings: theme, density, spoiler titles, auto-lock, Lorekeeper link, data folder | Settings | Screens suite; inventory |
| 12 | Author / reader (spoiler) mode, continuity picker, progress | Top bar | e2e "first run..."; inventory |
| 13 | Theme system / light / dark, density | Top bar, Settings, palette | Screens suite (both themes); gallery spec (both densities) |
| 14 | Shortcuts: `Cmd/Ctrl+K`, `+P`, `+E`, `+Shift+S`, `G`, `T`, `[`, `]`, `?`, `Esc` | Global | Screens suite "keyboard shortcuts and overlays still work" (K, P, ?, G, T, E); `Shift+S` in e2e "first run" via mode button. `[`/`]` unchanged code, not re-tested |
| 15 | Command palette commands (go home, dashboard, progress, canon, types, new page per type, search all, theme, density) | Palette | Palette code untouched; opens in screens suite |
| 16 | Desktop menu: Worlds home, Settings, Show data folder, Quit, Command palette, Toggle author/reader, Full screen, Keyboard shortcuts | Native menu (Wails) | `go/desktop` unchanged; packaged app hidden smoke test OK. Menu clicks not exercised (no window driven) |
| 17 | Locked worlds, unlock dialog, auto-lock | Library, dialog | e2e encrypted world test |
| 18 | Skip link, keyboard-only use | Global | Layout suite: every control on every screen reached by Tab with a visible focus indicator |

Not reachable from a browser test and therefore not ticked beyond the evidence above: native menu item clicks, full screen, and "Show data folder".
