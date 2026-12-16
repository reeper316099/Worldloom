/**
 * The Nexus: the home screen. An orbit map of the universes (worlds) with the most recently edited ones nearest the middle,
 * and a "continue" panel for the last one you worked in. Only real worlds and real pages appear; nothing is made up.
 * The full library (folders, filters, create, join, import) sits below it on the same screen.
 */
import type { CSSProperties } from 'react';
import type { WorldSummary } from '../api';
import { useList } from '../hooks';
import { useApp } from '../store';
import { skinFor } from '../skin';
import { Emblem } from './Emblem';
import { Orn } from './Ornaments';

/** How many universes the map shows: 5 on the inner ring and 7 on the outer one. The list below always has all of them. */
const INNER = 5;
const OUTER = 7;

/** Position of node i (of n on its ring) as percentages of the map: an ellipse, starting at the top. */
function spot(i: number, n: number, rx: number, ry: number): CSSProperties {
  const a = -Math.PI / 2 + (2 * Math.PI * i) / n + (rx > 30 ? Math.PI / n : 0);
  return { left: `${50 + rx * Math.cos(a)}%`, top: `${50 + ry * Math.sin(a)}%` };
}

const unlock = (slug: string) => (e: React.MouseEvent) => { e.preventDefault(); useApp.getState().setUnlock(slug); };

function Node({ w, style }: { w: WorldSummary; style: CSSProperties }) {
  return (
    <a className="orbit-node" title={w.name} data-skin={skinFor(w.slug)} data-portal={w.locked ? undefined : w.slug} style={style} href={`#/w/${w.slug}`} onClick={w.locked ? unlock(w.slug) : undefined}
      aria-label={w.locked ? `${w.name} (sealed: enter your passphrase)` : `${w.name}, ${w.pageCount} ${w.pageCount === 1 ? 'page' : 'pages'}`}>
      <Emblem id={w.slug} size={52} glyph={w.locked ? 'lock' : undefined} />
      <span className="orbit-plate">{w.name}</span>
    </a>
  );
}

function Continue({ w }: { w: WorldSummary }) {
  const recent = useList(w.slug, { sort: 'updated', order: 'desc', limit: 3 });
  return (
    <section className="continue glass" data-skin={skinFor(w.slug)} aria-labelledby="continue-h">
      <h2 id="continue-h" className="home-h">Continue</h2>
      <div className="continue-head">
        <Emblem id={w.slug} size={40} />
        <div>
          <a className="continue-name" data-portal={w.slug} href={`#/w/${w.slug}`}>{w.name}</a>
          <div className="muted continue-sub">{w.pageCount} {w.pageCount === 1 ? 'page' : 'pages'}{w.lastEdited ? `, edited ${new Date(w.lastEdited).toLocaleDateString()}` : ''}</div>
        </div>
      </div>
      {recent.data && recent.data.items.length > 0 && (
        <ul className="continue-list">
          {recent.data.items.map((p) => <li key={p.id}><Orn name="thread" size={16} /><a href={`#/w/${w.slug}/p/${p.slug}`}>{p.title}</a></li>)}
        </ul>
      )}
    </section>
  );
}

export function Nexus({ worlds }: { worlds: WorldSummary[] }) {
  if (worlds.length === 0) return null;
  const byRecent = [...worlds].sort((a, b) => b.lastEdited.localeCompare(a.lastEdited));
  const inner = byRecent.slice(0, INNER);
  const outer = byRecent.slice(INNER, INNER + OUTER);
  const more = worlds.length - inner.length - outer.length;
  const last = byRecent.find((w) => !w.locked);
  return (
    <section className="nexus" aria-labelledby="nexus-h">
      <h1 id="nexus-h" className="nexus-title">The Nexus</h1>
      <p className="muted nexus-sub">Every universe, one map</p>
      <div className="nexus-grid">
        <div className="orbit atm-space" role="group" aria-label={`Orbit map of your universes, ${worlds.length} in all`}>
          <svg className="orbit-rings" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true" focusable="false">
            <ellipse cx="50" cy="50" rx="22" ry="30" /><ellipse cx="50" cy="50" rx="41" ry="42" />
          </svg>
          <div className="orbit-core" aria-hidden="true"><Emblem id="nexus" size={64} shape="circle" glyph="nexus" /></div>
          {inner.map((w, i) => <Node key={w.slug} w={w} style={spot(i, inner.length, 22, 30)} />)}
          {outer.map((w, i) => <Node key={w.slug} w={w} style={spot(i, outer.length, 41, 40)} />)}
        </div>
        {last && <Continue w={last} />}
      </div>
      {more > 0 && <p className="muted orbit-more">{more} more {more === 1 ? 'universe is' : 'universes are'} in your library below.</p>}
    </section>
  );
}
