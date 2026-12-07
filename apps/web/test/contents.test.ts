import { describe, expect, it } from 'vitest';
import { contentsTree, type Entry } from '../src/contents';

const flat = (es: Entry[]): string[] => es.flatMap((e) => [`${e.number} ${e.text}`, ...flat(e.children)]);
const h = (text: string, depth: number) => ({ id: 'h-' + text, text, depth });

describe('contents tree', () => {
  it('nests and numbers subheadings', () => {
    expect(flat(contentsTree([h('A', 2), h('B', 3), h('C', 4), h('D', 3), h('E', 2)]))).toEqual(['1 A', '1.1 B', '1.1.1 C', '1.2 D', '2 E']);
  });
  it('copes with skipped levels and a deeper first heading', () => {
    expect(flat(contentsTree([h('A', 3), h('B', 2), h('C', 4)]))).toEqual(['1 A', '2 B', '2.1 C']);
  });
});
