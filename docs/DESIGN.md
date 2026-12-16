# Design ("Multiverse")

Worldloom is a hub of universes. The home screen, the **Nexus**, is a map of your worlds; each world ("universe") wears one of five looks, called skins, and keeps its own emblem. Everything else (the shell, the controls, the layout, the behaviour) is shared and never changes between skins. Dark is the default theme; light is designed to the same standard. This replaces "Atlas" (2.3.0). How it was chosen and checked: [multiverse-redesign/README.md](multiverse-redesign/README.md).

## Priorities

1. Don't break anything.
2. Clear and usable.
3. Good looking.
4. A little delight.

## The metaphor, and what is real

Only real things get a multiverse name. Plain labels always come first; the flavour is a quiet subtitle. Full table: [multiverse-redesign/METAPHOR-MAP.md](multiverse-redesign/METAPHOR-MAP.md).

| Worldloom | Multiverse | Label you see |
| --- | --- | --- |
| Library | Nexus | The Nexus, "Every universe, one map" |
| World | Universe | its own name |
| Locked world | Sealed universe | lock emblem |
| Pinned pages | Anchors | Pinned, "Anchors" |
| Links and backlinks | Threads | What links here |
| Graph, Timeline, Canon, Settings, Search | Constellation, Chronicle, the rules, Constants, Jump | the plain name plus a flavour line |

Not built because there is no real data behind them: bridges between worlds, a "void" for deleted things, branching history.

## Layout

- **Rail (left):** brand, the **universe dock** (the Nexus plus the eight most recently edited universes, as emblems), then the current world, New page, the page tree and page types. In the library: Worlds and Settings. Below 900 px it shrinks to icons.
- **Top bar:** breadcrumbs, continuity picker, progress, the jump field (Ctrl/Cmd+K: pages, commands and "Jump to a universe"), author/reader switch, theme, settings.
- **Section tabs:** Overview, Timeline, Graph, Trees, Tiers, Compare, Tier lists | Canon, Types, Import / Export.
- **Screen header:** a small ornament and label, the title, a one-line flavour subtitle, and a thin skin-texture strip under it.
- **Nexus:** an orbit map (the five most recent universes on the inner ring, the next seven on the outer ring, every name on a solid plate), a Continue panel (the last universe you worked in and its three latest pages), then the full library (folders, filters, create, join, import) unchanged.

## Skins

Five looks, each with a dark and a light palette, a texture and a corner roundness (`--skin-radius`): **Deep Space** (the default and the Nexus), **Neon Noir**, **Blueprint**, **Retro Future**, **Paper Cutout**. A universe's skin comes from a stable hash of its id (`skin.ts`), so it never changes between launches and nothing is stored. A skin swaps only colour, texture and panel roundness: fonts, spacing, layout and controls are identical (`e2e/skins.spec.ts` fails if any control moves between skins). A world's own accent colour still applies on top, re-shaded to read in every skin.

Each universe also gets an emblem from its id: a frame shape (6) and a line glyph (8), so universes are told apart by shape and name, never by colour alone. Sealed universes show a lock.

## Atmosphere

Optional effects, all static, all with a flat fallback, all off in **Plain mode** (Settings), under a high-contrast preference and in forced-colours mode:

- a star field and nebula wash on the Nexus map only,
- glass panels with an iridescent edge (Continue panel, universe cards),
- the skin texture on banners and as a strip under screen headers.

Rule: text you read or enter data into sits on a solid panel. Textures never sit behind paragraphs, forms or tables. `e2e/texture-contrast.spec.ts` measures the real contrast behind every line of text in the decorated areas.

## Files

| File (in `apps/web/src`) | Holds |
| --- | --- |
| `tokens.css` | Sizes, radii, shadows, timings and the colours that never change with theme or skin. May hold literal colours |
| `skins.css` | The 10 palettes (5 skins x dark and light). May hold literal colours |
| `components.css` | The component kit and every state |
| `styles.css`, `screens.css`, `shell.css` | Screen layout, the screen-header pattern, rail, top bar and tabs |
| `atmosphere.css` | Star field, glass, iridescent edge, header texture, and their off switches |
| `kit.css` | Universe tile and card, header band, dock, Nexus, skin roundness and texture on screens |
| `motion.css`, `motion.ts`, `portal.ts` | Animation, the reduced-motion switch, the portal ring |
| `skin.ts`, `emblem.ts`, `accent.ts` | Skin assignment, emblem generator, accent shading |
| `components/Emblem.tsx`, `Ornaments.tsx`, `Universe.tsx`, `Nexus.tsx`, `Shell.tsx` | Emblem and ornament drawing, universe pieces, the Nexus, rail and dock |
| `gallery.tsx` | Development-only gallery of every component, skin and Plain mode (never shipped) |

Import order: tokens, skins, components, styles, shell, screens, atmosphere, kit, motion.

## Tokens

- **Spacing:** the fixed scale 0, 1, 2, 4, 6, 8, 12, 16, 20, 24, 32, 40, 48, 56, 64, 72, 80 px. `npm run check:design` fails on any other padding, margin or gap, and on any literal colour outside `tokens.css` and `skins.css`.
- **Type:** Inter for the interface and reading, Sora for headings and big numbers, Literata as the optional serif reading font. All bundled; nothing loads from the network. Sora and Inter and Literata are SIL OFL 1.1 ([THIRD-PARTY-LICENSES.md](../THIRD-PARTY-LICENSES.md)).
- **Surfaces, lowest first:** `--sidebar`, `--bg`, `--surface`, `--surface-2`, `--surface-3` (also the hover fill). Edges: `--border` (decorative) and `--border-strong` (controls, 3:1 or better).
- **Meaning:** `--primary` (accent text and lines), `--primary-fill` with `--on-primary` (filled buttons), `--primary-soft`, `--secondary`, `--accent`, `--star`, `--focus` (focus ring), `--success`, `--warning`, `--danger`.
- **Depth:** `--shadow-xs` to `--shadow-xl`; borders do most of the work.

## Motion

Only transform and opacity (plus one backdrop fade and the skeleton shimmer), 220 ms at most, played once, never fading text in from transparent, never animating layout. No blur, no filters, nothing loops except the two loading indicators, nothing flashes. The portal ring when a universe opens is one 260 ms outline pulse, at most once per 400 ms. Reduced motion switches all of it off; Plain mode also drops the portal and the texture. `npm run check:design` enforces these rules in CSS.

## Why the decisions

- **A world's colour is adjusted, never replaced.** `accent.ts` moves only its lightness until it reads on every background of every skin.
- **One shell, five skins.** Skins are cheap to add or drop because they change no layout, and a layout-identity test proves it.
- **Meaning is never colour alone.** Emblem shape and the written name tell universes apart; a switched-off chip is dashed and struck through.
- **No icon pack, no UI kit, no animation library.** Icons, emblems and ornaments are drawn for this app.
- **Fallbacks everywhere:** `color-mix()` only inside `@supports`, with a flat value first; view transitions are optional.
- **Fonts:** Retro Future once used a different heading font, but it made headings wrap differently and shifted the layout, so every skin uses the same fonts.

## Checks

`npm run check:design`, `npm run contrast` (every text, edge, focus and glass pair for every skin and theme), unit tests for contrast and skin assignment, the dev gallery tested with axe (5 skins, 2 themes, 5 accents, 2 densities, Plain), a screen suite, keyboard, large-text and window-size suites, `e2e/skins.spec.ts` (axe on every screen in every skin, layout identity, Plain mode), `e2e/texture-contrast.spec.ts` (pixel contrast) and `scripts/control-inventory.cjs` (feature parity between two builds). Results: [multiverse-redesign/phase-9-verification.md](multiverse-redesign/phase-9-verification.md).
