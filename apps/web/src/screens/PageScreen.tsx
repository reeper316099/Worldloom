import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Icon } from '../components/Icon';
import { Orn } from '../components/Ornaments';
import { Empty, Loading } from '../components/States';
import { useState } from 'react';
import { api, q, type PageView, type PageHidden } from '../api';
import { go, wPath } from '../router';
import { useMode, useWorld } from '../hooks';
import { useApp } from '../store';
import { RenameDialog } from '../components/RenameDialog';
import { useHoverCards } from '../components/HoverCard';
import { useEffect } from 'react';
import { Contents, jumpTo } from '../components/Contents';

export function PageScreen({ w, ref_ }: { w: string; ref_: string }) {
  const { mode, continuity } = useMode();
  const qc = useQueryClient();
  const { data: world } = useWorld(w);
  const [renaming, setRenaming] = useState(false);
  const hover = useHoverCards(w);
  const page = useQuery({
    queryKey: ['page', w, ref_, mode, continuity],
    queryFn: () => api.get<PageView | PageHidden>(`/worlds/${w}/pages/${encodeURIComponent(ref_)}${q({ mode, cont: continuity })}`),
  });
  const id = page.data?.id;
  const back = useQuery({ queryKey: ['back', w, id, mode], enabled: !!id && !page.data?.hidden, queryFn: () => api.get<Array<{ id: string; title: string; slug: string; type: string }>>(`/worlds/${w}/backlinks/${id}${q({ mode })}`) });
  const hist = useQuery({ queryKey: ['hist', w, id], enabled: !!id && mode === 'author' && !page.data?.hidden, queryFn: () => api.get<Array<{ ts: string; summary: string; name?: string }>>(`/worlds/${w}/history/${id}?mode=author`) });
  const reveal = useMutation({
    mutationFn: (key: string) => api.post(`/worlds/${w}/progress/reveal`, { key }),
    onSuccess: (_d, key) => {
      void qc.invalidateQueries();
      useApp.getState().toast('Revealed', { label: 'Undo', run: () => api.post(`/worlds/${w}/progress/reveal`, { key, undo: true }).then(() => qc.invalidateQueries()) });
    },
  });

  // window title comes from the server-filtered view, so a gated page can never leak its title here
  useEffect(() => {
    document.title = page.data ? `${page.data.title} · ${world?.name ?? 'Worldloom'}` : 'Worldloom';
    return () => { document.title = 'Worldloom'; };
  }, [page.data, world?.name]);

  if (page.error) {
    return (
      <Empty title="Page not found">
        <p className="muted">Nothing here yet under that name.</p>
        <a className="btn primary" href={`#/w/${w}/new?title=${encodeURIComponent(ref_)}`}>Create “{ref_}”</a>
      </Empty>
    );
  }
  const d = page.data;
  if (!d) return <Loading label="Loading page" lines={7} />;
  if (d.hidden) {
    return (
      <div className="hero" style={{ textAlign: 'center' }}>
        <h1 className="title muted">{d.title}</h1>
        <p>{d.message}</p>
        {mode === 'reader' && <button className="btn" onClick={() => reveal.mutate(`page:${d.id}`)}>Reveal this page anyway</button>}
      </div>
    );
  }
  const onProseClick = (e: React.MouseEvent) => {
    const anchor = (e.target as HTMLElement).closest('a[href^="#h-"]');
    if (anchor) { e.preventDefault(); jumpTo(anchor.getAttribute('href')!.slice(1)); return; }
    const el = (e.target as HTMLElement).closest('.spoiler-hidden') as HTMLElement | null;
    if (el?.dataset.key) reveal.mutate(`${d.id}:${el.dataset.key}`);
  };
  const onProseKey = (e: React.KeyboardEvent) => {
    const el = e.target as HTMLElement;
    if ((e.key === 'Enter' || e.key === ' ') && el.matches('.spoiler-hidden') && el.dataset.key) { e.preventDefault(); reveal.mutate(`${d.id}:${el.dataset.key}`); }
  };
  return (
    <>
      <div className={`hero page-hero ${d.cover ? 'has-cover' : ''}`}>
        {d.cover && <div className={`page-cover cover-${d.cover}`} />}
        {d.icon && <div className="page-icon" aria-hidden="true">{d.icon}</div>}
        {d.breadcrumbs.length > 0 && <nav className="crumbs" aria-label="Location" style={{ marginBottom: 6 }}>{d.breadcrumbs.map((b) => <span key={b.id}><a href={`#/w/${w}/p/${b.slug}`}>{b.title}</a> ›</span>)}</nav>}
        <div className="row">
          <span className="badge">{d.typeName}</span><span className={`badge ${d.status}`}>{d.status}</span>
          {d.dmOnly && <span className="badge">DM only</span>}
          <span className="grow" />
          {mode === 'author' && <button className="btn ghost" onClick={() => setRenaming(true)}>Rename</button>}
          {world && world.continuities.length > 1 && <a className="btn ghost" href={`#/w/${w}/p/${d.slug}/compare`}><Icon name="compare" size={14} />Compare continuities</a>}
          <a className="btn" href={`#/w/${w}/p/${d.slug}/edit`}><Icon name="edit" size={14} />Edit</a>
        </div>
        <h1 className="title">{d.title}</h1>
        {d.aliases.length > 0 && <div className="muted">Also known as {d.aliases.join(', ')}</div>}
        {world && continuityLabel(world, continuity)}
        {!d.appliesToSelected && <div className="callout warn" style={{ marginTop: 10 }}>This page is not part of the selected continuity; showing it for reference.</div>}
      </div>
      <div className="cols">
        <div className="page-main">
          <Contents html={d.html} />
          <article className="prose" onClick={onProseClick} onKeyDown={onProseKey} {...hover.handlers} dangerouslySetInnerHTML={{ __html: focusableSpoilers(d.html) }} />
        </div>
        <aside className="rail">
          <div className="sticky">
            <Infobox rows={d.infobox.rows} title={d.title} onReveal={mode === 'reader' ? (k) => reveal.mutate(k) : undefined} />
            <div className="card"><h4><Orn name="thread" size={14} />What links here</h4>
              {back.data?.length ? <ul>{back.data.map((b) => <li key={b.id}><a href={`#/w/${w}/p/${b.slug}`}>{b.title}</a></li>)}</ul> : <div className="muted">Nothing yet</div>}
            </div>
            {d.claims.length > 0 && (
              <div className="card claims"><h4>Claims</h4>
                <ul>{d.claims.map((c, i) => <li key={i}><span className={`claim-dot ${c.kind}`} /><span><b>{c.kind}</b> {c.cited ? '' : <span className="warn" title="No citation inside this claim">unsourced · </span>}{c.text.slice(0, 80)}</span></li>)}</ul>
              </div>
            )}
            <div className="card"><h4>Categories & tags</h4>
              <div className="row" style={{ flexWrap: 'wrap' }}>{[...d.categories, ...d.tags.map((t) => '#' + t)].map((c) => <span className="badge" key={c}>{c}</span>)}</div>
            </div>
            {mode === 'author' && (
              <div className="card"><h4>History</h4>
                {hist.data?.length === 0 && <div className="muted">No earlier versions yet</div>}
                {hist.data?.slice(0, 5).map((h) => <div key={h.ts} className="muted" style={{ fontSize: 'var(--text-xs)' }}>{new Date(h.ts).toLocaleString()} — {h.name ?? h.summary}</div>)}
              </div>
            )}
          </div>
        </aside>
      </div>
      {hover.node}
      {renaming && <RenameDialog w={w} id={d.id} title={d.title} close={() => setRenaming(false)} onDone={(slug) => go(wPath(w, 'p', slug))} />}
    </>
  );
}

function continuityLabel(world: { continuities: Array<{ id: string; name: string }> }, c?: string) {
  const name = world.continuities.find((x) => x.id === c)?.name;
  return name ? <div className="pill" style={{ display: 'inline-block', marginTop: 8 }}>Viewing: {name}</div> : null;
}

/** The server draws hidden spoilers as plain boxes; this lets the keyboard reach them too. */
const focusableSpoilers = (html: string) => html.replaceAll('<div class="spoiler-hidden"', '<div class="spoiler-hidden" role="button" tabindex="0"');

function Infobox({ rows, title, onReveal }: { rows: PageView['infobox']['rows']; title: string; onReveal?: (key: string) => void }) {
  return (
    <div className="infobox" style={{ marginBottom: 16 }}>
      <div className="infobox-title">{title}</div>
      {rows.length === 0 && <div className="infobox-row muted">No fields yet</div>}
      {rows.map((r) => (
        <div className={`infobox-row ${r.hidden ? 'gated' : ''}`} key={r.key} title={r.hidden && onReveal ? 'Click to reveal this value' : undefined} {...(r.hidden && r.revealKey && onReveal ? {
          role: 'button', tabIndex: 0, onClick: () => onReveal(r.revealKey!),
          onKeyDown: (e: React.KeyboardEvent) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); onReveal(r.revealKey!); } },
        } : {})}>
          <span className="k">{r.label}</span><span className="v">{Array.isArray(r.value) ? r.value.join(', ') : String(r.value)}</span>
        </div>
      ))}
    </div>
  );
}
