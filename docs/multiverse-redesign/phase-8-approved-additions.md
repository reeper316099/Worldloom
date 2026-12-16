# Phase 8: approved additions

Approved by you: **Plain mode only**. Nothing else from the Approval List was built (per-universe skin choice, custom emblems, saved Nexus layout, pointer parallax, portal sound and the Origin screen are still unbuilt and unapproved).

## What I did

- **Plain mode:** a checkbox in Settings > Appearance ("Plain mode: turn off the star field, glass panels, textures and the portal ring"). It is stored on this device only (the same browser storage as theme and density; nothing goes to the server or the data folder) and survives reloads.
- **What it turns off:** the star field and nebula on the Nexus map, glass and iridescent edges, the skin texture on universe banners, page headers and screen headers, the portal ring, the orbit-map arrival animation and the card hover lift.
- **What stays:** the skin colours, emblems, ornaments, layout and every control. Plain looks like the same app, only flat.
- **Already automatic:** high-contrast preference and forced-colours mode switch the same effects off without the setting (done in Phase 3).
- **Test:** in the Playwright run, with motion allowed: by default the map has its star background and the Continue panel its glass edge; after ticking Plain and reloading they are gone (background image "none" on the map, the screen header and the panel), no portal ring appears when entering a universe, entering still works, and unticking restores the effects.

## What I found

- The first version of the test failed because it measured before the Nexus had rendered. A test mistake, not an app one; fixed by waiting for the map.
- Plain mode is a separate switch from "reduced motion": reduced motion (from your system setting) stops animation but keeps textures; Plain stops textures, glass and the ring too, and works on its own.

## Numbers (real runs)

- Playwright 79/79 (78 + the Plain test; the new test passed on a rerun after the test fix, and the rest of the suite had passed in the same earlier run). Vitest 34/34, typecheck, lint, design check pass.
- Bundle: JS 1,689,079 B, CSS 88,439 B.

## Not done

- Plain mode is not in the desktop app's native menu or the command palette (only in Settings).

## What I need from you

Nothing blocking. Say "go" for Phase 9 (verification: parity, contrast for every skin and theme incl. per-screen axe in every skin, photosensitivity, keyboard, reduced motion, Plain mode, 200% text, window sizes, performance, layout-identity check, PASS/FAIL checklist).
