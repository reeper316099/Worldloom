import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api, type Folder, type WorldSummary } from '../api';
import { go } from '../router';
import { useFolders, useWorlds } from '../hooks';
import { useApp } from '../store';
import { deleteWorld } from '../deleteWorld';
import { ALL, UNFILED, FolderTree, MoveToFolder, childrenOf, dragWorld, pathTo } from '../components/FolderTree';
import { WorldDialog } from '../components/WorldDialog';
import { Icon } from '../components/Icon';
import { Loading } from '../components/States';
import { Nexus } from '../components/Nexus';
import { formatBytes } from '../size';
import { CATEGORIES, UNCATEGORIZED, categoryIcon } from '../library';

type Sort = 'edited' | 'name' | 'pages' | 'size';
const remember = (k: string, v: string) => { try { localStorage.setItem(k, v); } catch { /* private mode */ } };
const recall = (k: string, d: string) => { try { return localStorage.getItem(k) ?? d; } catch { return d; } };

function JoinDialog({ close }: { close: () => void }) {
  const [folder, setFolder] = useState('');
  const [files, setFiles] = useState<Array<{ file: string; name?: string; sealed: boolean }>>([]);
  const [pass, setPass] = useState('');
  const qc = useQueryClient();
  const list = async () => { try { setFiles(await api.get(`/sync/folder-files?path=${encodeURIComponent(folder)}`)); } catch (e) { useApp.getState().toast((e as Error).message); } };
  const join = async (file: string) => {
    try { const w = await api.post<{ slug: string }>('/sync/join', { path: folder, file, passphrase: pass || undefined }); await qc.invalidateQueries(); close(); go(`/w/${w.slug}`); }
    catch (e) { useApp.getState().toast((e as Error).message); }
  };
  return (
    <div className="overlay" onMouseDown={close}>
      <div className="dialog" role="dialog" aria-modal="true" aria-label="Join synced world" onMouseDown={(e) => e.stopPropagation()}>
        <h3 style={{ margin: 0 }}>Join a synced world</h3>
        <div className="row"><input aria-label="Sync folder" autoFocus placeholder="/path/to/shared/folder" value={folder} onChange={(e) => setFolder(e.target.value)} />
          {window.worldloomDesktop?.chooseFolder && <button className="btn" onClick={async () => { const p = await window.worldloomDesktop?.chooseFolder?.(); if (p) setFolder(p); }}>Choose…</button>}
          <button className="btn" onClick={() => void list()} disabled={!folder}>Look</button></div>
        <label className="f">Passphrase (if the file is sealed)<input type="password" autoComplete="off" value={pass} onChange={(e) => setPass(e.target.value)} /></label>
        {files.map((f) => <button key={f.file} className="btn" style={{ justifyContent: 'flex-start' }} onClick={() => void join(f.file)}>{f.name ?? (f.sealed ? '🔒 sealed world' : f.file)}</button>)}
        {files.length === 0 && <div className="muted">No sync files found yet.</div>}
        <div className="row"><span className="grow" /><button className="btn ghost" onClick={close}>Close</button></div>
      </div>
    </div>
  );
}

export function Home() {
  const [joining, setJoining] = useState(false);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<WorldSummary>();
  const { data, isLoading, error } = useWorlds();
  const folders = useFolders().data?.folders ?? [];
  const [selected, setSelected] = useState(() => recall('wl-folder', ALL));
  const [category, setCategory] = useState<string>();
  const [tag, setTag] = useState<string>();
  const [text, setText] = useState('');
  const [sort, setSort] = useState<Sort>(() => recall('wl-sort', 'edited') as Sort);
  const [grouped, setGrouped] = useState(() => recall('wl-group', '0') === '1');
  const qc = useQueryClient();
  const starters = useQuery({ queryKey: ['starters'], queryFn: () => api.get<Array<{ id: string; name: string; description: string; accent: string; pages: number }>>('/starter-worlds') });

  const select = (id: string) => { setSelected(id); remember('wl-folder', id); if (id === ALL) { setCategory(undefined); setTag(undefined); } };
  const current = folders.find((f) => f.id === selected);
  const folderOk = selected === ALL || selected === UNFILED || !!current;
  const worlds = data ?? [];
  const catOf = (w: WorldSummary) => w.category || UNCATEGORIZED;
  const needle = text.trim().toLowerCase();
  const shown = worlds
    .filter((w) => !folderOk || selected === ALL || (selected === UNFILED ? !w.folder : w.folder === selected))
    .filter((w) => !category || catOf(w) === category)
    .filter((w) => !tag || (w.tags ?? []).includes(tag))
    .filter((w) => !needle || [w.name, w.description, w.category ?? '', ...(w.tags ?? [])].join(' ').toLowerCase().includes(needle))
    .sort((a, b) => (sort === 'name' ? a.name.localeCompare(b.name) : sort === 'pages' ? b.pageCount - a.pageCount : sort === 'size' ? b.sizeBytes - a.sizeBytes : b.lastEdited.localeCompare(a.lastEdited)));
  const subfolders = current && !category && !tag && !needle ? childrenOf(folders, current.id) : [];

  const categoryCounts = new Map<string, number>();
  const tagCounts = new Map<string, number>();
  for (const w of worlds) {
    categoryCounts.set(catOf(w), (categoryCounts.get(catOf(w)) ?? 0) + 1);
    for (const t of w.tags ?? []) tagCounts.set(t, (tagCounts.get(t) ?? 0) + 1);
  }
  const order = [...CATEGORIES.map((c) => c.name), ...[...categoryCounts.keys()].filter((c) => c !== UNCATEGORIZED && !CATEGORIES.some((x) => x.name === c)).sort(), UNCATEGORIZED];
  const usedCategories = order.filter((c) => categoryCounts.has(c));
  const knownCategories = usedCategories.filter((c) => c !== UNCATEGORIZED);

  const install = async (id: string) => {
    try { const w = await api.post<{ slug: string }>(`/starter-worlds/${id}/install`); await qc.invalidateQueries(); go(`/w/${w.slug}`); }
    catch (e) { useApp.getState().toast((e as Error).message); }
  };
  const importBackup = async () => {
    const inp = document.createElement('input');
    inp.type = 'file'; inp.accept = 'application/json,.json';
    inp.onchange = async () => {
      const f = inp.files?.[0]; if (!f) return;
      try { const w = await api.post<{ slug: string }>('/import/backup', { backup: JSON.parse(await f.text()) }); await qc.invalidateQueries(); go(`/w/${w.slug}`); }
      catch (e) { useApp.getState().toast((e as Error).message); }
    };
    inp.click();
  };

  const cards = (list: WorldSummary[]) => (
    <div className="grid world-grid">
      {list.map((w) => <WorldCard key={w.slug} w={w} folders={folders} onEdit={() => setEditing(w)} onTag={setTag} />)}
    </div>
  );
  const demos = starters.data && starters.data.length > 0 && (
    <section className="demos">
      <h3>Demo worlds</h3>
      <div className="grid">
        {starters.data.map((s) => (
          <div key={s.id} className="card demo-card" style={{ ['--card' as string]: s.accent }}>
            <strong>{s.name}</strong> <span className="muted">· {s.pages} pages</span>
            <div className="muted demo-text">{s.description}</div>
            <button className="btn" onClick={() => void install(s.id)}>Open demo world</button>
          </div>
        ))}
      </div>
    </section>
  );

  return (
    <>
      <Nexus worlds={worlds} />
      <header className="lib-head page-head">
        <div className="grow">
          <div className="eyebrow">Library</div>
          <h2 className="title">Your worlds</h2>
          <div className="muted">One wiki per series, game or campaign, stored on this computer as Markdown and JSON.</div>
        </div>
        <button className="btn ghost" onClick={() => setJoining(true)}>Join synced world…</button>
        <button className="btn ghost" onClick={() => void importBackup()}>Import backup…</button>
        <button className="btn primary" onClick={() => setCreating(true)}>＋ New world</button>
      </header>
      {error && <div className="card">Could not reach the local API: {(error as Error).message}. If you started the dev server twice, stop the other copy (only one can own the API port and the data folder) and reload.</div>}
      {isLoading && <Loading label="Loading worlds" />}
      {data && data.length === 0 && (
        <div className="empty">
          <svg className="empty-art" viewBox="0 0 160 90" aria-hidden="true">
            <ellipse cx="80" cy="45" rx="70" ry="22" /><ellipse cx="80" cy="45" rx="70" ry="22" transform="rotate(28 80 45)" /><ellipse cx="80" cy="45" rx="70" ry="22" transform="rotate(-28 80 45)" />
            <circle cx="80" cy="45" r="17" /><circle cx="146" cy="38" r="4" /><circle cx="24" cy="62" r="3" />
          </svg>
          <h2>Welcome to Worldloom</h2>
          <p className="muted">Build a spoiler-aware wiki for any fictional world. Open a demo world below, or start your own.</p>
          <button className="btn primary" onClick={() => setCreating(true)}>Create my first world</button>
        </div>
      )}
      {worlds.length > 0 && (
        <div className="home-split">
          <aside className="lib-side">
            <FolderTree folders={folders} worlds={worlds} selected={folderOk ? selected : ALL} onSelect={select} />
            <nav className="side-box" aria-label="Categories">
              <div className="ft-head"><span>Categories</span></div>
              {usedCategories.map((c) => (
                <button type="button" key={c} className={`side-item ${category === c ? 'on' : ''}`} aria-pressed={category === c} onClick={() => setCategory(category === c ? undefined : c)}>
                  <span aria-hidden="true">{c === UNCATEGORIZED ? '▫️' : categoryIcon(c)}</span><span className="grow">{c}</span><span className="ft-count">{categoryCounts.get(c)}</span>
                </button>
              ))}
            </nav>
            {tagCounts.size > 0 && (
              <nav className="side-box" aria-label="Tags">
                <div className="ft-head"><span>Tags</span></div>
                <div className="chips">
                  {[...tagCounts].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0])).map(([t, n]) => (
                    <button type="button" key={t} className={`chip pick ${tag === t ? 'on' : ''}`} aria-pressed={tag === t} onClick={() => setTag(tag === t ? undefined : t)}>#{t} <span className="muted">{n}</span></button>
                  ))}
                </div>
              </nav>
            )}
          </aside>
          <div className="lib-main">
            <div className="lib-tools">
              <div className="search-box"><Icon name="search" /><input aria-label="Search worlds" placeholder="Search worlds, categories, tags…" value={text} onChange={(e) => setText(e.target.value)} /></div>
              <select aria-label="Sort worlds" value={sort} onChange={(e) => { setSort(e.target.value as Sort); remember('wl-sort', e.target.value); }}>
                <option value="edited">Recently edited</option><option value="name">Name</option><option value="pages">Most pages</option><option value="size">Largest on disk</option>
              </select>
              <button type="button" className={`btn ${grouped ? 'on' : ''}`} aria-pressed={grouped} onClick={() => { setGrouped(!grouped); remember('wl-group', grouped ? '0' : '1'); }}>Group by category</button>
            </div>
            <div className="row folder-crumbs" aria-label="Current folder">
              <button type="button" className="btn ghost" onClick={() => select(ALL)}>All worlds</button>
              {selected === UNFILED && <><span className="muted">/</span><strong>Unfiled</strong></>}
              {current && pathTo(folders, current.id).map((f, i, all) => (
                <span key={f.id} className="row" style={{ gap: 6 }}><span className="muted">/</span>{i === all.length - 1 ? <strong>{f.name}</strong> : <button type="button" className="btn ghost" onClick={() => select(f.id)}>{f.name}</button>}</span>
              ))}
              {category && <button type="button" className="chip on" onClick={() => setCategory(undefined)} aria-label={`Remove category filter ${category}`}>{category} ✕</button>}
              {tag && <button type="button" className="chip on" onClick={() => setTag(undefined)} aria-label={`Remove tag filter ${tag}`}>#{tag} ✕</button>}
            </div>
            {subfolders.length > 0 && (
              <div className="grid folder-grid">
                {subfolders.map((f) => <button type="button" key={f.id} className="card folder-card" onClick={() => select(f.id)}>📁 <strong>{f.name}</strong></button>)}
              </div>
            )}
            {shown.length === 0 && subfolders.length === 0 && (
              <div className="muted none">{needle || category || tag ? 'No worlds match these filters.' : selected === UNFILED ? 'Every world is in a folder.' : 'No worlds in this folder yet. Drag a world onto it in the sidebar, or create one here.'}</div>
            )}
            {grouped
              ? order.map((c) => {
                  const list = shown.filter((w) => catOf(w) === c);
                  return list.length > 0 && <section key={c} className="group"><h3>{c === UNCATEGORIZED ? '▫️' : categoryIcon(c)} {c} <span className="muted">{list.length}</span></h3>{cards(list)}</section>;
                })
              : cards(shown)}
          </div>
        </div>
      )}
      {demos}
      {creating && <WorldDialog close={() => setCreating(false)} folders={folders} folder={current?.id} knownCategories={knownCategories} />}
      {editing && <WorldDialog close={() => setEditing(undefined)} world={editing} folders={folders} knownCategories={knownCategories} />}
      {joining && <JoinDialog close={() => setJoining(false)} />}
    </>
  );
}

/** The card is a plain box with one stretched link; edit and move controls sit above it (no nested controls). */
function WorldCard({ w, folders, onEdit, onTag }: { w: WorldSummary; folders: Folder[]; onEdit: () => void; onTag: (t: string) => void }) {
  const qc = useQueryClient();
  const unlock = (e: React.MouseEvent) => { e.preventDefault(); useApp.getState().setUnlock(w.slug); };
  return (
    <article className="card world-card" draggable onDragStart={(e) => dragWorld(e, w.slug)} style={{ ['--card' as string]: w.accent }}>
      <div className="cover"><span className="cover-icon" aria-hidden="true">{w.locked ? '🔒' : w.icon || categoryIcon(w.category)}</span>
        {w.category && <span className="cat-badge">{w.category}</span>}
      </div>
      <div className="body">
        <h3><a className="card-link" href={`#/w/${w.slug}`} onClick={w.locked ? unlock : undefined}>{w.locked ? '🔒 ' : w.encrypted ? '🔓 ' : ''}{w.name}</a></h3>
        <div className="muted desc">{w.locked ? 'Locked — click to enter your passphrase.' : w.description || 'No description'}</div>
        {(w.tags ?? []).length > 0 && <div className="chips tags">{w.tags.map((t) => <button type="button" key={t} className="chip" onClick={() => onTag(t)}>#{t}</button>)}</div>}
        <div className="row muted meta"><span>{w.pageCount} pages</span><span title={`On disk: ${formatBytes(w.sizeBytes)}, plus ${formatBytes(w.backupBytes)} of backups`}>{formatBytes(w.sizeBytes)}</span><span className="grow" /><span>{w.completeness === undefined ? 'Open to measure' : `${w.completeness}% complete`}</span></div>
        <div className="bar"><i style={{ width: `${w.completeness ?? 0}%` }} /></div>
        <div className="row muted foot">
          <span className="grow">{w.lastEdited ? `Edited ${new Date(w.lastEdited).toLocaleDateString()}` : ''}</span>
          {folders.length > 0 && <MoveToFolder slug={w.slug} folder={w.folder} folders={folders} />}
          {!w.locked && <button type="button" className="btn ghost icon-btn" aria-label={`Edit ${w.name}`} title="Edit world" onClick={onEdit}><Icon name="more" /></button>}
          <button type="button" className="btn ghost icon-btn trash" aria-label={`Delete ${w.name}`} title="Delete world" onClick={() => void deleteWorld(w, qc)}><Icon name="trash" /></button>
        </div>
      </div>
    </article>
  );
}
