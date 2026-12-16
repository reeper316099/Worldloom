/**
 * The ornament sprite: small original line drawings (rings, orbits, constellations, a rift mark, star, planet, portal,
 * thread and anchor) defined once and reused with <Orn name="..." />. Mount <OrnamentSprite /> once at the app root.
 * They are decoration or dividers and use the colour of the text around them (currentColor).
 */
const SYMBOLS: Record<string, string> = {
  ring: '<circle cx="32" cy="32" r="26"/><circle cx="32" cy="32" r="18"/>',
  orbit: '<ellipse cx="32" cy="32" rx="28" ry="11" transform="rotate(-20 32 32)"/><circle cx="32" cy="32" r="5"/><circle cx="55" cy="23" r="2.5"/>',
  constellation: '<path d="M8 44L22 26l16 10 18-20"/><circle cx="8" cy="44" r="2.5"/><circle cx="22" cy="26" r="2.5"/><circle cx="38" cy="36" r="2.5"/><circle cx="56" cy="16" r="2.5"/>',
  rift: '<path d="M32 6l-5 14 8 6-9 12 6 8-3 12"/>',
  star: '<path d="M32 8l6 16 17 1-13 11 5 17-15-10-15 10 5-17L9 25l17-1z"/>',
  planet: '<circle cx="32" cy="32" r="14"/><ellipse cx="32" cy="32" rx="28" ry="8" transform="rotate(-18 32 32)"/>',
  portal: '<circle cx="32" cy="32" r="26"/><circle cx="32" cy="32" r="19"/><circle cx="32" cy="32" r="12"/><circle cx="32" cy="32" r="5"/>',
  thread: '<path d="M6 40C20 8 44 56 58 24"/><circle cx="6" cy="40" r="3"/><circle cx="58" cy="24" r="3"/>',
  anchor: '<circle cx="32" cy="14" r="5"/><path d="M32 19v34M20 28h24M12 40c2 10 10 14 20 14s18-4 20-14"/>',
};
export type OrnamentName = keyof typeof SYMBOLS;

export function OrnamentSprite() {
  return (
    <svg width="0" height="0" style={{ position: 'absolute' }} aria-hidden="true" focusable="false">
      <defs>
        {Object.entries(SYMBOLS).map(([name, body]) => (
          <symbol key={name} id={`orn-${name}`} viewBox="0 0 64 64" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" dangerouslySetInnerHTML={{ __html: body }} />
        ))}
      </defs>
    </svg>
  );
}

export function Orn({ name, size = 24 }: { name: OrnamentName; size?: number }) {
  return (
    <svg className="orn" width={size} height={size} aria-hidden="true" focusable="false">
      <use href={`#orn-${name}`} />
    </svg>
  );
}
