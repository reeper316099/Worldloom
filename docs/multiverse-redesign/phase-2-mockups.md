# Phase 2: three mockups

Standalone HTML (fonts embedded, no network), invented demo data, same layout in all three. Each shows the Nexus, five universes in five skins, a universe home and a detail page, dark and light. The HTML files live in `scratch/multiverse/` (gitignored); contact sheets are in [mockups/](mockups/): [Nexus Prime](mockups/sheet-a.jpg), [Parallel Skins](mockups/sheet-b.jpg), [Minimal Orbit](mockups/sheet-c.jpg). `mockups/palettes.py` is the palette source and contrast calculator.

## Summary
- One layout, three levels of atmosphere. The layout (dock of emblems on the left, top bar with the Search field, section tabs, content) is identical in every skin and every mockup.
- Five skins, each with its own emblem shapes, texture and header: Prime (deep space), Neon Noir, Blueprint, Retro Future, Paper Cutout, all in dark and light.
- Every text and control pair passes in every skin and theme (numbers below). Nothing in the mockups animates.

## The three directions
| | A. Nexus Prime | B. Parallel Skins | C. Minimal Orbit |
| --- | --- | --- | --- |
| Idea | richest atmosphere | calm shell, strongest per-universe identity | type, thin orbit lines and emblems only |
| Background | static star field and nebula behind everything | flat | flat |
| Cards | glass with an iridescent edge (solid fallback in CSS) | solid; skin decides the edge (neon glow, dashed blueprint frame, offset paper shadow, sunset band) | solid, hairline |
| Skins differ by | palette and emblem | palette, texture, header, edge, heading font | palette and emblem only |
| Nexus | glowing orbit map inside a glass panel | orbit map on a solid panel | bare dotted rings, no panel |
| Display font | Space Grotesk (22 KB) | Sora (34 KB) plus Outfit for Retro Future (32 KB) | Outfit light (32 KB) |
| Body font | Inter (48 KB), all three | | |
| Font weight total | 70 KB | 114 KB | 80 KB |
| Image assets | none (star field is CSS gradients) | none | none |
| HTML size, fonts included | 116 KB | 174 KB | 128 KB |

Decorative vs functional: emblems, the dock, tabs, the Search field, anchors, stats and the orbit positions are functional. Star field, nebula, iridescent edge, header textures (grid, halftone-style paper circles, sunset band) and ring lines are decorative and sit outside reading areas. All decoration has a solid fallback and can be switched off (Plain mode).

## What I saw
- **A** is the most "multiverse" at a glance, and the Nexus reads best here. The cost is a busy page background; it should not carry over to reading pages.
- **B** makes universes feel like separate worlds, and Blueprint and Paper Cutout look distinct even in a thumbnail. Two issues: the Blueprint grid ran behind headings and tabs (I faded it to 38% and it is still the busiest skin), and the paper circles sit behind the stat strip in the header (they are decoration and the stats have a solid box, but it is cluttered).
- **C** is the calmest and the fastest, but at thumbnail size the skins differ only by colour and emblem, which is close to the "colour alone" line the spec forbids; the emblem shapes keep it legitimate.
- Orbit labels cross the ring lines in A and C. The real build should put a small solid label plate behind node names.

## Contrast (computed from the palettes in `mockups/palettes.py`)
16 pairs per skin and theme (text, muted, button text, links, accent, star, control edges, focus ring). All pass: text 4.5:1, edges and focus 3:1. Lowest per set, and text on glass over the strongest nebula tint (Nexus Prime):

| skin | theme | lowest text pair | lowest edge/focus pair | text and muted on glass over nebula |
| --- | --- | --- | --- | --- |
| prime | dark | 4.74 (button text on primary) | 5.37 | 7.37 |
| prime | light | 4.82 (link on panel) | 4.07 | 6.68 |
| noir | dark | 5.89 | 5.14 | 7.26 |
| noir | light | 5.65 | 4.58 | 7.02 |
| blueprint | dark | 6.89 | 6.13 | 7.79 |
| blueprint | light | 5.27 | 3.27 | 6.47 |
| retro | dark | 5.69 | 6.00 | 8.68 |
| retro | light | 4.79 | 4.41 | 6.76 |
| paper | dark | 7.16 | 5.81 | 7.66 |
| paper | light | 4.97 | 4.40 | 5.96 |

One palette needed a fix on the way: Prime's dark primary `#7C5CFF` gave 4.35:1 for button text, so it became `#7254FF` (4.74). Not measured: contrast over the actual pixels of the star field (stars are 1 to 1.5 px dots and no text sits on them), and the other three directions' glass variants (only A uses glass).

## Fonts and licences
Space Grotesk, Sora and Outfit (`@fontsource-variable/*` 5.3.1) and Inter are all SIL OFL 1.1 per their package metadata; I read the `license` field only and have not yet read the full licence texts, which Phase 3 does before anything ships. Latin subset only. The Blueprint skin uses a system monospace stack in the mockups (no font file); I recommend keeping that so we stay at three families.

## Checks run
| Check | Result |
| --- | --- |
| Palette contrast | ran and passed (0 failures after the one fix above) |
| Photosensitivity | the mockups contain no animation, transition or keyframes (searched all three files: 0 hits), so nothing can flash. The portal ring in Phase 7 will be one expanding ring of 300 ms or less, measured then |
| Originality | emblems are plain geometric shapes (circle, hexagon, diamond, rounded square, octagon, shield) with simple line glyphs; no franchise logo, character, costume or known portal look is used or imitated |
| Keyboard, reduced motion, 200% text, performance | not run (mockups only) |
| App code, tests | untouched; no run needed |

## Parity Map
Unchanged, still the 18 rows in [../redesign/PARITY.md](../redesign/PARITY.md). The mockups show only a subset of screens.

## Decisions
- Emblems frame the world's own emoji icon in the real build, so existing worlds keep their chosen icon.
- Skin assigned by a stable hash of the world id; the world's accent colour becomes the skin's primary.

## Recommendation
Mix: **B's skin system and Parallel Skins shell for every universe screen** (it gives the strongest identity with the calmest reading), **A's atmosphere only on the Nexus and on header bands** (star field and nebula on the Nexus, glass and iridescent edge on hero panels and the active item only), and **C's restraint as the rule for reading and data screens** (flat, no texture). That keeps the "hub of worlds" feel at the front door and keeps lore pages readable.

## Problems and risks
- Per-skin extra effects (neon glow, dashed outlines, paper shadows) each need a fallback and a Plain mode override.
- Retro Future's display font means one skin loads Outfit; with Sora as the base that makes 2 display fonts, the allowed maximum.
- Webview support for `color-mix()` and gradient borders is untested here (Chrome only); the real build keeps solid fallbacks.

## Approval List
No change.

## Needs from me
1. Which direction: A, B, C, or my mix?
2. Art: should I draw the emblems, glyphs and ornaments in SVG myself (my recommendation, nothing to download or license), or will you supply art?
3. Anything in the sheets to cut or push further?

## Next phase
Phase 3, foundations: tokens for both themes and all five skins, the skin system with stable-hash assignment, bundled fonts, star field and glass utilities with fallbacks and off switches, the emblem generator and ornament sprite, and an extended contrast and style check script. No screen layouts change.
