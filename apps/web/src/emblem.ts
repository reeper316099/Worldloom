/**
 * Emblems: every universe gets an original mark (a frame shape and a line glyph) made from its id, so it is told apart by
 * shape and name, never by colour alone. Pure data and a hash: the drawing is in components/Emblem.tsx.
 */
import { hash32, lookOf } from './skin';

export const EMBLEM_SHAPES = ['circle', 'hex', 'diamond', 'squircle', 'oct', 'shield'] as const;
export const EMBLEM_GLYPHS = ['rays', 'cross', 'wave', 'bolt', 'orbit', 'crescent', 'leaf', 'spiral'] as const;
export type EmblemShape = (typeof EMBLEM_SHAPES)[number];
export type EmblemGlyph = (typeof EMBLEM_GLYPHS)[number];

/** Frame outlines on a 64 x 64 grid. */
export const SHAPE_PATHS: Record<EmblemShape, string> = {
  circle: 'M32 4a28 28 0 1 1 0 56a28 28 0 1 1 0-56z',
  hex: 'M32 3l25 14v30L32 61L7 47V17z',
  diamond: 'M32 2l28 30L32 62L4 32z',
  squircle: 'M20 5h24c11 0 15 4 15 15v24c0 11-4 15-15 15H20C9 59 5 55 5 44V20C5 9 9 5 20 5z',
  oct: 'M22 4h20l18 18v20L42 60H22L4 42V22z',
  shield: 'M32 3l24 8v20c0 14-10 24-24 30C18 55 8 45 8 31V11z',
};

/** Inner glyphs, drawn as line art (stroked, not filled). `lock` and `nexus` are used for sealed worlds and the Nexus itself. */
export const GLYPH_PATHS: Record<EmblemGlyph | 'lock' | 'nexus', string> = {
  rays: '<path d="M32 18v-6M32 46v6M18 32h-6M46 32h6M22 22l-4-4M42 42l4 4M42 22l4-4M22 42l-4 4"/><circle cx="32" cy="32" r="6"/>',
  cross: '<path d="M32 16v32M16 32h32"/><circle cx="32" cy="32" r="9"/>',
  wave: '<path d="M14 28q6-8 12 0t12 0 12 0M14 38q6-8 12 0t12 0 12 0"/>',
  bolt: '<path d="M36 14L24 34h10l-4 16 14-22H34z"/>',
  orbit: '<ellipse cx="32" cy="32" rx="16" ry="7" transform="rotate(-25 32 32)"/><circle cx="32" cy="32" r="4"/>',
  crescent: '<path d="M40 16a17 17 0 1 0 0 32a13 13 0 1 1 0-32z"/>',
  leaf: '<path d="M18 46C18 26 30 16 48 16c0 18-10 30-30 30z"/><path d="M18 46L38 26"/>',
  spiral: '<path d="M32 32m0 0a3 3 0 1 1 5 2a8 8 0 1 1-12-3a13 13 0 1 1 20 6"/>',
  lock: '<rect x="21" y="29" width="22" height="16" rx="3"/><path d="M26 29v-5a6 6 0 0 1 12 0v5"/>',
  nexus: '<circle cx="32" cy="32" r="5"/><ellipse cx="32" cy="32" rx="18" ry="8"/><ellipse cx="32" cy="32" rx="18" ry="8" transform="rotate(60 32 32)"/><ellipse cx="32" cy="32" rx="18" ry="8" transform="rotate(120 32 32)"/>',
};

export interface EmblemSpec { shape: EmblemShape; glyph: EmblemGlyph }

/** The emblem a universe wears: what its owner picked, else the automatic one. */
export function emblemFor(id: string): EmblemSpec {
  const auto = autoEmblem(id), pick = lookOf(id);
  return { shape: EMBLEM_SHAPES.find((s) => s === pick?.emblemShape) ?? auto.shape, glyph: EMBLEM_GLYPHS.find((g) => g === pick?.emblemGlyph) ?? auto.glyph };
}

/** The emblem a universe gets from its id: the same id always gives the same mark. */
export function autoEmblem(id: string): EmblemSpec {
  const h = hash32('emblem:' + id);
  return { shape: EMBLEM_SHAPES[h % EMBLEM_SHAPES.length]!, glyph: EMBLEM_GLYPHS[Math.floor(h / EMBLEM_SHAPES.length) % EMBLEM_GLYPHS.length]! };
}
