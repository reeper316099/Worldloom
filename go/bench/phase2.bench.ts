// TypeScript side of the Phase 2 benchmarks (same inputs as internal/wikisyntax/bench_test.go).
// Run from the repo root: npx tsx go/bench/phase2.bench.ts
import { promises as fs } from 'node:fs';
import { render, redact, extractLinks, rewriteLinks } from '../../packages/wikisyntax/src';
import { parsePageFile } from '../../packages/server/src/pagefile';

async function bench(name: string, fn: () => unknown, minMs = 1500) {
  for (let i = 0; i < 200; i++) fn();
  let n = 0;
  const t0 = performance.now();
  while (performance.now() - t0 < minMs) { fn(); n++; }
  console.log(JSON.stringify({ name, nsPerOp: Math.round(((performance.now() - t0) * 1e6) / n) }));
}
const kael = parsePageFile(await fs.readFile('starter-worlds/the-ashen-ascent/pages/character/kael-marrow.md', 'utf8')).body;
const perf = 'ember text about cinder ledger. See [[ember warden 5]] and [[lantern vale 11]].\n\n## History\n\n' + 'Lorem ipsum dolor sit amet '.repeat(30) + '\n\n:::spoiler{src="s" at=7}\nhidden 7\n:::\n';
const opts = { resolveLink: (l: { name: string }) => ({ href: '#/' + l.name, exists: true, title: l.name }), isRevealed: (r: { at?: number }) => (r.at ?? 0) <= 100 };
await bench('RenderRichPage', () => render(kael, opts as never));
await bench('RenderPerfPage', () => render(perf, opts as never));
await bench('Redact', () => redact(perf, { isRevealed: () => false }));
await bench('ExtractLinks', () => extractLinks(kael));
await bench('RewriteLinks', () => rewriteLinks(kael, (l) => (l.name === 'Ashmere' ? { name: 'Renamed Page' } : undefined)));
