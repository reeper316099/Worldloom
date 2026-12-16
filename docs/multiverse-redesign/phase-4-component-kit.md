# Phase 4: component kit and gallery

## What I did

- **New kit pieces** (`components/Universe.tsx`, `kit.css`), all using invented demo data in the gallery and real data from callers later:
  - `EmblemTile`: emblem with the name always written under it (dock and Nexus use this). Sealed worlds get the lock glyph.
  - `UniverseCard`: glass card wearing the universe's own skin, one link for the whole card, name, optional tagline, skin badge, "Sealed" badge, and real counts only (a stat is left out if unknown).
  - `Band`: header band with title, optional ornament and actions, skin texture on its right third.
  - `.anchor-chip` for pinned pages.
- **Existing components kept as they were**: buttons, fields, callouts, tabs, rail, dialogs, menus, tables. They already read the shared variable names, so they re-skin by themselves.
- **Gallery** (`apps/web/gallery.html`, dev only, never bundled) now has: a Skin switcher (all 5), a Plain switch, a universe kit group, an atmosphere group, every emblem frame and glyph, the ornament set, and all five skins side by side. It loads the real skin, atmosphere, kit and font files.
- **Gallery test** (`e2e/gallery.spec.ts`): axe on 54 combinations: 5 skins x 2 themes x 5 world accents (50), plus compact density in 2 themes, plus Plain mode in 2 skins.

## What I found

- The first run failed 10 of 54: danger and accent text on the hover fill (`surface-3`) in Blueprint dark and Retro Future dark (as low as 3.92:1). My Phase 3 contrast report didn't check that background. Now it does, and the check and the unit test include it.
- To fix, I lightened or darkened `secondary`, `accent`, `star`, `border-strong` and the shared status colours until every pair passes on all five backgrounds in every skin. Lowest text now 4.50:1 (Retro Future dark accent on hover fill); lowest control edge 3.01:1 (Blueprint light).
- The glass border gradient tinted the whole card muddy at 78% fill. I raised the fill to 92% and the contrast report now measures worst case against each of the three gradient colours: lowest text on glass 5.89:1.
- Long names wrap inside the emblem tile instead of overflowing (checked in the gallery with a 36-character name).

## Numbers (real runs)

- Gallery axe: 54/54 pass after the fix (10 failed before).
- Contrast report: all pairs pass in all 10 skin/theme sets. Vitest 34/34; typecheck, lint, check:design pass.
- Full Playwright: 75/75 (21 screen, layout and keyboard tests + 54 gallery). Bundle: JS 1,679,772 B (was 1,676,224), CSS 83,077 B (was 68,872): +3.5 KB JS, +14 KB CSS, mostly the two skin-colour tables and the kit.

## Not verified

- Hover state of `UniverseCard` by eye in each skin (lifts 2 px; motion polish is Phase 7).
- WebKit and WebView2 rendering.

## What I need from you

Nothing blocking. Say "go" for Phase 5 (shell and Nexus: dock and switcher, Jump search, orbit map, continue panel, portal transition).
