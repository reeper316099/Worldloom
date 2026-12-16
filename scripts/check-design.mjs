#!/usr/bin/env node
/**
 * Design check: keeps the visual language in tokens.css. Fails when
 *  1. a stylesheet other than tokens.css or skins.css contains a literal colour (hex, rgb(), hsl()),
 *  2. padding, margin or gap uses a pixel value that is not on the spacing scale,
 *  3. a script or component outside the allow-list contains a hex colour.
 * Run: node scripts/check-design.mjs   (also `npm run check:design`, and in CI)
 */
import { readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';

const SRC = 'apps/web/src';
const SCALE = new Set([0, 1, 2, 4, 6, 8, 12, 16, 20, 24, 32, 40, 48, 56, 64, 72, 80]); // px; 1px is allowed for hairlines
// Data and export colours that are content, not theme: world/type/tier/graph swatches and canvas/SVG exports.
const DATA_COLOR_FILES = new Set(['accent.ts', 'library.ts', 'gallery.tsx', 'screens/GraphScreen.tsx', 'screens/BoardsScreen.tsx', 'screens/TimelineScreen.tsx', 'screens/TiersScreen.tsx', 'components/WorldDialog.tsx', 'screens/CanonScreen.tsx']);

const walk = (d) => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(path.join(d, e.name)) : [path.join(d, e.name)]));
const files = walk(SRC);
const problems = [];

for (const f of files.filter((x) => x.endsWith('.css') && !x.endsWith('tokens.css') && !x.endsWith('skins.css'))) {
  const lines = readFileSync(f, 'utf8').split('\n');
  lines.forEach((line, i) => {
    const code = line.replace(/\/\*.*?\*\//g, '');
    for (const m of code.matchAll(/#[0-9a-fA-F]{3,8}\b|\brgba?\(|\bhsla?\(/g)) problems.push(`${f}:${i + 1}: literal colour ${m[0]} (use a token from tokens.css or skins.css)`);
    for (const decl of code.matchAll(/(?:^|[;{\s])(padding|margin|gap|row-gap|column-gap)(?:-[a-z]+)?\s*:\s*([^;}]+)/g)) {
      for (const px of decl[2].matchAll(/(-?\d*\.?\d+)px/g)) {
        const v = Math.abs(parseFloat(px[1]));
        if (!SCALE.has(v)) problems.push(`${f}:${i + 1}: ${decl[1]} uses ${px[0]}, not on the spacing scale`);
      }
    }
  });
}
for (const f of files.filter((x) => /\.(ts|tsx)$/.test(x))) {
  const rel = path.relative(SRC, f);
  if (DATA_COLOR_FILES.has(rel)) continue;
  readFileSync(f, 'utf8').split('\n').forEach((line, i) => {
    if (/#[0-9a-fA-F]{6}\b/.test(line)) problems.push(`${f}:${i + 1}: hex colour in code (use a token, or add the file to DATA_COLOR_FILES if it is data)`);
  });
}

// 4. motion rules: no blur or filter effects; keyframes move only transform, opacity, (dim) background-color or (skeleton) background-position;
//    nothing loops forever except the two loading indicators.
const KEYFRAME_PROPS = new Set(['transform', 'opacity', 'background-color', 'background-position']);
const LOOPING = new Set(['shimmer', 'spin']);
for (const f of files.filter((x) => x.endsWith('.css'))) {
  const css = readFileSync(f, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  for (const m of css.matchAll(/backdrop-filter\s*:|\bfilter\s*:(?!\s*none)[^;}]+|blur\(/g)) problems.push(`${f}: ${m[0].trim()} (blur and filter effects are not allowed; see docs/multiverse-redesign)`);
  for (const m of css.matchAll(/@keyframes ([\w-]+)\s*\{([\s\S]*?)\}\s*\}|@keyframes ([\w-]+)\s*\{((?:[^{}]|\{[^{}]*\})*)\}/g)) {
    const name = m[1] ?? m[3]; const body = m[2] ?? m[4] ?? '';
    for (const p of body.matchAll(/([\w-]+)\s*:/g)) if (!KEYFRAME_PROPS.has(p[1])) problems.push(`${f}: keyframes ${name} animates ${p[1]} (only transform, opacity and the allowed colour/position fades)`);
  }
  for (const m of css.matchAll(/animation\s*:[^;}]*\binfinite\b[^;}]*/g)) {
    const name = /animation\s*:\s*([\w-]+)/.exec(m[0])?.[1] ?? '';
    if (!LOOPING.has(name)) problems.push(`${f}: ${name} loops forever (only the loading indicators may)`);
  }
}

if (problems.length) {
  console.error(problems.join('\n') + `\n\n${problems.length} design problem(s).`);
  process.exit(1);
}
console.log('design check passed: no literal colours outside tokens.css or skins.css, spacing on the scale, no blur or filter effects, safe keyframes');
