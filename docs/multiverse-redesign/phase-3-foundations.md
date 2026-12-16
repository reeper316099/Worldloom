# Phase 3: foundations

Direction chosen: my mix. B's skin system for every universe screen, A's atmosphere on the Nexus and header bands only, C's flat restraint on reading and data screens. Emblems, glyphs and ornaments are drawn in SVG for this project.

## What I did

- **Tokens split in two.** `tokens.css` keeps sizes, radii, motion, shadows and the fixed colours. The new `skins.css` holds the palettes: one block per skin and theme (5 skins x dark and light = 10 sets). Same variable names as before, so no component needed to change.
- **Five skins:** Deep Space (default, `prime`), Neon Noir, Blueprint, Retro Future, Paper Cutout. Each also sets a corner roundness (`--skin-radius`) and a texture (`--skin-tex`). Retro Future swaps the display font to Outfit.
- **Skin assignment** (`skin.ts`): a universe's skin comes from a 32-bit FNV-1a hash of its id (slug). Nothing is stored. A test pins two hash values so a future change can't reshuffle everyone's skins. The library and settings wear Deep Space. The app root gets `data-skin` from the open world; any element can carry its own `data-skin`.
- **Fonts:** added `@fontsource-variable/sora` (34 KB) and `/outfit` (32 KB), bundled locally, no network. Both are SIL OFL 1.1; I read the licence text (identical to the shared block already in `THIRD-PARTY-LICENSES.md`) and added both to that file. Display font is now Sora.
- **Atmosphere** (`atmosphere.css`): `.atm-space` (static star dots and a nebula wash), `.glass`, `.iri-edge` (iridescent border) and `.hdr-tex` (skin texture on a header band). All are static: no animation, blur, filter or backdrop-filter. Each has a solid fallback first and turns off under `html[data-plain]`, `prefers-contrast: more` and forced colours. The `data-plain` switch is wired in CSS; the setting that sets it is on the Approval List.
- **Emblems** (`emblem.ts`, `components/Emblem.tsx`): 6 frame shapes x 8 line glyphs, picked by hash from the universe id, plus `lock` and `nexus` glyphs. Shape plus name tells universes apart, not colour.
- **Ornament sprite** (`components/Ornaments.tsx`): 9 original line drawings (ring, orbit, constellation, rift, star, planet, portal, thread, anchor), mounted once at the app root.
- **Focus ring** is now its own `--focus` colour per skin, checked at 3:1.
- **Scripts:** `scripts/skin-palettes.mjs` reads `skins.css`; `scripts/contrast-report.mjs` now checks every text, status, edge, focus and glass pair for every skin and theme; `check:design` allows literal colours in `skins.css` as well as `tokens.css`. `test/contrast.test.ts` runs the same checks per skin; new `test/skin.test.ts`.

## What I found

- The mockup status colours failed in some skins (26 pairs: green on light backgrounds, red on a few dark panels). I changed them: light success `#146B44`, light danger `#B4233F`, dark danger `#FF7A8E`.
- Light-theme `secondary`/`accent`/`star` failed on the rail background in 4 of 5 skins (lowest 3.97:1). I darkened them until every background passed.
- World accent shading (`accent.ts`) now checks against the backgrounds of all five skins (20 dark, 17 light), so a world's custom accent reads in whichever skin it lands in.
- Light-theme control edges are close to the line: lowest 3.00:1 (Blueprint light, edge on the rail). It passes, with no margin.

## Numbers (real runs)

- Contrast report: all pairs pass in all 10 skin/theme sets. Lowest text 4.52:1 (Neon Noir light, star on the rail). Lowest edge or focus 3.00:1. Text on glass over the strongest nebula tint: lowest 6.08:1.
- `typecheck`, `lint`, `check:design` pass. Vitest 34/34 (was 21).
- Playwright 33/33 (32 + the wiki-update spec), including axe, keyboard-only, 200% text and window-size checks, on the new palette.

## Not done / not verified

- No screen uses the new atmosphere, emblems or ornaments yet; that is Phases 4 to 6. The one visible change right now is the new palette (Deep Space) and fonts on every screen.
- WebKit and WebView2 rendering of `color-mix()` and gradient borders not tested (fallbacks exist).
- Contrast of text over real star-field pixels is not measured; the plan keeps text off the stars.

## What I need from you

Nothing blocking. Say "go" for Phase 4 (component kit and the dev-only component and skin gallery).
