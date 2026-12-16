/**
 * Multiverse kit pieces: the universe tile (emblem and name), the universe card, and the header band.
 * They only use real data passed in by the caller (a world's id, name and counts); nothing here invents numbers.
 */
import type { ReactNode } from 'react';
import { Emblem } from './Emblem';
import { Orn, type OrnamentName } from './Ornaments';
import { SKIN_NAMES, skinFor, type Skin } from '../skin';

/** An emblem with the universe's name under it: the dock and the Nexus use this. The name is always shown, never colour alone. */
export function EmblemTile({ id, name, skin, sealed, current, size = 48 }: { id: string; name: string; skin?: Skin; sealed?: boolean; current?: boolean; size?: number }) {
  return (
    <span className={`emb-tile${current ? ' on' : ''}`} data-skin={skin ?? skinFor(id)}>
      <Emblem id={id} size={size} glyph={sealed ? 'lock' : undefined} />
      <span className="emb-name">{name}</span>
    </span>
  );
}

export interface UniverseCardProps {
  id: string;
  name: string;
  tagline?: string;
  /** real counts only; leave a stat out when it is unknown */
  stats?: Array<{ label: string; value: number }>;
  sealed?: boolean;
  href: string;
  skin?: Skin;
}

/** A universe on the Nexus or the library: a glass card wearing its own skin. The whole card is one link. */
export function UniverseCard({ id, name, tagline, stats, sealed, href, skin }: UniverseCardProps) {
  const sk = skin ?? skinFor(id);
  return (
    <div className="uni-card glass" data-skin={sk}>
      <Emblem id={id} size={56} glyph={sealed ? 'lock' : undefined} />
      <div className="uni-body">
        <h3 className="uni-name"><a className="card-link" href={href}>{name}</a></h3>
        {tagline && <p className="muted uni-tag">{tagline}</p>}
        <div className="uni-meta">
          <span className="badge">{SKIN_NAMES[sk]}</span>
          {sealed && <span className="badge danger">Sealed</span>}
          {stats?.map((s) => <span key={s.label} className="uni-stat"><strong>{s.value}</strong> {s.label}</span>)}
        </div>
      </div>
    </div>
  );
}

/** A header band: title, optional ornament and actions, with the skin's texture on its right-hand third. */
export function Band({ title, kicker, orn, children }: { title: string; kicker?: string; orn?: OrnamentName; children?: ReactNode }) {
  return (
    <header className="band hdr-tex">
      <div className="band-text">
        {kicker && <div className="band-kicker">{kicker}</div>}
        <h2 className="band-title">{orn && <Orn name={orn} size={24} />}{title}</h2>
      </div>
      {children && <div className="band-actions">{children}</div>}
    </header>
  );
}
