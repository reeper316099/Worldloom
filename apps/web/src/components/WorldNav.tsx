/** The world sidebar: identity, quick search, new page, and every section of the world. */
import { useRoute, go } from '../router';
import { useTypes, useWorld } from '../hooks';
import { useApp } from '../store';
import { categoryIcon, typeColor } from '../library';
import { Icon } from './Icon';
import { PageTree } from './PageTree';

const SECTIONS: Array<{ title: string; items: Array<[string, string, string]> }> = [
  { title: 'World', items: [['', 'Overview', 'home'], ['timeline', 'Timeline', 'timeline'], ['graph', 'Graph', 'graph'], ['tree', 'Trees', 'tree']] },
  { title: 'Analyze', items: [['tiers', 'Tiers', 'tiers'], ['compare', 'Compare', 'compare'], ['boards', 'Tier lists', 'boards']] },
  { title: 'Manage', items: [['canon', 'Canon', 'canon'], ['types', 'Types', 'types'], ['data', 'Import / Export', 'data']] },
];

export function WorldNav({ slug }: { slug: string }) {
  const { path } = useRoute();
  const { data: world } = useWorld(slug);
  const types = useTypes(slug);
  const cur = path[2] && path[2] !== 'p' ? path[2] : path[2] === 'p' ? '__page' : '';
  return (
    <nav className="sidebar" aria-label="World sections">
      <a className="side-world" href={`#/w/${slug}`} title={world?.name ?? slug}>
        <span className="side-world-icon" aria-hidden="true">{world?.icon || categoryIcon(world?.category)}</span>
        <span className="side-world-name">{world?.name ?? slug}<small>{world?.category ?? 'World'}</small></span>
      </a>
      <button type="button" className="side-link" title="Search" onClick={() => useApp.getState().openPalette('command')}><Icon name="search" /><span className="grow">Search</span><kbd>⌘K</kbd></button>
      <button type="button" className="side-link" title="New page" onClick={() => go(`/w/${slug}/new`)}><Icon name="plus" /><span className="grow">New page</span></button>
      <div className="side-scroll">
        {SECTIONS.map((s) => (
          <div key={s.title} className="side-section">
            <div className="side-title">{s.title}</div>
            {s.items.map(([k, label, icon]) => (
              <a key={k} className={`side-link ${cur === k ? 'on' : ''}`} href={`#/w/${slug}${k ? '/' + k : ''}`} aria-current={cur === k ? 'page' : undefined} title={label}><Icon name={icon} /><span>{label}</span></a>
            ))}
          </div>
        ))}
        <PageTree key={slug} w={slug} />
        {!!types.data?.length && (
          <div className="side-section">
            <div className="side-title">Page types</div>
            {types.data.map((t) => <a key={t.slug} className="side-link" title={t.name} href={`#/w/${slug}/search?q=${encodeURIComponent('type:' + t.slug)}`}><span className="side-dot" style={{ background: typeColor(types.data, t.slug) }} /><span>{t.name}</span></a>)}
          </div>
        )}
      </div>
      <a className="side-link side-foot" href="#/" title="All worlds"><Icon name="home" /><span>All worlds</span></a>
    </nav>
  );
}
