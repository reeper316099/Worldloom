/** Contrast report as a test: every text role on every background it is used on, in both themes. */
import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { GROUNDS, accentShades, contrast, textOn } from '../src/accent';

const css = readFileSync(new URL('../src/tokens.css', import.meta.url), 'utf8');
const block = (start: string) => css.slice(css.indexOf(start), css.indexOf('color-scheme', css.indexOf(start)));
const vars = (theme: 'dark' | 'light') =>
  Object.fromEntries([...block(theme === 'dark' ? ":root, [data-theme='dark'] {" : "[data-theme='light'] {").matchAll(/--([\w-]+): (?:var\(--[\w-]+, )?(#[0-9a-f]{6})/g)].map((m) => [m[1], m[2]]));

const BACKGROUNDS = ['bg', 'sidebar', 'surface', 'surface-2'];
const TEXTS = ['text', 'text-muted', 'primary', 'secondary', 'accent', 'success', 'warning', 'danger'];
// world colour swatches offered in the app, plus the awkward extremes
const ACCENTS = ['#7c5cff', '#4f8cff', '#22b8cf', '#2fbf71', '#d9a520', '#f08a4b', '#ef5d6f', '#d65db1', '#8d99ae', '#000000', '#ffffff', '#ffff00', '#00004d'];

describe.each(['dark', 'light'] as const)('%s theme contrast', (theme) => {
  const v = vars(theme);
  it('accent.ts uses the same backgrounds as tokens.css', () => {
    expect(GROUNDS[theme]).toEqual(BACKGROUNDS.map((b) => v[b]));
  });
  it('every text colour reads on every background', () => {
    const bad = TEXTS.flatMap((t) => BACKGROUNDS.map((b) => [`${t} on ${b}`, contrast(v[t], v[b])] as const)).filter(([, r]) => r < 4.5);
    expect(bad).toEqual([]);
    expect(contrast(v.text, v['surface-3'])).toBeGreaterThanOrEqual(4.5);
    expect(contrast(v['on-primary'], v['primary-fill'])).toBeGreaterThanOrEqual(4.5);
    expect(contrast(v.text, v['primary-soft'])).toBeGreaterThanOrEqual(4.5);
  });
  it('any world accent is made readable', () => {
    for (const a of ACCENTS) {
      const s = accentShades(a, theme)!;
      for (const g of GROUNDS[theme]) expect(contrast(s.primary, g), `${a} text on ${g}`).toBeGreaterThanOrEqual(4.5);
      expect(contrast(s.on, s.fill), `${a} button`).toBeGreaterThanOrEqual(4.5);
      expect(contrast(v.text, s.soft), `${a} soft fill`).toBeGreaterThanOrEqual(4.5);
    }
  });
});

describe('text on user-chosen tier colours', () => {
  it('stays readable on any colour', () => {
    for (const c of ['#000000', '#ffffff', '#232a4d', '#7c5cff', '#777777', '#f5b84a', '#b3263f']) expect(contrast(textOn(c), c)).toBeGreaterThanOrEqual(4.5);
  });
});
