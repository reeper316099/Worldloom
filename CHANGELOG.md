# Changelog

Earlier releases are described on the GitHub Releases page.

## 2.5.0: backups and looks (2026-12-30)

- Restore from backup: Settings → Backups lists every backup zip and brings a world back from one, including a deleted world. A restore never overwrites: if the world is still there, you get a copy beside it.
- Backup cleanup: see how much space backups take, delete one, or delete everything older than the newest 1, 3, 5 or 10 of each.
- Pick a world's look and emblem in its edit dialog (or keep the automatic one).
- Each world now shows how much disk space it takes: on its card in the library (and as a "Largest on disk" sort), and on the world's home page with its backups listed separately. The whole-library backups made at launch are shared by all worlds and are not counted.

## 2.4.0: the Multiverse look (2026-12-15)

### The Multiverse look
- The home screen is now **the Nexus**: a map of your worlds ("universes") with the most recently edited nearest the middle, a Continue panel that takes you back to the last world you worked in and its latest pages, and the full library (folders, categories, tags, search, create, join, import) just below.
- Each world gets one of five looks (Deep Space, Neon Noir, Blueprint, Retro Future, Paper Cutout), picked automatically from its id so it never changes, with its own emblem. A world's own accent colour still applies. Layout, controls and behaviour are the same in every look.
- A row of emblems at the top of the sidebar jumps between your most recent worlds; Ctrl/Cmd+K can now "Jump to" any world, including sealed ones (which ask for the passphrase).
- A short ring plays when you open a world (turned off by reduced motion and Plain mode).
- Short flavour subtitles under screen titles (for example "Threads of this universe" under the graph) and a few labels now say "universe" or "the Nexus". Everything else keeps its plain name.
- **Plain mode** (Settings, Appearance): turns off the star field, glass panels, textures and the opening ring. It is saved on this device only.
- New bundled font (Sora, SIL Open Font License) for headings; the interface font is unchanged. No network, accounts or telemetry were added.
- Removed old blur and brightness-filter effects (dialog backdrop blur, button hover brightness).

### Checks
- Accessibility checks on every screen in every look and both themes, a check that no control moves between looks, a check that measures real text contrast over textures and glass, and a check that no control from 2.3.0 was lost (895 before, 918 now, none removed).

### Update an imported wiki
- Import a newer export of a Fandom wiki you already imported and choose "Update pages I imported before": changed articles are updated in place, new articles are added, and nothing is deleted. There is no need to delete the world and start again.
- Pages you edited yourself are kept (or take the wiki's version, if you choose). Pages that are no longer in the export are left as they are, and pages you deleted stay deleted.
- Worldloom remembers which type you chose for each infobox kind, so you do not have to pick them again. Wikis imported before this version are matched by page name, and any page that differs counts as edited, so nothing of yours is overwritten unless you ask.

## 2.3.0: the redesign (2026-12-12)

A new look and layout. Your worlds, files and features are unchanged.

### New layout
- A world's tools are now tabs across the top (Overview, Timeline, Graph, Trees, Tiers, Compare, Tier lists, Canon, Types, Import / Export). The sidebar keeps the page tree and page types.
- The sidebar "Search" button is gone; the search field in the top bar (and Ctrl/Cmd+K) opens the same command palette.
- Breadcrumbs show where you are; every screen starts with the same label and title.

### New look
- A warmer design ("Atlas") in a dark and a light theme: serif headings, amber accent, flat cards with thin borders.
- Your world's own accent colour still applies.

### Motion
- Five small touches: the active tab's underline draws in, the logo settles, the main button glows on hover, a world's icon lifts on its card, the search field warms up. All off if your system asks for reduced motion.

### Fixes and checks
- Large text sizes no longer push the logo over the breadcrumbs or clip the top bar; long data-folder paths wrap in Settings.
- New automated checks: every screen in both themes, keyboard-only use, large text, four window sizes, and a style check for colours and spacing.

## 2.2.0: the glow-up (2026-12-07)

A new look across the whole app. Your worlds and files are unchanged.

### Encryption fixes
- A page file the app cannot read no longer leaves a world half encrypted and impossible to unlock. Encrypting now names the file and changes nothing until it is fixed.
- Two files with the same page ID (such as a copied file) could silently overwrite each other while encrypting or decrypting. Both are now kept.
- On macOS and Windows, a page file whose name differed only in letter case could be deleted while encrypting. It is now kept.
- A world already stuck half encrypted can be unlocked again.

### Faster library
- The list of worlds no longer opens every wiki to draw its cards; a world loads when you open it. A world you have not opened yet says "Open to measure" instead of "% complete".

### New look
- One design for every screen, in a dark and a light theme, with your world's color as the accent.
- A new sidebar and world home page; cards for search results, demo worlds and settings.
- Line icons in place of most emoji buttons.
- The same loading and "nothing here yet" screens everywhere.

### Motion
- Screens, lists, dialogs and notices settle into place; progress bars fill; world stats count up once.
- Switching theme crossfades where supported.
- All of it is off if your system asks for reduced motion.

### Easier to read and use
- Text now meets contrast guidelines in both themes, including timeline names, graph labels and tier labels.
- Graph filters, tree arrows, remove buttons, filter pills, hidden spoilers and gated values now work from the keyboard.
- The open graph follows a theme switch.
- The page types screen fits at 200% zoom.

### Known issues
- Search result previews can show raw page markup.
- Field outlines are faint.
