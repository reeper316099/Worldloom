import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { EMBLEM_GLYPHS, EMBLEM_SHAPES, autoEmblem, emblemFor } from '../src/emblem';
import { SKINS, autoSkin, hash32, setLooks, skinFor } from '../src/skin';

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
  it('a picked look wins, an unknown one is ignored, and clearing it goes back to automatic', () => {
    setLooks([{ slug: 'saltmarsh', skin: 'paper', emblemGlyph: 'leaf' }, { slug: 'other', skin: 'from-a-newer-version' }]);
    expect(skinFor('saltmarsh')).toBe('paper');
    expect(emblemFor('saltmarsh')).toEqual({ shape: autoEmblem('saltmarsh').shape, glyph: 'leaf' });
    expect(skinFor('other')).toBe(autoSkin('other'));
    setLooks([]);
    expect(skinFor('saltmarsh')).toBe(autoSkin('saltmarsh'));
  });
  it('the server accepts exactly the choices the app can draw', () => {
    const go = readFileSync(new URL('../../../go/internal/shared/schemas.go', import.meta.url), 'utf8');
    const list = (name: string) => [...new RegExp(`${name}\\s*=\\s*\\[\\]string\\{([^}]*)\\}`).exec(go)![1]!.matchAll(/"([^"]+)"/g)].map((m) => m[1]);
    expect([list('Skins'), list('EmblemShapes'), list('EmblemGlyphs')]).toEqual([[...SKINS], [...EMBLEM_SHAPES], [...EMBLEM_GLYPHS]]);
  });
  it('spreads many ids over all five skins and every frame shape', () => {
    const ids = Array.from({ length: 400 }, (_, i) => `world-${i}`);
    const skins = new Set(ids.map(skinFor));
    expect([...skins].sort()).toEqual([...SKINS].sort());
    expect(new Set(ids.map((i) => emblemFor(i).shape)).size).toBe(EMBLEM_SHAPES.length);
    expect(new Set(ids.map((i) => emblemFor(i).glyph)).size).toBe(EMBLEM_GLYPHS.length);
  });
});
