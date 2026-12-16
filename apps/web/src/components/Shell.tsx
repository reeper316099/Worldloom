/** Pieces of the app shell: the library rail, the world section tabs and the breadcrumb trail. */
import { useQuery } from '@tanstack/react-query';
import { api, q, type PageHidden, type PageView } from '../api';
import { useMode, useWorld, useWorlds } from '../hooks';
import { useRoute } from '../router';
import { useApp } from '../store';
import { skinFor } from '../skin';
import { Emblem } from './Emblem';
import { Icon } from './Icon';

/** The world's sections, in two groups: reading/exploring and managing. [route, label, icon] */
export const SECTIONS: Array<Array<[string, string, string]>> = [
  [['', 'Overview', 'home'], ['timeline', 'Timeline', 'timeline'], ['graph', 'Graph', 'graph'], ['tree', 'Trees', 'tree'], ['tiers', 'Tiers', 'tiers'], ['compare', 'Compare', 'compare'], ['boards', 'Tier lists', 'boards']],
  [['canon', 'Canon', 'canon'], ['types', 'Types', 'types'], ['data', 'Import / Export', 'data']],
];
const LABELS: Record<string, string> = Object.fromEntries(SECTIONS.flat().map(([k, l]) => [k, l]));

export function Brand() {
  return <a className="rail-brand" href="#/"><span className="rail-mark" aria-hidden="true" />Worldloom</a>;
}

/** The universe dock: the Nexus and the most recently edited universes, each as its emblem. Names are on the links (and in tooltips). */
export function UniverseDock({ current }: { current?: string }) {
  const { path } = useRoute();
  const { data } = useWorlds();
  const recent = [...(data ?? [])].sort((a, b) => b.lastEdited.localeCompare(a.lastEdited)).slice(0, 8);
  const shown = current && !recent.some((w) => w.slug === current) ? [...recent.slice(0, 7), ...(data ?? []).filter((w) => w.slug === current)] : recent;
  const atNexus = path[0] !== 'w' && path[0] !== 'settings';
  return (
    <div className="dock" role="group" aria-label="Universes">
      <a className={`dock-item ${atNexus ? 'on' : ''}`} href="#/" aria-label="The Nexus" aria-current={atNexus ? 'page' : undefined} title="The Nexus"><Emblem id="nexus" size={30} shape="circle" glyph="nexus" /></a>
      {shown.map((w) => (
        <a key={w.slug} className={`dock-item ${w.slug === current ? 'on' : ''}`} data-skin={skinFor(w.slug)} data-portal={w.locked ? undefined : w.slug} href={`#/w/${w.slug}`}
          aria-label={w.locked ? `${w.name} (sealed)` : w.name} aria-current={w.slug === current ? 'page' : undefined} title={w.name}
          onClick={w.locked ? (e) => { e.preventDefault(); useApp.getState().setUnlock(w.slug); } : undefined}>
          <Emblem id={w.slug} size={30} glyph={w.locked ? 'lock' : undefined} />
        </a>
      ))}
    </div>
  );
}

/** The rail outside a world: the library and settings. */
export function LibraryNav() {
  const { path } = useRoute();
  const on = path[0] === 'settings' ? 'settings' : 'worlds';
  return (
    <nav className="sidebar" aria-label="Worldloom">
      <Brand />
      <UniverseDock />
      <a className={`side-link ${on === 'worlds' ? 'on' : ''}`} href="#/" aria-current={on === 'worlds' ? 'page' : undefined} title="Worlds"><Icon name="canon" /><span>Worlds</span></a>
      <a className={`side-link ${on === 'settings' ? 'on' : ''}`} href="#/settings" aria-current={on === 'settings' ? 'page' : undefined} title="Settings"><Icon name="settings" /><span>Settings</span></a>
    </nav>
  );
}

/** Horizontal tabs for the world's sections, so the side rail can stay about the pages themselves. */
export function WorldTabs({ slug }: { slug: string }) {
  const { path } = useRoute();
  const cur = path[2] === 'p' ? '__page' : path[2] ?? '';
  return (
    <nav className="tabs" aria-label="World sections">
      {SECTIONS.map((group, gi) => (
        <div className="tab-group" key={gi}>
          {gi > 0 && <span className="tab-sep" aria-hidden="true" />}
          {group.map(([k, label, icon]) => (
            <a key={k} className={`tab ${cur === k ? 'on' : ''}`} href={`#/w/${slug}${k ? '/' + k : ''}`} aria-current={cur === k ? 'page' : undefined}><Icon name={icon} size={16} /><span>{label}</span></a>
          ))}
        </div>
      ))}
    </nav>
  );
}

/** Worlds / World name / where you are. The page title shares the page screen's cached request. */
export function Crumbs({ slug }: { slug?: string }) {
  const { path } = useRoute();
  const { data: world } = useWorld(slug ?? '');
  const { mode, continuity } = useMode();
  const [, , kind, ref] = path;
  const pageRef = slug && kind === 'p' ? ref : undefined;
  const page = useQuery({
    queryKey: ['page', slug, pageRef, mode, continuity],
    enabled: !!pageRef,
    queryFn: () => api.get<PageView | PageHidden>(`/worlds/${slug}/pages/${encodeURIComponent(pageRef!)}${q({ mode, cont: continuity })}`),
  });
  const trail: Array<{ label: string; href?: string }> = [{ label: 'Worlds', href: '#/' }];
  if (path[0] === 'settings') trail.push({ label: 'Settings' });
  else if (slug) {
    trail.push({ label: world?.name ?? slug, href: kind ? `#/w/${slug}` : undefined });
    if (pageRef) {
      trail.push({ label: page.data?.title ?? 'Page', href: path[4] ? `#/w/${slug}/p/${ref}` : undefined });
      if (path[4] === 'edit') trail.push({ label: 'Editing' });
      if (path[4] === 'compare') trail.push({ label: 'Compare' });
    } else if (kind === 'new') trail.push({ label: 'New page' });
    else if (kind === 'search') trail.push({ label: 'Search' });
    else if (kind) trail.push({ label: LABELS[kind] ?? kind });
  }
  return (
    <nav className="crumbs" aria-label="Breadcrumb">
      {trail.map((t, i) => {
        const last = i === trail.length - 1;
        return (
          <span className="crumb" key={i}>
            {i > 0 && <Icon name="chevron" size={13} />}
            {t.href && !last ? <a href={t.href}>{t.label}</a> : <span aria-current={last ? 'page' : undefined}>{t.label}</span>}
          </span>
        );
      })}
    </nav>
  );
}
