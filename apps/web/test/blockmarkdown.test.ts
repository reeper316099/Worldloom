import { describe, expect, it } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import path from 'node:path';
import { docToMd, mdToDoc, parseInline, serializeInline, type PMNode } from '../src/blockeditor/markdown';

const root = path.resolve(__dirname, '../../../starter-worlds');
function pages(dir: string): string[] {
  const out: string[] = [];
  for (const e of readdirSync(dir)) {
    const f = path.join(dir, e);
    if (statSync(f).isDirectory()) out.push(...pages(f));
    else if (e.endsWith('.md') && !/ \d+\.md$/.test(e)) out.push(f);
  }
  return out;
}
const body = (text: string) => text.replace(/^---\n[\s\S]*?\n---[ \t]*\n/, '').replace(/^\n/, '');
const count = (n: PMNode, type: string): number => (n.type === type ? 1 : 0) + (n.content ?? []).reduce((s, c) => s + count(c, type), 0);

describe('block editor markdown', () => {
  const files = ['the-ashen-ascent', 'gloamreach-campaign'].flatMap((w) => pages(path.join(root, w, 'pages')));
  it('round-trips every starter page byte for byte', () => {
    expect(files.length).toBeGreaterThan(60);
    for (const f of files) {
      const md = body(readFileSync(f, 'utf8'));
      expect(docToMd(mdToDoc(md)), f).toBe(md);
    }
  });
  it('turns most blocks into rich blocks (raw Markdown is the exception)', () => {
    let raw = 0, total = 0;
    for (const f of files) {
      const doc = mdToDoc(body(readFileSync(f, 'utf8')));
      raw += count(doc, 'rawBlock');
      total += (doc.content ?? []).length;
    }
    console.log(`raw blocks: ${raw} of ${total} top-level blocks`);
    expect(raw / total).toBeLessThan(0.1);
  });
  it('parses inline syntax into marks and atoms', () => {
    const nodes = parseInline('See **[[Kael Marrow|Kael]]** and *the `core`* {{src: Web Novel ch 3}} [site](https://x.test).');
    expect(nodes.map((n) => n.type)).toEqual(['text', 'wikiLink', 'text', 'text', 'text', 'text', 'macro', 'text', 'text', 'text']);
    expect(serializeInline(nodes)).toBe('See **[[Kael Marrow|Kael]]** and *the `core`* {{src: Web Novel ch 3}} [site](https://x.test).');
  });
  it('keeps unusual markdown as raw blocks instead of changing it', () => {
    for (const md of ['|a|b|\n|-|-|\n|1|2|\n', '- one\n  - nested\n', 'a  \nhard break\n', '__strong__ text\n', '1. one\n3. three\n', 'Escaped \\*not italic\\*\n']) {
      const doc = mdToDoc(md);
      expect(docToMd(doc), md).toBe(md);
    }
  });
  it('new blocks are separated by one blank line; empty documents stay empty', () => {
    expect(docToMd({ type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: 'a' }] }, { type: 'heading', attrs: { level: 2 }, content: [{ type: 'text', text: 'B' }] }] })).toBe('a\n\n## B\n');
    expect(docToMd(mdToDoc(''))).toBe('');
  });
});

describe('serializing editor-made structures', () => {
  const p = (text: string): PMNode => ({ type: 'paragraph', content: [{ type: 'text', text }] });
  it('nested lists and multi-paragraph items are indented', () => {
    const doc: PMNode = { type: 'doc', content: [{ type: 'bulletList', content: [
      { type: 'listItem', content: [p('one'), { type: 'bulletList', content: [{ type: 'listItem', content: [p('inner')] }] }] },
      { type: 'listItem', content: [p('two'), p('more')] },
    ] }] };
    expect(docToMd(doc)).toBe('- one\n  - inner\n- two\n\n  more\n');
  });
  it('quotes with several paragraphs keep the quote marker on blank lines', () => {
    expect(docToMd({ type: 'doc', content: [{ type: 'blockquote', content: [p('a'), p('b')] }] })).toBe('> a\n>\n> b\n');
  });
});

describe('tables and toggles', () => {
  it('turns GFM tables into table blocks and writes them back unchanged', () => {
    const md = '| Name | Role |\n| --- | :---: |\n| [[Kael Marrow|Kael]] | **lead** |\n| a \\| b |  |\n';
    const doc = mdToDoc(md);
    expect(doc.content?.[0]?.type).toBe('table');
    expect(docToMd(doc)).toBe(md);
  });
  it('toggle sections are directive blocks', () => {
    const md = ':::toggle{title="Family tree"}\nInside.\n:::\n';
    const doc = mdToDoc(md);
    expect(doc.content?.[0]).toMatchObject({ type: 'directive', attrs: { name: 'toggle', params: '{title="Family tree"}' } });
    expect(docToMd(doc)).toBe(md);
  });
});
