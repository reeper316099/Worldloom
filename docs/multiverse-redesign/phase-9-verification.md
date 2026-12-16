# Phase 9: verification

Everything below was run on this machine (macOS, Chrome via Playwright) against the current `main`, demo worlds only. Where something was not tested, it says so.

## Bugs found and fixed in this phase

1. **Header textures sat behind the headings** (real bug from Phase 6b). I wrote the screen-header texture as `background: <texture> bottom / 100% 6px no-repeat`; in CSS the position and size only apply to the last layer of a multi-layer background. Paper Cutout (three circles), Neon Noir and Blueprint (two grids) therefore painted their texture across the whole header, behind the title and buttons. axe could not see it (it reports text over gradients as "unmeasurable"), but the new pixel-contrast test did (contrast as low as 1.0 to 1.6). Fixed with separate longhand properties; Plain mode clears it too.
2. **Retro Future moved the layout** (shifts up to 36 px on the Nexus, universe home and graph screens), because its heading font (Outfit) is narrower than Sora and wraps differently. I removed Outfit: Retro Future keeps its palette, texture, emblem and the biggest corner roundness, but uses the same fonts as the others. Result: no control moves between skins (0 px in all four others and in Retro), and the app is 32 KB lighter with one fewer font licence. If you want Outfit back for Retro, the price is a layout that is not identical to the other skins.
3. **Blur and filter effects that pre-date Multiverse** (rule: never blur or filter): the dialog backdrop used `backdrop-filter: blur(3px)` and two buttons used `filter: brightness()` on hover. Removed; hover feedback is now a ring/glow (shadow). `npm run check:design` now fails on any blur or filter.
4. **Portal ring could strobe if clicked rapidly.** It now plays at most once per 400 ms (2.5 a second at the very most).

## Not fixed, by design (reported)

- The two loading indicators loop forever while something loads: the skeleton shimmer (a slow background-position sweep, which is not one of transform or opacity) and the button spinner (rotation). Both pre-date this redesign, both are off under reduced motion, and neither flashes. `check:design` allow-lists exactly these two.
- Older phase reports mention Outfit; they are history and stay as written.

## Checklist

| # | Check | Result | Evidence |
| --- | --- | --- | --- |
| 1 | Behavior parity: every control on every screen still exists | **PASS** | Control inventory, 2.3.0 vs now, 17 screens: before 895, after 918, **0 removed**, 23 added (the dock's Nexus and universe links, 5 orbit/continue links, the Plain mode checkbox). |
| 2 | Tests | **PASS** | Playwright 82/82 (was 29 before the redesign), vitest 34/34 (was 21), Go vet clean and Go tests ok in 6 packages, typecheck, lint pass. |
| 3 | Contrast of palettes, every skin and theme | **PASS** | `npm run contrast`: all pairs pass in 10 sets, incl. hover fill, status colours, focus ring, text on glass. Lowest text 4.50:1, lowest control edge 3.01:1, lowest text on glass 5.89:1. |
| 4 | Accessibility (axe), every screen x 5 skins x 2 themes | **PASS** | 170 runs, 0 serious or critical violations. |
| 5 | Accessibility in Plain mode, every screen | **PASS** | 17 screens, 0 violations. |
| 6 | Contrast of text over textures, gradients and glass, from real pixels | **PASS** | 410 text lines inside decorated areas (Continue panel, screen headers, banners, cards, orbit map, header bands) on 6 screens x 5 skins x 2 themes. Lowest 4.74:1 (3:1 allowed for large text). Not every pixel of every screen is sampled: elsewhere text is on solid panels and axe measured it. |
| 7 | Layout identical between skins | **PASS** | All 17 screens x 2 themes: largest control shift vs Deep Space 0 px in all four other skins. |
| 8 | Photosensitivity: nothing flashes more than 3 times a second | **PASS** | No flashing keyframes exist. The only fast effect is the portal ring (one 260 ms outline pulse, limited to once per 400 ms = at most 2.5 a second, a thin ring, not a field). No star twinkle, no loops other than the two loading indicators. |
| 9 | Motion rules: only transform and opacity, no blur or filter | **PASS** | `check:design` now enforces it (it fails on a planted `filter: blur`, a width keyframe and an unlisted infinite loop). Allowed extras: one dim (background-colour) fade on dialog backdrops, and the skeleton shimmer. |
| 10 | Reduced motion | **PASS** | Existing test: animations run by default, zero under reduced motion; portal ring absent; map arrival animation off. |
| 11 | Keyboard | **PASS** | Every screen: every tab stop shows a focus indicator and all controls are reachable (e.g. library 35 of 35, graph 70 of 70, edit 87 reached of 82 tabbable). Types and Canon reach 142 of 147 and 128 of 129, the same shortfall as before the redesign (145/140 and 127/126 at baseline). |
| 12 | 200% text size | **PASS** | No screen overflows sideways (all screens). |
| 13 | Window sizes | **PASS** | 800x600, 1366x768, 2560x1440 and 1440x900 at 2x: no screen overflows sideways. At 860 px and below the Nexus map becomes a plain wrapping row. |
| 14 | Plain mode | **PASS** | Stored setting; effects off; survives reload; entering a universe still works (Phase 8 test), plus axe above. |
| 15 | "Never colour alone" for universes | **PASS** | Every universe has its name written next to its emblem, and emblem shapes/glyphs differ; checked in the Nexus test (the name is the visible plate text). |
| 16 | UI never lies | **PASS** | Nexus nodes are real worlds with real page counts; Continue lists real pages; no invented stats or activity. |
| 17 | Performance vs 2.3.0 | **PASS (limits below)** | 7 runs each, fresh Chrome per run: world list ready median 198 ms (2.3.0) vs 209 ms (now). Frame pacing over 2 s on the Nexus: 121 frames, none over 20 ms, worst 18.6 ms, identical in both. Bundle JS 1,689,142 B (2.3.0: 1,676,224, +13 KB), CSS 87,633 B (68,872, +19 KB), fonts +49 KB (Sora), embedded UI 2.2 MB, server binary 18.76 MB (18.59). |
| 18 | Cold start | **UNRESOLVED** | The first run of a batch after a pause takes 1.2 to 2.7 s in the end-to-end suite (about 0.9 s warm). I could not show it is new: I did not measure 2.3.0 cold with the same test. The fresh-browser comparison above (which is cold for the browser but warm for the machine) shows +11 ms. |
| 19 | Platforms: Windows, Linux, Safari/WebKit, packaged desktop app | **NOT TESTED** | Only Chrome on macOS. WebKit/WebView2 rendering of `color-mix()` and gradient borders is untested; fallbacks exist (flat panels). |
| 20 | Screen readers | **NOT TESTED** | Names and roles checked by axe and Playwright role queries only. |
| 21 | Real mid-range laptop | **NOT TESTED** | Timings are from this Mac. |
| 22 | Original work, no franchise imitation; fonts licensed | **PASS** | Emblems, glyphs and ornaments drawn for this project; Inter, Literata, Sora under SIL OFL 1.1, licence text read and listed in THIRD-PARTY-LICENSES.md; no icon packs, kits or animation libraries added. |

## New tests this phase

- `e2e/skins.spec.ts`: axe on every screen x 5 skins x 2 themes (170 runs), layout identity between skins, and Plain mode on every screen.
- `e2e/texture-contrast.spec.ts`: hides the glyphs, photographs the page, and measures the real contrast behind each line of text in the decorated areas.

## What I need from you

Nothing blocking. Say "go" for Phase 10 (docs/DESIGN.md, THIRD-PARTY-LICENSES.md final check, README screenshots, CHANGELOG entry, a ranked "what I'd do next" list, and the interview-style summary). Two quick questions you can answer then: do you want Outfit back for Retro Future (item 2), and should I replace the README screenshots with Multiverse ones from the demo worlds?
