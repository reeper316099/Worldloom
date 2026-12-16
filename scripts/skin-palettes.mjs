/** Reads the palettes out of apps/web/src/skins.css: { 'prime/dark': { bg: '#05060f', ... }, ... } (hex fallbacks of var(--world-*, #hex) included). */
import { readFileSync } from 'node:fs';

export const SKIN_IDS = ['prime', 'noir', 'blueprint', 'retro', 'paper'];
export function readPalettes(file = 'apps/web/src/skins.css') {
  const css = readFileSync(file, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  const out = {};
  const extra = { dark: {}, light: {} }; // status colours, shared by every skin
  for (const [, selector, body] of css.matchAll(/([^{}]+)\{([^}]*)\}/g)) {
    const vars = Object.fromEntries([...body.matchAll(/--([\w-]+):\s*(?:var\(--[\w-]+,\s*)?(#[0-9a-fA-F]{6})/g)].map((m) => [m[1], m[2].toLowerCase()]));
    const sel = selector.trim();
    const skin = /\[data-skin='(\w+)'\]/.exec(sel)?.[1];
    const theme = /\[data-theme='(dark|light)'\]/.exec(sel)?.[1];
    if (skin && theme) out[`${skin}/${theme}`] = { ...(out[`${skin}/${theme}`] ?? {}), ...vars };
    else if (theme && vars.bg === undefined) Object.assign(extra[theme], vars);
    else if (theme === 'light') out['prime/light'] = { ...(out['prime/light'] ?? {}), ...vars };
    else if (sel.startsWith(':root') && vars.bg) out['prime/dark'] = { ...(out['prime/dark'] ?? {}), ...vars };
  }
  for (const key of Object.keys(out)) Object.assign(out[key], extra[key.split('/')[1]]);
  return out;
}
