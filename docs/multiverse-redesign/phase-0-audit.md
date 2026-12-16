# Phase 0: audit, mood study, metaphor map

## Summary
- Audited Worldloom 2.3.0 (`main`, v2.3.0) on a new local branch `multiverse`. No app file changed; only these docs were added.
- Baseline is green: typecheck, lint, design check, contrast, 21 unit tests, Go vet and tests, 29 end-to-end tests. CI on the release commit passed.
- The multiverse idea fits unusually well: worlds are real universes, continuities are real parallel realities. Three things in the prompt have **no real data behind them** (Bridges, Void, branching history) and are dropped rather than invented.
- No mood board was supplied (`reference/multiverse-moodboard/` does not exist), so the spec in the prompt is used as written.
- The app has just been redesigned ("Atlas", shipped as 2.3.0). The Multiverse style would replace that look; the Atlas shell (rail + top bar + section tabs) and its token system are reusable.

## What changed
Added `docs/multiverse-redesign/` (this report, `METAPHOR-MAP.md`, `README.md`). Nothing else.

## Evidence
34 before screenshots (17 screens x dark/light, demo world only) are in `scratch/multiverse/before/` (gitignored). Existing README screenshots show the 2.3.0 look.

## Checks run (all on `main` at v2.3.0, macOS, Chrome)
| Check | Result |
| --- | --- |
| Typecheck | ran and passed |
| Lint | ran and passed (it does not scan `apps/**`; known gap) |
| Design check (no literal colours/off-scale spacing) | ran and passed |
| Contrast report | ran and passed (lowest text 4.60:1, lowest edge 3.42:1) |
| Unit tests | ran and passed, 21 of 21 |
| Go vet, Go tests | ran and passed, 5 packages ok, 0 FAIL |
| End-to-end (Playwright) | ran and passed, 29 of 29 (screens x 2 themes, shortcuts, tabs, gallery axe, motion, keyboard, 200% text, window sizes) |
| JS / CSS bundle | 1,676,224 B / 68,872 B; whole embedded UI 2.1 MB; server binary 18 MB; 14 font files, 404 KB |
| First paint | 0.70, 0.89, 0.98 s (a first run during a parallel build read 2.75 s, discarded as contention) |
| Built desktop app | not rebuilt this phase |

## Audit
**Stack:** Go server + Wails desktop shell; React 18, TanStack Query, Zustand, TipTap, CodeMirror, hash router; plain CSS (about 800 lines across 6 files, all colours in `tokens.css`, enforced by `npm run check:design`); esbuild bundle embedded in the binary; Inter and Literata bundled. No CSS framework. Webviews: WKWebView, WebView2, WebKitGTK.

**Screens (17):** library, settings, world overview, page reader, editor, page version compare, new page, search, timeline, graph, trees, tiers, compare, tier lists, canon, types, import/export. Plus dialogs, command palette, hover cards, toasts, unlock/lock, world create/edit, wiki import.

**Where things live:** colours and shadows in `tokens.css`; shell in `shell.css`/`Shell.tsx`/`App.tsx`; per-world accent in `accent.ts` (sets `--world-*`); strings are inline in components (no i18n file), so a microcopy pass touches many files.

**Existing assets that help:** token system, theme + accent derivation, reduced-motion switch (CSS and JS), contrast script, component gallery with axe tests, screen/keyboard/layout suites, and a feature parity map with a control inventory script.

**Biggest problems for this style (ranked):**
1. Only one visual identity; per-world look is just an accent colour and a cover.
2. The library is a card grid, not a map; nothing says "many worlds".
3. No notion of a per-universe skin (texture, emblem, header band): needs a new token layer.
4. World icon is a free emoji; there is no emblem system.
5. Backgrounds are flat; no star-field or nebula layer, and no rule yet for keeping them behind panels only.
6. Switching worlds is "All worlds, then pick": no dock or one-step travel (palette can jump, but only inside the current world's context).
7. Graph and tier-list image exports are always dark (a known bug; skins would make it more visible).
8. Strings are inline, so voice changes are spread across about 40 files.
9. Lint does not scan `apps/**`, so style rules rely on the design script only.
10. Remaining emoji in folder rows, lock labels and block menu clash with a drawn-emblem style.

**A11y flags carried over:** none open in the automated suites. Not tested: screen readers, Windows/Linux webviews.

## Parity Map
Reuse [../redesign/PARITY.md](../redesign/PARITY.md) (18 rows, ticked at 2.3.0). The control inventory script (890 vs 895 controls last time) is the proof mechanism again; it was in `scratch/` and was deleted in cleanup, so Phase 1 recreates it as a committed script.

## Fit of the prompt to this app
| Element | Fit | Note |
| --- | --- | --- |
| Nexus (orbit map of worlds, "continue" panel) | good | real data: name, accent, icon, cover, page count, last edited, % complete, folder, locked state, recents |
| Universe dock + Ctrl/Cmd+1..9 | good | needs a list of worlds on every screen (the app already fetches it) |
| Portal transition | good | transform/opacity only, 300 ms max |
| Skin system (5 skins proposed: Prime, Neon Noir, Blueprint, Retro Future, Paper Cutout; Ink and Halftone and Watercolor optional) | good | hash of world id; accent folded into primary |
| Holographic card | good | fallback = the current solid card |
| Threads | partial | inside one world only (graph, backlinks); no cross-world Bridges |
| Timeline/Branches | partial | page history is linear: "Timeline"; continuities are the real realities |
| Anchors | partial | pinned pages per world only |
| Void | **no** | no trash; dropped |
| Constants / Origin | partial | Settings exists; About does not (Approval List) |

## Decisions (blank Brief lines, chosen by me)
- **Intensity:** B (full Multiverse). **Themes:** dark deep-space default plus designed light. **Sound:** none. **Must keep:** per-world accent colour and the spoiler/author behaviour; Atlas section tabs stay as the in-universe navigation. **Platforms:** macOS tested, Windows/Linux through CI only.
- **Universes = worlds** (not folders, not continuities).
- Existing screens keep their layout; the rail becomes the universe dock plus page tree.

## Problems and risks
- Per-universe skins multiply contrast checking: 5 skins x 2 themes x roughly 20 pairs, plus text over any texture. The script exists but must be extended.
- WebKit/WebView2 differences for gradient borders, masks and `color-mix()`: every effect needs a solid fallback.
- Per-world skin changes the page's whole palette while the reading text is long-form lore: reading panels must stay calm and solid.
- Emoji world icons: the user chooses these, so the emblem frame wraps the emoji instead of replacing it (behavior preserved).
- The recently shipped Atlas look is replaced; the branch stays local until you test.

## Approval List (nothing built until you say yes, item by item)
1. A "Plain mode" setting (no star-field, nebula, textures, ambient motion). Needs a stored setting.
2. Pick a skin per world (stored). Default is the stable hash with no storage.
3. Custom emblems per world.
4. Saved Nexus layout / order.
5. Pointer parallax on the Nexus.
6. Portal sound.
7. An "Origin" (About) screen with version, licenses and credits (new static screen).
8. A restore-from-backup "Void" (needs new behavior; not planned).

## Needs from me (ranked)
1. Intensity: keep B (full), or go A (subtle) or C (maximum)?
2. Should the Nexus replace the Library as the home screen (my recommendation, it shows the same data and controls), or sit beside it as a second view?
3. How many skins: 4 (Prime, Neon Noir, Blueprint, Retro Future) or 6? I recommend 5 (add Paper Cutout) so each skin gets proper contrast testing.

## Next phase
Phase 1, the safety net: commit the control-inventory script, add smoke checks for the pieces the redesign touches (world switching, locked worlds, folders), and record the baseline again. Say "go".
