/**
 * Skins: every universe (world) wears one of five looks, chosen by a stable hash of its id so it never changes between
 * launches. The palettes live in skins.css; this file only picks and applies one. Nothing is stored.
 */
export const SKINS = ['prime', 'noir', 'blueprint', 'retro', 'paper'] as const;
export type Skin = (typeof SKINS)[number];

export const SKIN_NAMES: Record<Skin, string> = { prime: 'Deep Space', noir: 'Neon Noir', blueprint: 'Blueprint', retro: 'Retro Future', paper: 'Paper Cutout' };

/** 32-bit FNV-1a: tiny, stable across platforms and launches, spreads similar ids well enough for five buckets. */
export function hash32(text: string): number {
  let h = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i);
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  return h >>> 0;
}

/** The skin a universe wears, from its id (a world's slug). */
export const skinFor = (id: string): Skin => SKINS[hash32(id) % SKINS.length]!;

/** Puts a skin on an element (the page root, or a single emblem); no skin means the default Deep Space. */
export function applySkin(el: HTMLElement, skin: Skin | undefined) {
  el.dataset.skin = skin ?? 'prime';
}
