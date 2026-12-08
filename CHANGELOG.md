# Changelog

Earlier releases are described on the GitHub Releases page.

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
