# Phase 5: nested folders for worlds

**Status:** done. Worlds can be sorted into folders, and folders can go inside folders.

## How it works
Folders are **virtual**. Every world stays in `worlds/<slug>` on disk, exactly as before, so sync, backups, encryption and older versions of the app are unaffected. The folder tree, and which world sits in which folder, live in one file, `config/folders.json`:

```json
{
  "schemaVersion": 1,
  "folders": [
    { "id": "f_36915a285c56", "name": "Series", "order": 0 },
    { "id": "f_43b6e5d26326", "name": "Manhwa", "parentId": "f_36915a285c56", "order": 0 }
  ],
  "worlds": { "the-ashen-ascent": "f_43b6e5d26326" }
}
```

The file is written atomically with backups, like every other config file.

**Rules**
- A folder can't be put inside itself, directly or further down.
- Nesting is capped at 8 levels.
- Names are 1–80 characters.
- Deleting a folder moves its worlds and subfolders up one level. **It never deletes a world.**
- Deleting a world removes it from its folder.
- Worlds deleted outside the app are simply left out of the folder view.
- Locked encrypted worlds keep their folder. The folder file holds only slugs and your folder names, never world content.

## API
| Route | What it does |
| --- | --- |
| `GET /api/v1/folders` | the tree plus world placements |
| `POST /api/v1/folders` `{name, parentId?}` | create (new folders go last among their siblings) |
| `PATCH /api/v1/folders/{id}` `{name?, parentId?, order?}` | rename, move (`parentId: ""` = top level), reorder |
| `DELETE /api/v1/folders/{id}` | delete; contents move up |
| `PUT /api/v1/worlds/{w}/folder` `{folderId \| null}` | move a world (`null` = no folder) |
| `POST /api/v1/worlds` `{…, folder}` | create a world straight into a folder |

`GET /worlds` now includes each world's `folder`. The new GET route is classified "safe" in the spoiler leak suite: it carries only your own folder names. The route-classification test enforces that every GET route is reviewed this way.

## UI (home screen)
- **A folder sidebar:** All worlds, Unfiled, and the nested tree with expand/collapse and world counts that include subfolders. The open/closed state is remembered.
- **Drag and drop:** drag a world card onto a folder (or onto Unfiled to take it out); drag a folder onto another folder to nest it.
- **"Move to…" menu** on every world card, for keyboard and screen-reader use.
- **New folder:** inside the selected folder, opening straight into rename mode with the name selected.
- **Rename:** double-click, or the ✎ that shows on hover. 🗑 deletes, after a confirmation that says no world will be deleted.
- **Navigation:** breadcrumbs and subfolder cards above the worlds of the folder you're in.
- **New worlds** are created in the folder you're viewing.
- **Demo worlds** move below your own worlds once you have some.

## Tests
`TestWorldFolders` (Go) covers:
- create, nest, move and rename
- rejection of cycles, self-parenting, nesting deeper than 8 levels, empty names, and unknown folders or worlds (including a path-traversal slug)
- deleting folders moving contents up, with no world deleted and world folders untouched on disk
- deleting a world clearing its placement
- creating a world into a folder
- placements surviving an app restart, including a locked encrypted world

Tried by hand in the browser:
- dragged a world onto a folder
- opened a folder (breadcrumb and subfolder card)
- expanded the tree
- created and renamed a subfolder

That pass found two small UI bugs, both fixed:
- the name field didn't select its default text, so typing added to "New folder";
- the empty-folder message showed even when the folder had subfolders.

The full Go suite, the 1,756-request TS/Go comparison and the web tests still pass.

## Speed and size
The TypeScript version had no folders, so there is nothing to compare speed against. What the feature costs:

| | |
| --- | ---: |
| `GET /folders` with 204 folders, 5 levels deep | 0.46 ms |
| `GET /worlds` (now with folder info) | 0.46 ms |
| Move a world / rename a folder (atomic write and backup) | ~13 ms |
| `folders.json` with 204 folders | 18 KB |
| Go code (`folders.go`) | ~280 lines |
| UI code (`FolderTree.tsx` + home screen) | ~210 lines |
| Web bundle | 2.0 MB, about the same (+~6 KB) |
