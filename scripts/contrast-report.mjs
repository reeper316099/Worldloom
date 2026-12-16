#!/usr/bin/env node
/**
 * Prints the WCAG contrast of every text, control-edge and focus colour in skins.css against the backgrounds it sits on,
 * for every skin in both themes. Text needs 4.5:1, control edges and the focus ring 3:1. Exits 1 if any pair fails.
 * `node scripts/contrast-report.mjs --all` prints every pair; the default prints the lowest ones per skin.
 */
import { SKIN_IDS, readPalettes } from './skin-palettes.mjs';

const lum = (h) => { const c = [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16) / 255).map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; };
const ratio = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((m, n) => n - m); return (x + 0.05) / (y + 0.05); };
const mix = (a, b, t) => '#' + [1, 3, 5].map((i) => Math.round(parseInt(a.slice(i, i + 2), 16) * t + parseInt(b.slice(i, i + 2), 16) * (1 - t)).toString(16).padStart(2, '0')).join('');
const BG = ['bg', 'sidebar', 'surface', 'surface-2', 'surface-3']; // surface-3 is the hover fill
const TEXT = ['text', 'text-muted', 'primary', 'secondary', 'accent', 'success', 'warning', 'danger', 'star'];
const all = process.argv.includes('--all');
const palettes = readPalettes();
let fails = 0;
console.log('skin / theme'.padEnd(20) + 'lowest text'.padEnd(34) + 'lowest edge or focus'.padEnd(34) + 'text on glass');
for (const skin of SKIN_IDS) {
  for (const theme of ['dark', 'light']) {
    const v = palettes[`${skin}/${theme}`];
    if (!v) { console.log(`${skin}/${theme}: missing`); fails++; continue; }
    const rows = [];
    for (const t of TEXT) for (const b of BG) rows.push([`${t} on ${b}`, ratio(v[t], v[b]), 4.5]);
    rows.push(['button text on fill', ratio(v['on-primary'], v['primary-fill']), 4.5], ['text on primary-soft', ratio(v.text, v['primary-soft']), 4.5]);
    for (const b of BG) rows.push([`border-strong on ${b}`, ratio(v['border-strong'], v[b]), 3]);
    for (const b of ['bg', 'surface', 'surface-2']) rows.push([`focus ring on ${b}`, ratio(v.focus, v[b]), 3]);
    // glass panels: 92% surface over the iridescent border gradient, measured against each of its three colours (worst case)
    const g = Math.min(...['secondary', 'primary-fill', 'accent'].flatMap((c) => { const glass = mix(v.surface, v[c], 0.92); return [ratio(v.text, glass), ratio(v['text-muted'], glass)]; }));
    rows.push(['text on glass', g, 4.5]);
    const bad = rows.filter(([, r, min]) => r < min);
    fails += bad.length;
    const low = (min) => rows.filter(([, , m]) => m === min).sort((a, b) => a[1] - b[1])[0];
    const lt = low(4.5), le = low(3);
    console.log(`${skin} / ${theme}`.padEnd(20) + `${lt[1].toFixed(2)} ${lt[0]}`.padEnd(34) + `${le[1].toFixed(2)} ${le[0]}`.padEnd(34) + g.toFixed(2) + (bad.length ? `   FAIL: ${bad.map((b) => `${b[0]} ${b[1].toFixed(2)}`).join('; ')}` : ''));
    if (all) rows.forEach(([n, r, min]) => console.log(`   ${n.padEnd(28)}${r.toFixed(2)}${r < min ? '  !' : ''}`));
  }
}
console.log(fails ? `\n${fails} failing pair(s)` : '\nall pairs pass in every skin and theme');
process.exit(fails ? 1 : 0);
