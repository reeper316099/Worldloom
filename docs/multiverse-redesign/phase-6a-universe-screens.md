# Phase 6a: the first two universe screens

Per the plan I stop here, after two screens, so you can look before I do the rest.

## What I did

The two screens: **a universe's home** (the overview) and **a page** (detail). Behavior, data and layout are unchanged. They now wear the skin of the universe they belong to.

- **Universe home:** the banner gets the skin's texture and the universe's emblem (top left; the world's own emoji icon stays, since that is your content). Section headings get ornaments: anchor for Pinned, constellation for Explore, thread for Recently edited. Cards, tiles, type cards and the stats strip take the skin's corner roundness (Blueprint 4 px up to Retro Future 20 px).
- **Page:** the header carries the skin texture as a thin strip along its bottom edge, so no text ever sits on it. The infobox, the side cards and the header take the skin's roundness; "What links here" gets the thread ornament; the infobox title uses the display font.
- **Everything the reader reads stays flat:** prose, tables, infobox rows and side cards sit on solid panels. The only textured areas are the banner (no text but one button with its own fill) and the 8 px header strip.
- **Test:** each world keeps the same skin and emblem across visits and reloads, the Nexus wears Deep Space, and a page screen keeps its world's skin and shows the thread ornament.

## What I found

- The two demo worlds hash to Paper Cutout ("The Ashen Ascent") and Retro Future ("Gloamreach Campaign"). I looked at the Ashen Ascent screens in all 5 skins and both themes by forcing each skin; the real assignment per world is visible on the Nexus map. I did not retune the hash to get a nicer mix; that would defeat the point.
- The existing banner covers (8 patterns you can pick in Customize) are unchanged; the skin texture is drawn over them at 30% and does not clash with the ones I looked at.
- At 20 px roundness (Retro Future) the page header's bottom strip curves with the corners; fine.

## Numbers (real runs)

- Playwright 78/78 (77 + 1 new). Vitest 34/34. Typecheck, lint, design check pass.
- Bundle: JS 1,687,089 B (+0.3 KB), CSS 86,886 B (+0.7 KB).
- Startup to first paint: 896 and 898 ms warm; the first run in a batch after a pause was 1,516 ms (and 2,651 ms at the start of the full suite). The cold first run is consistently 1.5 to 2.7 s in this phase. Phase 9 will compare cold and warm against 2.3.0 properly.

## Screenshots I checked

Home and page, 5 skins x dark and light (20 images, kept in the gitignored scratch folder, not committed): the skin colour, texture and roundness read as five different places; text stayed on solid panels in every one.

## What I need from you

1. Look at the two screens in the app (open a demo world and a page) and tell me if the direction is right: too much, too little, or just right?
2. Anything to change before I apply the same treatment to the other nine screens (Timeline, Graph, Trees, Tiers, Compare, Tier lists, Canon, Types, Import/Export, plus Search, Editor, Settings)?
