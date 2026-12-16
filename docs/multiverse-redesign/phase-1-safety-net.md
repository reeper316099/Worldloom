# Phase 1: safety net

## Summary
- Existing coverage was already strong (29 end-to-end tests). I added only what the Nexus and world dock will depend on: the worlds list and moving between worlds.
- The control-inventory script from the last redesign is now committed (`scripts/control-inventory.cjs`), with a `--diff` mode, so Phase 9 can prove parity the same way.
- Baseline recorded: 32 of 32 end-to-end tests pass.

## What changed
New: `e2e/worlds.spec.ts` (3 tests), `scripts/control-inventory.cjs`, this report. No app code touched.

## Tests added
1. Library lists both demo worlds as cards with a page count, and the worlds API returns slug, page count, last edited and accent for each (the facts the Nexus will show).
2. Switching worlds: open one, go back via "All worlds", open the other; each lands on its own URL and heading, the first world's content does not leak into the second, and a deep link into another world still works after a reload.
3. A world overview shows a "recent" area (the future "continue where I left off" panel). This one is a light check: it only looks for the word, so Phase 5 must tighten it when the panel exists.

Locked worlds and folders were already covered by the existing encrypted-world and folder tests.

## Checks run (macOS, Chrome)
| Check | Result |
| --- | --- |
| Typecheck | ran and passed |
| Lint | ran and passed |
| End-to-end | ran and passed, 32 of 32 (was 29) |
| Control inventory (baseline build against itself) | ran, 895 controls on 17 screens, diff 0 |
| Unit, Go, bundle size | unchanged from Phase 0 (no app code changed) |

## Parity Map
Same 18 rows as [../redesign/PARITY.md](../redesign/PARITY.md); nothing ticked or changed this phase.

## Decisions
Decisions from you: Nexus replaces the Library as home; 5 skins (Prime, Neon Noir, Blueprint, Retro Future, Paper Cutout); intensity B.

## Problems and risks
The "recent" test is weak (see above). Windows and Linux are still only covered through CI.

## Approval List
No change.

## Next phase
Phase 2: three standalone mockups (Nexus Prime, Parallel Skins, Minimal Orbit) with contrast numbers. Needs your "go".
