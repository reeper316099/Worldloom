// Renders every starter-world page with the TypeScript renderer so the Go port can be checked against it.
// npx tsx go/bench/gen-wikisyntax-fixture.ts
import { promises as fs } from 'node:fs';
import path from 'node:path';
import { render, redact } from '../../packages/wikisyntax/src';
import { parsePageFile } from '../../packages/server/src/pagefile';

const root = 'starter-worlds';
const isRevealed = (r: { sourceId?: string; at?: number; arcId?: string }) => ('arcId' in r ? ['a1', 'a2', 'act1'].includes(r.arcId!) : (r.at ?? 0) <= 100);
const out: unknown[] = [];
for (const w of ['the-ashen-ascent', 'gloamreach-campaign']) {
  const walk = async (d: string): Promise<string[]> => (await fs.readdir(d, { withFileTypes: true })).flatMap((e) => []).concat(...await Promise.all((await fs.readdir(d, { withFileTypes: true })).map(async (e) => e.isDirectory() ? walk(path.join(d, e.name)) : e.name.endsWith('.md') && !e.name.includes(' 2') ? [path.join(d, e.name)] : [])));
  for (const f of (await walk(path.join(root, w, 'pages'))).sort()) {
    const body = parsePageFile(await fs.readFile(f, 'utf8')).body;
    for (const continuity of [undefined, 'wn']) {
      const r = render(body, { continuity, resolveLink: (l) => ({ href: '#/' + l.name, exists: true }), isRevealed: (rv) => isRevealed(rv as never), hideDm: continuity === 'wn' });
      out.push({ file: f, continuity: continuity ?? '', hideDm: continuity === 'wn', body, html: r.html, headings: r.headings, links: r.links.map((l) => l.name), claims: r.claims, hidden: r.hiddenBlocks.map((h) => h.key), redacted: redact(body, { continuity, isRevealed: (rv) => isRevealed(rv as never), hideDm: continuity === 'wn' }) });
    }
  }
}
await fs.writeFile('go/internal/wikisyntax/testdata/ts-render.json', JSON.stringify(out, null, 1));
console.log(out.length, 'renders');
