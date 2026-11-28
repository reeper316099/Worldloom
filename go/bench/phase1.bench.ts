// TypeScript side of the Phase 1 micro-benchmarks (same inputs as the Go Benchmark* functions).
// Run from the repo root: npx tsx go/bench/phase1.bench.ts
import { promises as fs } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { slugify, isVisible, coerceFields, WorldSchema, ProgressSchema, type FieldDef } from '../../packages/shared/src';
import { stableStringify, atomicWrite, createAesCodec } from '../../packages/jsonstore/src';

async function bench(name: string, fn: () => unknown | Promise<unknown>, minMs = 1500) {
  for (let i = 0; i < 200; i++) await fn(); // warm up the JIT
  let n = 0;
  const t0 = performance.now();
  while (performance.now() - t0 < minMs) { await fn(); n++; }
  const ns = ((performance.now() - t0) * 1e6) / n;
  console.log(JSON.stringify({ name, nsPerOp: Math.round(ns) }));
}

const arcs = [
  { id: 'a1', name: 'One', order: 1, ranges: { wn: { from: 1, to: 50 }, an: { from: 1, to: 5 } }, summary: '' },
  { id: 'a2', name: 'Two', order: 2, ranges: { wn: { from: 51, to: 100 }, an: { from: 6, to: 10 } }, summary: '' },
];
const ctx = { progress: ProgressSchema.parse({ sources: { wn: 60, an: 3 }, arcCheckpoint: 'a1' }), arcs, sources: [], primarySourceIds: ['wn'] };
const defs = [{ key: 'n', type: 'number', max: 100 }, { key: 'b', type: 'boolean' }, { key: 's', type: 'select', options: ['x', 'y'] }, { key: 'r', type: 'relation', multiple: true }, { key: 't', type: 'text' }] as FieldDef[];
const worldJson = `{"schemaVersion":1,"name":"The Ashen Ascent","slug":"the-ashen-ascent","createdAt":"2026-01-01T00:00:00.000Z","continuities":[{"id":"wn","name":"Web Novel","isPrimary":true},{"id":"adapt","name":"Adaptation"}],"sources":[{"id":"wn","name":"Web Novel","kind":"web_novel","continuityId":"wn","units":{"label":"Chapter","count":300}},{"id":"adapt","name":"Adaptation","kind":"anime","continuityId":"adapt","units":{"label":"Episode","count":24}}],"arcs":[{"id":"a1","name":"One","order":1,"ranges":{"wn":{"from":1,"to":40}}},{"id":"a2","name":"Two","order":2,"ranges":{"wn":{"from":41,"to":95}}}],"progress":{"sources":{"wn":60}}}`;
const codec = createAesCodec(Buffer.alloc(32));
const big = Buffer.from('lorem ipsum '.repeat(5462));
const small = 'x'.repeat(4096);
const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'p1bench-'));

await bench('Slugify', () => slugify('Héllo, the Ashen Ascent: Crown of Ash (Arc 5)!'));
await bench('IsVisibleCheckpoint', () => isVisible([{ sourceId: 'wn', at: 50 }, { arcId: 'a2' }], ctx));
await bench('CoerceFields', () => coerceFields(defs, { n: '7', b: 'yes', s: 'x', r: ['A', ' B ', 'C'], t: 'hello' }));
await bench('DecodeWorld', () => WorldSchema.parse(JSON.parse(worldJson)));
await bench('StableStringify', () => stableStringify({ name: 'World', slug: 'w', arcs: [], sources: [{ id: 'wn', name: 'Web Novel', units: { label: 'Chapter' } }], progress: { sources: { wn: 60 }, revealed: ['a', 'b'] } }));
await bench('AESRoundTrip64K', () => codec.decode(codec.encode(big)));
await bench('AtomicWrite4K', () => atomicWrite(path.join(dir, 'f.json'), small));
await fs.rm(dir, { recursive: true, force: true });
