# Design ("Atlas")

Worldloom should feel like a well-made reference book crossed with a notes app: warm, editorial, calm for long sessions. Dark is the default theme; light is designed to the same standard. This replaces the earlier "Lantern" design. How the direction was chosen: [redesign/DIRECTIONS.md](redesign/DIRECTIONS.md).

## Priorities

1. Don't break anything.
2. Clear and usable.
3. Good looking.
4. A little delight.

## Layout

- **Rail (left):** brand, the current world, New page, the page tree and page types. In the library it holds Worlds and Settings. Below 820 px it shrinks to icons.
- **Top bar:** breadcrumbs, continuity picker, progress, the jump field (opens the command palette), the author/reader switch, theme, settings.
- **Section tabs:** one tab per tool of a world: Overview, Timeline, Graph, Trees, Tiers, Compare, Tier lists | Canon, Types, Import / Export.
- **Page header:** every inner screen starts with a small label (Explore, Analyze, Manage, Application, Find), a serif title, and its own controls on the right.

## Files

| File (in `apps/web/src`) | Holds |
| --- | --- |
| `tokens.css` | Design tokens: colours, sizes, radii, shadows, timings. The only file allowed to hold literal colours |
| `components.css` | The component kit and every state (hover, active, focus, disabled, busy, error) |
| `styles.css` | Screen-specific layout |
| `shell.css` | Rail, top bar, section tabs, breadcrumbs |
| `screens.css` | Page header pattern and per-screen polish |
| `motion.css`, `motion.ts` | Animation and the reduced-motion switch |
| `accent.ts` | Turns a world's accent into readable shades |
| `components/Icon.tsx`, `Shell.tsx`, `States.tsx` | Line icons; section tabs and breadcrumbs; loading and empty states |
| `gallery.tsx` | Development-only gallery of every component state (never shipped) |

Import order matters: tokens, components, styles, shell, screens, motion.

## Tokens

- **Spacing:** steps of 4 px on a fixed scale (0, 1, 2, 4, 6, 8, 12, 16, 20, 24, 32, 40, 48, 56, 64, 72, 80). `npm run check:design` fails on any other padding, margin or gap, and on any literal colour outside `tokens.css`.
- **Type:** Inter for the interface, Literata for headings and reading. Both are bundled; nothing loads from the network.
- **Radius:** 7 px base, with smaller and pill variants.
- **Surfaces, lowest first:** `--sidebar`, `--bg`, `--surface`, `--surface-2`, `--surface-3`. Edges use `--border` (decorative) and `--border-strong` (controls, 3:1 or better).
- **Meaning:** `--primary` (accent for text and lines), `--primary-fill` with `--on-primary` (filled buttons), `--primary-soft`, `--secondary`, `--accent`, `--success`, `--warning`, `--danger`.
- **Fixed tokens:** scrim, tier ink, cover gradients and similar do not change with the theme.
- **Depth:** `--shadow-xs` to `--shadow-xl`, used sparingly; borders do most of the work.

Palette (dark / light): background `#14120f` / `#f4efe3`, text `#ece6d8` / `#28231a`, primary `#e3a85a` / `#8a560f`.

## Motion

Transform only, 220 ms at most, played once, never fading text in from transparent, never animating layout. Existing: screens and lists settle, overlays dim and slide, bars fill, theme crossfades where supported. Added in the redesign: the selected tab's underline draws in, the brand mark settles, the primary button glows on hover, a world's icon lifts on its card, the jump field warms on hover and focus. Everything is off under reduced motion (checked by a test).

## Why the decisions

- **A world's colour is adjusted, never replaced.** `accent.ts` moves only its lightness until it reads on every background.
- **Meaning is never colour alone.** A switched-off chip is also dashed and struck through; disabled buttons are dashed.
- **Tile and type colours are decoration.** The type name is always written next to them.
- **No icon pack, no UI kit.** Icons are a small set drawn for this app, so there is nothing to download or license.
- **Fallbacks:** `color-mix()` is used only inside `@supports`, with a plain value first; view transitions are optional.

## Checks

`npm run check:design`, `npm run contrast` (prints every text and edge pair in both themes), unit tests for contrast, a component gallery tested with axe in two themes, five accents and two densities, and a screen suite, keyboard and layout suite. See [redesign/VERIFICATION.md](redesign/VERIFICATION.md).
