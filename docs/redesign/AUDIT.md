# Redesign audit (phase 0)

Starting point: Worldloom 2.2.0 ("the glow-up"). Everything below was measured on that build with the bundled demo worlds.

## What the app is
A local-first desktop wiki builder (Go server, Wails shell, React + TypeScript UI bundled into the binary). 17 distinct screens: library, settings, world dashboard, page reader, page editor, version compare, new page, search, timeline, graph, trees, tiers, compare, tier lists, canon, types, import/export. No network calls, no accounts.

## What worked
- A real token system and component layer already existed (colour, spacing, radius, motion), with a dark and a light theme and a per-world accent that stays readable on every background.
- Accessibility was already taken seriously: skip link, visible focus, reduced motion, contrast tests.
- Behaviour is well covered by end-to-end tests of the real server.

## What did not
- **Navigation:** one long sidebar mixed the world's section links, page tree, page types and search. On a world with many pages the tools scrolled out of reach.
- **Screens had no shared structure:** each started with its own heading style, so moving between timeline, tiers and canon felt like moving between small apps.
- **Top bar:** breadcrumbs, filters and the mode switch competed for width and clipped on laptop windows.
- **Literal values:** hundreds of colour and spacing values sat outside the tokens, so the look could not be changed in one place.
- **Emoji and mixed icon styles** in some buttons and rows.

## Constraints set before any change
Behaviour and data frozen; no new UI kit, icon pack or animation library; bundled local fonts only (two families); original design; demo data only in any screenshot, doc or commit; nothing pushed until the owner has tested.

## Baseline numbers (2.2.0)
Typecheck, lint and 21 unit tests pass; Go vet and tests pass; JS bundle 1,673,170 B, CSS 59,717 B; first paint 1.1 to 2.6 s.

## Safety net added first
Before touching any screen, a screen smoke suite opened all 17 screens in both themes, failing on a crash screen, any serious accessibility violation, or a new console or network error. Two existing quirks (an empty-slug world lookup returning 404 and an empty-query suggest returning 400 on the library and settings screens) are allow-listed and reported as bugs, not fixed.

## Decisions the owner made
- The right-hand inspector panel from the mockups is optional and was not built (the page screen already carries infobox, contents and backlinks).
- More smoke tests rather than fewer.
- The branch stays local until the owner has tested it.
