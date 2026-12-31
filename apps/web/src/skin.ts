/**
 * Skins: every universe (world) wears one of five looks, chosen by a stable hash of its id so it never changes between
 * launches, unless its owner picked one (kept in world.json). The palettes live in skins.css; this file only picks and
 * applies one.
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

/** What a world's owner picked for it; anything left out (or unknown) is automatic. */
export interface Look { skin?: string; emblemShape?: string; emblemGlyph?: string }
const chosen = new Map<string, Look>();
/** Remembers the choices from the world list, so every emblem and skin in the app agrees. */
export function setLooks(worlds: (Look & { slug: string })[]) {
  chosen.clear();
  for (const w of worlds) if (w.skin || w.emblemShape || w.emblemGlyph) chosen.set(w.slug, w);
}
export const lookOf = (id: string): Look | undefined => chosen.get(id);

/** The skin a universe gets from its id (a world's slug) when nothing is picked. */
export const autoSkin = (id: string): Skin => SKINS[hash32(id) % SKINS.length]!;

/** The skin a universe wears. */
export const skinFor = (id: string): Skin => SKINS.find((s) => s === chosen.get(id)?.skin) ?? autoSkin(id);

/** Puts a skin on an element (the page root, or a single emblem); no skin means the default Deep Space. */
export function applySkin(el: HTMLElement, skin: Skin | undefined) {
  el.dataset.skin = skin ?? 'prime';
}
