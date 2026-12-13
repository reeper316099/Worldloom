# Redesign verification (phase 8)

All runs on macOS, Chrome (Chromium) against the real Go server and embedded UI, demo world only. Date: 2026-12-12.

| Check | Result | How |
|---|---|---|
| Typecheck, lint, design check, contrast | PASS | `npm run typecheck`, `lint`, `check:design`, `contrast` |
| Unit tests | PASS (21 of 21) | vitest, includes the contrast tests for any world accent |
| Go | PASS | `go vet`, `go test ./...` |
| End-to-end | PASS (29 of 29) | Playwright: 6 original flows, 4 screen smoke, 12 component gallery, 1 motion, 6 layout/keyboard |
| Accessibility (axe, serious and critical) | PASS | all 17 screens x 2 themes; the gallery in 2 themes x 5 world accents (+ compact) |
| Contrast, text | PASS | lowest text ratio 4.60:1 (accent on sidebar, light) |
| Contrast, control edges | PASS | lowest 3.42:1 (`--border-strong` on surface-2, dark); required 3:1 |
| Keyboard only | PASS | every screen: all tabbable controls reached, visible focus on each |
| Reduced motion | PASS | no animation runs; animations do run without the preference |
| 200% text size | PASS after fix | brand overflowed the rail and the top bar clipped; fixed (rail scales with text, top bar wraps) |
| Windows 800x600, 1366x768, 2560x1440, HiDPI @2x | PASS | no sideways overflow on any screen, no crash screen |
| Feature parity | PASS | control inventory diff, see `PARITY.md` |
| Packaged macOS app | PASS | built with Wails, ad-hoc signed, hidden smoke test (page reached the API through the in-process handler); new UI present in the binary. Not looked at in a window |
| Bundle size | OK | JS 1,676,224 B (2.2.0: 1,673,126, +0.2%); CSS 68,872 B (59,717, +15%); fonts unchanged; no dependencies added |
| Startup to first paint | OK | 0.97 to 1.85 s over 4 runs (2.2.0 baseline 1.1 to 2.6 s) |
| Frame times (4x CPU throttle) | OK | p95 17.4 to 17.7 ms in every scenario, same before and after the motion phase |

## Not tested (and fallbacks)
- Windows (WebView2), Linux (WebKitGTK), Safari/WKWebView rendering, Firefox, screen readers.
- Real mid-range laptop performance; a very large world's long lists were not re-measured (list code untouched).
- The native menu clicks, full screen mode.
- Fallbacks in use: `color-mix()` only inside `@supports`; reduced motion switches all CSS animation off and the JS side checks the same preference; view-transition theme crossfade is optional; scrollbars use the standard properties where `::-webkit-scrollbar` is missing.

## Known issues, reported not fixed (behaviour is out of scope for a redesign)
- Search result previews show raw markup (`infobox`, `src="wn"`).
- The library and settings screens request `/worlds/?mode=author` (404) and an empty-query `suggest` (400) in the background.
- Graph and tier-list image exports are always dark.
- The graph's filter bar is a wall of chips; some emoji remain (folder rows, lock labels, block menu).
- Opening the graph stalls one frame for about 80 to 100 ms.
