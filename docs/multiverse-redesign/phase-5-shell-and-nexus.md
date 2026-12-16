# Phase 5: shell and Nexus

## What I did

- **Nexus is the home screen** (`#/`, `components/Nexus.tsx`). It sits on top of the existing library, which is unchanged below it: folders, categories, tags, search, sort, group, create, join, import backup, demo worlds, edit, move, delete. The library heading is now an h2 "Your worlds"; the new h1 is "The Nexus".
  - **Orbit map:** the 5 most recently edited universes on the inner ring, the next 7 on the outer ring, a Nexus emblem in the middle. Positions come from the order only (static, no animation). Every name sits on a solid label plate, so the ring lines never run through text. If there are more than 12, a line says how many more are in the library below.
  - **Real data only:** nodes are your real worlds; the accessible name includes the real page count; a sealed world shows the lock emblem and opens the passphrase dialog instead of navigating.
  - **Continue panel:** the most recently edited unsealed universe, its page count and edit date, and its 3 most recently edited pages as links. Nothing is shown if there are no worlds.
  - **Narrow windows (<= 860 px):** the map turns into a plain wrapping row of the same links.
- **Universe dock** (`UniverseDock` in `Shell.tsx`): a row of emblems at the top of both rails (library and world): the Nexus plus the 8 most recently edited universes, and always the one you are in. Each link carries the universe's name (accessible name and tooltip) and its own emblem shape. Under 900 px the dock stacks vertically in the narrow rail.
- **Jump:** the existing command palette (Ctrl/Cmd+K) now also lists "Jump to <universe>" for every real world (sealed ones open the passphrase dialog). No new search was invented.
- **Portal transition** (`portal.ts`): one ring in the target universe's skin colour grows from the middle of the screen and fades over 260 ms, animating only transform and opacity. It runs over the new screen, so navigation is never delayed. It is skipped under reduced motion and in Plain mode. One pulse per entry, so far below 3 flashes per second.
- **Tests:** `e2e/worlds.spec.ts` now also covers the Nexus (a node per universe with its written name and a skin, continue panel with real page links, dock, Jump, back to the Nexus) and the portal (one ring on entry, gone within 400 ms, none under reduced motion). I tightened the weak "recent" check from Phase 1: it now requires real page links inside the "Recently edited" section.

## What I found

- Playwright's name matching is substring-based, so the "Universes" dock group also matched "Orbit map of your universes". I made the test match exactly; the accessible names themselves are fine.
- At window widths under 1500 px the top-bar Jump field already collapses to an icon (pre-existing). Not changed.
- The most recently edited world can be an empty one (0 pages); the Continue panel then shows it with "0 pages" and no page list. That is true, so I left it.

## Numbers (real runs)

- Playwright 77/77 (75 + the 2 new Nexus and portal tests). Vitest 34/34; typecheck, lint, check:design pass.
- Bundle: JS 1,686,743 B (was 1,679,772, +7 KB), CSS 86,145 B (was 83,077, +3 KB).
- Startup to first paint: 868 ms and 871 ms on two warm runs (baseline 0.70 to 0.98 s). The first run after a fresh build was 1,826 ms (the same kind of cold outlier as the 1,956 ms I saw earlier this phase). I have not measured why it is slower cold; Phase 9 will measure it properly.

## Not done / not verified

- The Nexus has not been looked at in the packaged desktop app, only in Chrome.
- Orbit map beyond 12 universes only shows the 12 nearest; the library lists all.
- Wrap-around for a very long single universe name is by ellipsis in the plate (full name in tooltip and accessible name).
- No pointer parallax or portal sound (both on the Approval List).

## What I need from you

Nothing blocking. Say "go" for Phase 6 (universe screens). Per the plan I stop after the first two screens there, so you can look before I do the rest.
