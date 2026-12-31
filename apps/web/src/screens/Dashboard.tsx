/** A world's home page: banner, pinned pages, an optional welcome page, recent edits and the page types. */
import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api, q, type EntityType, type ListItem, type PageHidden, type PageView, type World } from '../api';
import { go, wPath } from '../router';
import { useList, useMode, useTypes, useWorld, useWorlds } from '../hooks';
import { useApp } from '../store';
import { categoryIcon, typeColor } from '../library';
import { ProgressPanel } from '../components/ProgressPanel';
import { usePageTree } from '../components/PageTree';
import { CoverPicker } from '../components/PageCover';
import { EmojiPicker } from '../components/EmojiPicker';
import { jumpTo } from '../components/Contents';
import { Icon } from '../components/Icon';
import { formatBytes } from '../size';
import { CountUp } from '../components/CountUp';
import { Emblem } from '../components/Emblem';
import { Orn } from '../components/Ornaments';
import { useHoverCards } from '../components/HoverCard';

interface Health { stubs: unknown[]; redLinks: unknown[]; unsourcedClaims: unknown[]; orphans: unknown[]; completeness: number; total: number }
const MAX_PINNED = 12;

export function Dashboard({ w }: { w: string }) {
  const { data: world, error } = useWorld(w);
  const { mode } = useMode();
  const types = useTypes(w);
  const recent = useList(w, { sort: 'updated', order: 'desc', limit: 8 });
  const all = usePageTree(w);
  const health = useQuery({ queryKey: ['health', w], queryFn: () => api.get<Health>(`/worlds/${w}/health-report${q({ mode: 'author' })}`) });
  const disk = useWorlds().data?.find((x) => x.slug === w);
  const [text, setText] = useState('');
  const [editing, setEditing] = useState(false);
  if (error) return <div className="card">Universe not found. <a href="#/">Back to the Nexus</a></div>;
  if (!world) {
    return (
      <div className="home" role="status" aria-label="Loading world">
        <span className="skeleton" style={{ height: 300, borderRadius: 'var(--radius-lg)' }} />
        <div className="home-pins">{[0, 1, 2, 3].map((i) => <span key={i} className="skeleton" style={{ height: 96, borderRadius: 'var(--radius-md)' }} />)}</div>
      </div>
    );
  }

  const pages = all.data ?? [];
  const byId = new Map(pages.map((p) => [p.id, p]));
  const type = (slug?: string) => types.data?.find((t) => t.slug === slug);
  const counts = new Map<string, number>();
  for (const p of pages) if (p.type) counts.set(p.type, (counts.get(p.type) ?? 0) + 1);
  // pages the viewer cannot see are simply absent from `pages`, so they never show here
  const pinned = (world.featured ?? []).flatMap((id) => byId.get(id) ?? []);
  const random = () => { const p = pages[Math.floor(Math.random() * pages.length)]; if (p) go(wPath(w, 'p', p.slug)); };
  const author = mode === 'author';

  return (
    <div className="home" style={{ ['--card' as string]: world.accent }}>
      <header className="home-hero">
        <div className={`home-banner ${/^c[1-8]$/.test(world.cover ?? '') ? `cover-${world.cover}` : 'cover-accent'}`}>
          <span className="home-tex" aria-hidden="true" />
          <span className="home-emblem" aria-hidden="true"><Emblem id={w} size={56} /></span>
          {author && <button type="button" className="btn home-customize" aria-expanded={editing} onClick={() => setEditing(!editing)}><Icon name="edit" size={14} />Customize</button>}
        </div>
        <div className="home-id">
          <span className="home-icon" aria-hidden="true">{world.icon || categoryIcon(world.category)}</span>
          <div className="grow">
            <h1 className="title">{world.name}</h1>
            {world.description && <p className="muted">{world.description}</p>}
            <div className="chips">
              {world.category && <span className="chip">{world.category}</span>}
              {(world.tags ?? []).map((t) => <span className="chip" key={t}>#{t}</span>)}
            </div>
          </div>
          <dl className="home-stats">
            <div><dt>Pages</dt><dd><CountUp id={`${w}:pages`} value={(author ? health.data?.total : undefined) ?? pages.length} /></dd></div>
            <div><dt>Complete</dt><dd><CountUp id={`${w}:complete`} value={health.data?.completeness ?? 0} />%</dd></div>
            <div><dt>Red links</dt><dd><CountUp id={`${w}:red`} value={health.data?.redLinks.length ?? 0} /></dd></div>
          </dl>
        </div>
        <form className="row home-search" onSubmit={(e) => { e.preventDefault(); if (text.trim()) go(wPath(w, 'search') + `?q=${encodeURIComponent(text)}`); }}>
          <input aria-label="Search this world" placeholder="Search pages…  (type:character tag:villain)" value={text} onChange={(e) => setText(e.target.value)} />
          <button className="btn primary">Search</button>
          <button type="button" className="btn" onClick={random}><Icon name="shuffle" size={14} />Random</button>
          <a className="btn" href={`#/w/${w}/new`}>＋ New page</a>
        </form>
      </header>

      {editing && author && <Customize w={w} world={world} pages={pages} done={() => setEditing(false)} />}

      {pinned.length > 0 && (
        <section aria-label="Pinned pages">
          <h2 className="home-h"><Orn name="anchor" size={16} />Pinned<span className="flavor-tag">Anchors</span></h2>
          <div className="home-pins">{pinned.map((p) => <Tile key={p.id} w={w} page={p} type={type(p.type)} color={typeColor(types.data, p.type)} />)}</div>
        </section>
      )}

      <div className="cols">
        <div className="home-main">
          {world.homePage && <Welcome w={w} id={world.homePage} canEdit={author} />}
          <section>
            <h2 className="home-h"><Orn name="constellation" size={16} />Explore</h2>
            <div className="home-types">
              {types.data?.map((t) => (
                <div key={t.slug} className="home-type" style={{ ['--type' as string]: typeColor(types.data, t.slug) }}>
                  <a className="home-type-main" href={`#/w/${w}/search?q=${encodeURIComponent('type:' + t.slug)}`}><b>{counts.get(t.slug) ?? 0}</b><span>{t.name}</span></a>
                  <a className="home-type-add" href={`#/w/${w}/new?type=${t.slug}`} aria-label={`New ${t.name}`} title={`New ${t.name}`}>＋</a>
                </div>
              ))}
            </div>
          </section>
          <section>
            <h2 className="home-h"><Orn name="thread" size={16} />Recently edited</h2>
            {recent.data?.items.length === 0 && (
              <div className="empty">
                <h2>This universe is still blank</h2>
                <p className="muted">Write the first page, or bring a wiki with you.</p>
                <div className="row home-empty-actions"><a className="btn primary" href={`#/w/${w}/new`}>Create a page</a><a className="btn" href={`#/w/${w}/data`}>Import a wiki</a></div>
              </div>
            )}
            <div className="home-pins">{recent.data?.items.map((p) => <Tile key={p.id} w={w} page={byId.get(p.id) ?? p} type={type(p.type)} color={typeColor(types.data, p.type)} />)}</div>
          </section>
        </div>
        <aside className="rail" style={{ display: 'grid', gap: 16, alignContent: 'start' }}>
          <ProgressPanel w={w} world={world} />
          <section className="card">
            <h4>Wiki health</h4>
            {health.data ? (
              <dl className="home-health">
                {([['Stubs', health.data.stubs], ['Red links', health.data.redLinks], ['Unsourced claims', health.data.unsourcedClaims], ['Orphans', health.data.orphans]] as const).map(([label, list]) => (
                  <div key={label}><dt>{label}</dt><dd>{list.length}</dd></div>
                ))}
              </dl>
            ) : <div className="muted">…</div>}
          </section>
          {disk && (
            <section className="card">
              <h4>Disk space</h4>
              <dl className="home-health">
                <div><dt>This world</dt><dd>{formatBytes(disk.sizeBytes)}</dd></div>
                <div><dt>Its backups</dt><dd>{formatBytes(disk.backupBytes)}</dd></div>
              </dl>
            </section>
          )}
        </aside>
      </div>
    </div>
  );
}

function Tile({ w, page, type, color }: { w: string; page: ListItem; type?: EntityType; color: string }) {
  return (
    <a className={`home-tile ${page.hidden ? 'muted' : ''}`} href={`#/w/${w}/p/${page.slug}`} style={{ ['--type' as string]: color }}>
      <span className={`home-tile-art ${page.cover ? `cover-${page.cover}` : ''}`}><span aria-hidden="true">{page.icon || page.title.slice(0, 1)}</span></span>
      <span className="home-tile-title">{page.title}</span>
      <small className="muted">{type?.name ?? page.type}</small>
    </a>
  );
}

/** The welcome text is an ordinary page, so it has the full editor, links and spoiler rules. */
function Welcome({ w, id, canEdit }: { w: string; id: string; canEdit: boolean }) {
  const { mode, continuity } = useMode();
  const hover = useHoverCards(w);
  const page = useQuery({ queryKey: ['page', w, id, mode, continuity], retry: false, queryFn: () => api.get<PageView | PageHidden>(`/worlds/${w}/pages/${encodeURIComponent(id)}${q({ mode, cont: continuity })}`) });
  const d = page.data;
  if (!d || d.hidden) return null;
  const onClick = (e: React.MouseEvent) => {
    const a = (e.target as HTMLElement).closest('a[href^="#h-"]');
    if (a) { e.preventDefault(); jumpTo(a.getAttribute('href')!.slice(1)); }
  };
  return (
    <section className="card home-welcome" aria-label={d.title}>
      {canEdit && <a className="btn ghost small home-welcome-edit" href={`#/w/${w}/p/${d.slug}/edit`}><Icon name="edit" size={13} />Edit</a>}
      <article className="prose" onClick={onClick} {...hover.handlers} dangerouslySetInnerHTML={{ __html: d.html || '<p><em>This welcome page is empty.</em></p>' }} />
      {hover.node}
    </section>
  );
}

function Customize({ w, world, pages, done }: { w: string; world: World; pages: ListItem[]; done: () => void }) {
  const qc = useQueryClient();
  const types = useTypes(w);
  const [find, setFind] = useState('');
  const featured = world.featured ?? [];
  const save = async (patch: Partial<World>) => {
    try { await api.patch(`/worlds/${w}`, patch); await qc.invalidateQueries(); }
    catch (e) { useApp.getState().toast((e as Error).message); }
  };
  const pin = () => {
    const p = pages.find((x) => x.title.toLowerCase() === find.trim().toLowerCase());
    if (!p) { useApp.getState().toast('No page with that title'); return; }
    setFind('');
    if (!featured.includes(p.id)) void save({ featured: [...featured, p.id] });
  };
  const createWelcome = async () => {
    try {
      const kind = types.data?.find((t) => t.slug === 'concept') ?? types.data?.[0];
      if (!kind) return;
      const taken = new Set(pages.map((p) => p.title));
      let title = `Welcome to ${world.name}`;
      for (let i = 2; taken.has(title); i++) title = `Welcome to ${world.name} (${i})`;
      const p = await api.post<{ id: string; slug: string }>(`/worlds/${w}/pages`, { type: kind.slug, title, body: `Say what this world is about and where a reader should start.\n` });
      await save({ homePage: p.id });
      go(wPath(w, 'p', p.slug) + '/edit');
    } catch (e) { useApp.getState().toast((e as Error).message); }
  };
  return (
    <section className="card home-edit" aria-label="Customize home page">
      <div className="row"><strong className="grow">Customize this home page</strong><button type="button" className="btn primary small" onClick={done}>Done</button></div>
      <div className="row" style={{ flexWrap: 'wrap' }}>
        <EmojiPicker value={world.icon ?? ''} onChange={(icon) => void save({ icon })} label="World icon" fallback={categoryIcon(world.category)} />
        <CoverPicker value={world.cover ?? ''} onChange={(cover) => void save({ cover })} />
      </div>
      <label className="f">Welcome section
        <span className="row">
          <select value={world.homePage ?? ''} onChange={(e) => void save({ homePage: e.target.value })}>
            <option value="">None</option>
            {pages.map((p) => <option key={p.id} value={p.id}>{p.title}</option>)}
          </select>
          <button type="button" className="btn" onClick={() => void createWelcome()}>Write a new one</button>
        </span>
      </label>
      <form className="row" onSubmit={(e) => { e.preventDefault(); pin(); }}>
        <input aria-label="Pin a page" value={find} list="wl-pin-pages" placeholder={`Pin a page (${featured.length}/${MAX_PINNED}): type its title…`} onChange={(e) => setFind(e.target.value)} />
        <button className="btn" disabled={featured.length >= MAX_PINNED || !find.trim()}>Pin</button>
        <datalist id="wl-pin-pages">{pages.map((p) => <option key={p.id} value={p.title} />)}</datalist>
      </form>
      <div className="chips">
        {featured.map((id) => {
          const title = pages.find((p) => p.id === id)?.title ?? 'Deleted page';
          return <button type="button" key={id} className="chip" aria-label={`Unpin ${title}`} onClick={() => void save({ featured: featured.filter((x) => x !== id) })}>{title} ✕</button>;
        })}
      </div>
    </section>
  );
}
