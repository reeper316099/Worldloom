/**
 * Turns a world's accent into readable shades for each theme. The saved colour never changes;
 * only its lightness is moved until text in that colour reads on every background.
 */

/**
 * Backgrounds (page, rail, panel, raised panel) of every skin in skins.css that accent-coloured text can sit on, so a world's
 * accent reads in whichever skin its universe wears (the contrast test checks this list matches skins.css).
 */
export const GROUNDS = {
  dark: ['#05060f', '#0a0d1f', '#0f1330', '#171c45', '#07060a', '#0d0b12', '#13101a', '#1c1826', '#0a1a3a', '#0c2148', '#0f2a5c', '#14366f', '#1b0f2e', '#24133d', '#2e1a4d', '#3a2262', '#1e1812', '#251d15', '#2a2218', '#352b1f'],
  light: ['#f3f4ff', '#e6e8fb', '#ffffff', '#eef0ff', '#f6f1f7', '#ece3ee', '#f3eaf5', '#eaf2ff', '#dce9fb', '#f0f6ff', '#fff1dc', '#fbe3c0', '#fffaf0', '#ffefd6', '#fff6e6', '#fbebd0', '#fff0d9'],
};
const INK = '#1a1206'; // text on a filled button in the dark theme

type RGB = [number, number, number];

export function parseHex(hex: string): RGB | null {
  const found = /^#?([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(hex.trim())?.[1];
  if (!found) return null;
  const s = found.length === 3 ? [...found].map((c) => c + c).join('') : found;
  return [0, 2, 4].map((i) => parseInt(s.slice(i, i + 2), 16) / 255) as RGB;
}
const toHex = (c: RGB) => '#' + c.map((v) => Math.round(Math.max(0, Math.min(1, v)) * 255).toString(16).padStart(2, '0')).join('');

/** WCAG contrast ratio of two hex colours. */
export function contrast(a: string, b: string): number {
  const lum = (h: string) => {
    const [r, g, bl] = (parseHex(h) ?? [0, 0, 0]).map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)) as RGB;
    return 0.2126 * r + 0.7152 * g + 0.0722 * bl;
  };
  const [x, y] = [lum(a), lum(b)].sort((m, n) => n - m) as [number, number];
  return (x + 0.05) / (y + 0.05);
}

function toHsl([r, g, b]: RGB): RGB {
  const max = Math.max(r, g, b), min = Math.min(r, g, b), l = (max + min) / 2, d = max - min;
  if (!d) return [0, 0, l];
  const h = max === r ? (g - b) / d + (g < b ? 6 : 0) : max === g ? (b - r) / d + 2 : (r - g) / d + 4;
  return [h / 6, d / (1 - Math.abs(2 * l - 1)), l];
}
function fromHsl([h, s, l]: RGB): RGB {
  const a = s * Math.min(l, 1 - l);
  const f = (n: number) => { const k = (n + h * 12) % 12; return l - a * Math.max(-1, Math.min(k - 3, 9 - k, 1)); };
  return [f(0), f(8), f(4)];
}

/** Same hue, lightened (dark theme) or darkened until it reaches `target` on every ground. */
function shade(rgb: RGB, grounds: string[], lighten: boolean, target: number): string {
  const [h, s, start] = toHsl(rgb);
  let l = start;
  for (;;) {
    const c = toHex(fromHsl([h, s, l]));
    if (grounds.every((g) => contrast(c, g) >= target) || l === (lighten ? 1 : 0)) return c;
    l = lighten ? Math.min(1, l + 0.01) : Math.max(0, l - 0.01);
  }
}
const blend = (a: string, b: string, t: number) => {
  const x = parseHex(a)!, y = parseHex(b)!;
  return toHex(x.map((v, i) => v * (1 - t) + y[i]! * t) as RGB);
};

export function accentShades(accent: string, theme: 'dark' | 'light') {
  const rgb = parseHex(accent);
  if (!rgb) return null;
  const dark = theme === 'dark';
  const surface = GROUNDS[theme][2]!; // the Deep Space panel; a skin's own panel differs slightly, the soft fill is only a tint
  const fill = dark ? shade(rgb, [GROUNDS.dark[0]!], true, 6.5) : shade(rgb, ['#ffffff'], false, 5.2);
  return { primary: shade(rgb, GROUNDS[theme], dark, 4.6), fill, on: dark ? INK : '#ffffff', soft: blend(surface, fill, dark ? 0.14 : 0.1) };
}

/** Black or white, whichever reads better on a user-chosen colour (one of them always reaches 4.5:1). */
export function textOn(color: string): '#000' | '#fff' {
  return !parseHex(color) || contrast('#000000', color) >= contrast('#ffffff', color) ? '#000' : '#fff';
}

export const WORLD_VARS = (['dark', 'light'] as const).flatMap((t) => ['primary', 'fill', 'on', 'soft'].map((k) => `--world-${k}-${t}`));

/** Sets (or, with no usable accent, clears) the --world-* variables that tokens.css reads. */
export function applyWorldAccent(style: CSSStyleDeclaration, accent: string | undefined) {
  for (const v of WORLD_VARS) style.removeProperty(v);
  for (const theme of ['dark', 'light'] as const) {
    const s = accent ? accentShades(accent, theme) : null;
    if (s) for (const [k, v] of Object.entries(s)) style.setProperty(`--world-${k}-${theme}`, v);
  }
}
