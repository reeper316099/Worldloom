import { describe, expect, it } from 'vitest';
import { EMBLEM_GLYPHS, EMBLEM_SHAPES, emblemFor } from '../src/emblem';
import { SKINS, hash32, skinFor } from '../src/skin';

describe('skin assignment', () => {
  it('is stable: the same id always gets the same skin and emblem', () => {
    expect(hash32('saltmarsh')).toBe(hash32('saltmarsh'));
    expect(skinFor('saltmarsh')).toBe(skinFor('saltmarsh'));
    expect(emblemFor('saltmarsh')).toEqual(emblemFor('saltmarsh'));
  });
  it('known ids keep their skin across releases (the hash must never change)', () => {
    expect(hash32('a')).toBe(0xe40c292c);
    expect(hash32('')).toBe(0x811c9dc5);
  });
  it('spreads many ids over all five skins and every frame shape', () => {
    const ids = Array.from({ length: 400 }, (_, i) => `world-${i}`);
    const skins = new Set(ids.map(skinFor));
    expect([...skins].sort()).toEqual([...SKINS].sort());
    expect(new Set(ids.map((i) => emblemFor(i).shape)).size).toBe(EMBLEM_SHAPES.length);
    expect(new Set(ids.map((i) => emblemFor(i).glyph)).size).toBe(EMBLEM_GLYPHS.length);
  });
});
