# Data format

Data dir: `WORLDLOOM_DATA_DIR`, else `%APPDATA%\Worldloom` / `~/Library/Application Support/Worldloom` / `$XDG_CONFIG_HOME|~/.config/Worldloom`.

```
worlds/<slug>/world.json            continuities, sources, arcs, tier systems, progress
worlds/<slug>/schema/entity-types.json
worlds/<slug>/pages/<type>/<slug>.md
worlds/<slug>/relations.json
worlds/<slug>/wiki-imports.json     where wiki-imported pages came from (for updating them); safe to delete
worlds/<slug>/assets/<hash>.<ext>
worlds/<slug>/history/<page-id>/<ts>.json    revisions (+ _tx/ undo journals)
config/settings.json                app settings
config/folders.json                 world folders: { folders: [{id, name, parentId?, order}], worlds: {slug: folderId} }
config/summaries.json               cache for the world cards (page count, % complete); safe to delete, never lists encrypted worlds
backups/                            rolling zips (keep 20) + per-file .bak snapshots
```

A page is YAML frontmatter + Markdown. Keys: `id type title slug icon cover folder aliases redirectsTo status tags categories appliesTo reveal dmOnly fields createdAt updatedAt`.
Hand edits reload live; an invalid edit is reported (file + line) and never replaces the in-memory page. Keep `id` unchanged.

Field values may be wrapped: `{ value, reveal, byContinuity: { <continuityId>: value } }`.

Syntax: `[[Page]]`, `[[Page|label]]`, `[[Page#Section]]`, `[[type:Character/Name]]`, `{{infobox}}`, `{{toc}}`, `{{embed: Page#Section}}`,
`{{src: WN ch 12}}`, `{{claim: confirmed|inferred|theory|retconned}}…{{/claim}}`, `:::continuity{ids="a,b"}`, `:::spoiler{src="wn" at=120}` (or `arc="id"`), `:::diff`.

- `icon` (optional): an emoji shown beside the title.
- `cover` (optional): a built-in cover, `c1` to `c8`.
- `folder` (optional): the page's sidebar folder as a path, such as `Keep/Lower levels`, at most 8 levels. Folders exist because pages name them; an empty folder is remembered only on the device where you made it. Readers see only folders that hold pages visible to them.

`world.json` can also hold `cover`, `homePage` (a page id shown as the welcome section), `featured` (up to 12 pinned page ids), `icon`, `category` (such as `TV show` or `Game`) and `tags`, which organize worlds on the home screen. `skin`, `emblemShape` and `emblemGlyph` hold a chosen look and emblem; leave them out for the automatic ones.

## Type packs & starter worlds

A type pack is JSON: `{ kind: "worldloom-type-pack", name, description, types: [EntityType] }`; import modes: add new only, overwrite same slug, replace all (blocked if pages still use a removed type).
Built-in packs ship inside the server (`go/internal/server/data/packs.json`) and are also in `starter-worlds/type-packs/`.
Starter worlds (100% original content) are plain world folders in `starter-worlds/`; edit them like any world. `go test` checks that every starter page loads, renders without stray directive fences, and re-serializes byte for byte.
`:::dm` blocks and `dmOnly: true` pages are hidden in player view (`player=1`).

World folders are virtual: a world's files never move when you put it in a folder. Deleting a folder moves its worlds and subfolders up one level; nesting is limited to 8 levels.
