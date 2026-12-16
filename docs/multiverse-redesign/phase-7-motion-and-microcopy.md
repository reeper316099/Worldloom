# Phase 7: motion, microcopy, README

## What I did

**Microcopy.** Rule from the metaphor map: the plain label always comes first and keeps working for anyone who never reads the flavour. Flavour lines are short, quiet subtitles, and only for things that really exist.

| Where | Plain label (unchanged) | Flavour line added |
| --- | --- | --- |
| Nexus | The Nexus | Every universe, one map |
| Universe home, pinned section | Pinned | Anchors |
| Graph | Relationship graph | Threads of this universe |
| Timeline | Timeline | The story in order |
| Compare | Compare | Side by side |
| Canon | Continuities, sources & arcs | The rules here |
| Trees | Trees & hierarchies | Orbits of belonging |
| Tiers | Power tiers | Ladders of power |
| Tier lists | Tier lists | Rank anything, your way |
| Import/Export | Import, export & security | Bring things in or out |
| Search | Search | Jump anywhere |
| Settings | Settings | Constants: how Worldloom looks and behaves |

Plain wording changes (world to universe only where it is the new home concept): palette commands "Go to the Nexus" and "Go to universe home" (were "Go to Worlds home" and "Go to world dashboard"), "This universe is still blank", "Universe not found. Back to the Nexus", and the crash screen's "Back to the Nexus". Everything else keeps "world", because that is what the library, folders, dialogs and files all call it, and a half-renamed app would confuse more than help. Not renamed: author/reader mode (it protects spoilers), Continuity (kept plain), tabs and buttons.

**Motion** (all inside the rules: transform and opacity only, 220 ms at most, played once, no continuous loops, nothing flashes):
- Universes arrive on the orbit map one after another (staggered by up to 100 ms), and lift 3 px under the pointer or keyboard focus.
- Dock emblems grow 8% under the pointer.
- The portal ring from Phase 5 is unchanged (260 ms).
- All of it is switched off by the existing reduced-motion block. In narrow windows the map is a plain row and its arrival animation is off, so nothing shifts.
- I did not add a twinkling star field or drifting nebula. Both are optional in the brief and both would loop forever; the star field stays still.

**README:** a Nexus and skins bullet, and the "home screen" line now says Nexus. Screenshots are replaced in Phase 10.

## What I found

- Checked that the arrival animation leaves nodes exactly where they belong: identical positions with motion on and reduced (compared a real run of both, 2 of 2 nodes).
- No test depended on any string I changed.

## Numbers (real runs)

- Playwright 78/78, vitest 34/34, typecheck, lint and design check pass. The motion test (animations run by default, zero under reduced motion) passes with the new animations included.
- Bundle: JS 1,688,472 B, CSS 88,150 B.
- First paint: 1,959 ms on the cold start of the full run (warm runs have been about 0.9 s).

## Not done / not verified

- Pointer parallax, portal sound and a saved Nexus layout stay on the Approval List.
- Microcopy not read aloud with a screen reader; Phase 9 covers that.

## What I need from you

Nothing blocking. Say "go" for Phase 8 (approved additions only). I currently have nothing approved, so Phase 8 is the moment to pick items from the Approval List: Plain mode setting, per-universe skin choice, custom emblems, saved Nexus layout, pointer parallax, portal sound, an Origin (About) screen. I will not build any without a yes.
