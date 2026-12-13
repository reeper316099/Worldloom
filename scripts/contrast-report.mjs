#!/usr/bin/env node
/** Prints the WCAG contrast of every text and control-edge colour in tokens.css on every background, both themes. */
import { readFileSync } from 'node:fs';
const css = readFileSync('apps/web/src/tokens.css', 'utf8');
const block = (start) => css.slice(css.indexOf(start), css.indexOf('color-scheme', css.indexOf(start)));
const vars = (b) => Object.fromEntries([...b.matchAll(/--([\w-]+): (?:var\(--[\w-]+, )?(#[0-9a-f]{6})/g)].map((m) => [m[1], m[2]]));
const lum = (h) => { const c = [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16) / 255).map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; };
const ratio = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((m, n) => n - m); return (x + 0.05) / (y + 0.05); };
const BG = ['bg', 'sidebar', 'surface', 'surface-2'];
let fails = 0;
for (const [theme, start] of [['dark', ":root, [data-theme='dark'] {"], ['light', "[data-theme='light'] {"]]) {
  const v = vars(block(start));
  console.log(`\n${theme}  (needs 4.5 for text, 3 for control edges)`);
  console.log('pair'.padEnd(26) + BG.map((b) => b.padStart(10)).join(''));
  for (const [name, min] of [['text', 4.5], ['text-muted', 4.5], ['primary', 4.5], ['secondary', 4.5], ['accent', 4.5], ['success', 4.5], ['warning', 4.5], ['danger', 4.5], ['border-strong', 3]]) {
    const row = BG.map((b) => ratio(v[name], v[b]));
    fails += row.filter((r) => r < min).length;
    console.log(name.padEnd(26) + row.map((r) => (r.toFixed(2) + (r < min ? '!' : ' ')).padStart(10)).join(''));
  }
  const fill = ratio(v['on-primary'], v['primary-fill']);
  console.log('on-primary on fill'.padEnd(26) + fill.toFixed(2).padStart(10));
  if (fill < 4.5) fails++;
}
console.log(fails ? `\n${fails} failing pair(s)` : '\nall pairs pass');
process.exit(fails ? 1 : 0);
