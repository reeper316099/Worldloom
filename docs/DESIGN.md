# Design ("Lantern")

Worldloom should feel like a well-made notes app crossed with an illustrated atlas: calm, editorial, made for long sessions. Dark is the default theme; light is designed to the same standard.

## Priorities

1. Don't break anything.
2. Clear and usable.
3. Good looking.
4. A little delight.

## Files

| File (in `apps/web/src`) | Holds |
| --- | --- |
| `tokens.css` | Design tokens: the named colors, sizes, radii, shadows and timings everything else uses |
| `components.css` | Shared pieces and all their states |
| `styles.css` | Layout and screen-specific styles |
| `motion.css`, `motion.ts` | Animation, and the reduced-motion switch |
| `accent.ts` | Turns a world's accent into readable shades |
| `components/Icon.tsx`, `components/States.tsx` | Line icons; loading and empty states |

Import order matters: tokens, components, styles, motion.

## Tokens

- **Spacing:** `--space-1` to `--space-6` (4, 8, 12, 16, 24, 40 px).
- **Type:** Inter for the interface, Literata for headings (and for reading, if a world chooses serif). Sizes `--text-2xs` to `--text-3xl`. Both fonts ship with the app.
- **Radius:** `--radius-xs` 6, `sm` 8, `md` 12, `lg` 18, `pill`.
- **Surfaces, lowest first:** `--sidebar`, `--bg`, `--surface`, `--surface-2`, `--surface-3`.
- **Meaning:** `--primary` (the world accent, for text and lines), `--primary-fill` with `--on-primary` (filled buttons), `--primary-soft` (selection), `--success`, `--warning`, `--danger`.
- **Depth:** `--shadow-sm`, `md`, `lg`.
- **Layers:** `--z-sticky`, `popover`, `hover`, `overlay`, `toast`, `confirm`, `skip`.

## Why the decisions

- **A world's color is adjusted, never replaced.** The saved accent stays as it is. `accent.ts` moves only its lightness until it reads on every background, so a black or pale yellow world still works.
- **Meaning is never color alone.** A switched-off filter chip is also dashed and struck through; disabled buttons are dashed.
- **Tile and type colors are decoration.** The type name is always written next to them.
- **No icon pack.** The icons are a small set drawn for this app, so there is nothing to download or license.
- **Motion explains, it doesn't perform.** 220 ms at most, moving with `transform`, played once. Text never fades in from transparent, because half-faded text is unreadable. The one exception is the theme crossfade.
- **Mixed colors have a plain base.** `color-mix()` sits behind `@supports`. A fallback written as an earlier declaration does not work when the later one uses `var()`.

## Components

Buttons `.btn` (`primary`, `ghost`, `danger`, `danger solid`, `small`, `icon-btn`, `on`), segmented control `.seg`, fields `label.f`, `.card`, `.callout`, `.chip`, `.badge`, `.pill`, progress `.bar`, `.dialog` and `.palette` inside `.overlay`, `.toast`, `.empty`, `.skeleton`.

To see them all with their states, run `npm run dev` and open `/gallery.html`. The gallery is not part of the built app.

## Adding a screen

1. Start with `<h1 className="title small">` and put content in `.card` sections.
2. While data loads, return `<Loading label="Loading …" />`. When there is nothing, use `<Empty title="…">` and offer the next action.
3. Use tokens only. No hex colors in screen code unless it is a user's own color; then pick the text color with `textOn()`.
4. Use real `<button>` and `<a>` elements for anything clickable.
5. Check both themes, a narrow window, 200% zoom, Tab through it, and turn on reduced motion.
6. Anything animated from JavaScript asks `reducedMotion()` first.

## Do and don't

| Do | Don't |
| --- | --- |
| Reuse a component before styling a new one | Add a UI, icon or animation library without agreeing it first |
| Give long titles somewhere to wrap or cut off | Use emoji as icons on new controls (a user's own world and page icons are fine) |
| Keep borders and shadows quiet | Stack blur, glow and gradients |
| Take screenshots from the demo worlds only | Put real data or personal paths in images |

## Checks

- `npm test` includes the contrast test: every text color on every background it is used on, and 13 world accents.
- `npm run e2e` includes accessibility scans.
- `SCREENSHOTS=1 npm run e2e` rewrites `docs/screenshots`, but can catch numbers mid count-up. Retake those with reduced motion on.

## Known gaps

- Field and card outlines are about 1.3-1.5:1, below the 3:1 guideline for control edges.
- A few emoji remain on folder rows, lock labels and the block menu.
- On the graph canvas, a node's type shows as color only (the filters and details panel give it as text).
- Graph and tier-list image exports are always dark.
- The graph filters are a long wall of chips.
- Not tested by the author of this redesign: Windows, Linux, Safari, Firefox, screen readers.
