import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '../api';
import { go } from '../router';
import { useFolders, useWorlds } from '../hooks';
import { ALL, UNFILED, FolderTree, MoveToFolder, childrenOf, dragWorld, pathTo } from '../components/FolderTree';
import { useQuery } from '@tanstack/react-query';
import { useApp } from '../store';

const TEMPLATES = {
  series: {
    label: 'Series lore (manhwa / anime / novel)',
    continuities: [{ id: 'wn', name: 'Web Novel', isPrimary: true }, { id: 'adaptation', name: 'Adaptation' }],
    sources: [
      { id: 'wn', name: 'Web Novel', kind: 'web_novel', continuityId: 'wn', units: { label: 'Chapter' } },
      { id: 'adaptation', name: 'Adaptation', kind: 'anime', continuityId: 'adaptation', units: { label: 'Episode' } },
    ],
  },
  campaign: {
    label: 'TTRPG campaign',
    continuities: [{ id: 'campaign', name: 'Campaign canon', isPrimary: true }],
    sources: [{ id: 'sessions', name: 'Sessions', kind: 'campaign', continuityId: 'campaign', units: { label: 'Session' } }],
  },
  blank: { label: 'Blank', continuities: undefined, sources: undefined },
} as const;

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
  const { data, isLoading, error } = useWorlds();
  const folders = useFolders().data?.folders ?? [];
  const [selected, setSelected] = useState<string>(() => localStorage.getItem('wl-folder') ?? ALL);
  const select = (id: string) => { setSelected(id); try { localStorage.setItem('wl-folder', id); } catch { /* private mode */ } };
  const current = folders.find((f) => f.id === selected);
  const folderOk = selected === ALL || selected === UNFILED || !!current;
  const shown = (data ?? []).filter((w) => !folderOk || selected === ALL || (selected === UNFILED ? !w.folder : w.folder === selected));
  const subfolders = current ? childrenOf(folders, current.id) : [];
  const [creating, setCreating] = useState(false);
  const qc = useQueryClient();
  const starters = useQuery({ queryKey: ['starters'], queryFn: () => api.get<Array<{ id: string; name: string; description: string; accent: string; pages: number }>>('/starter-worlds') });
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
  const demos = starters.data && starters.data.length > 0 && (
        <>
          <h3 style={{ margin: '32px 0 12px' }}>Demo worlds</h3>
          <div className="grid">
            {starters.data.map((s) => (
              <div key={s.id} className="card">
                <strong>{s.name}</strong> <span className="muted">· {s.pages} pages</span>
                <div className="muted" style={{ margin: '6px 0 12px' }}>{s.description}</div>
                <button className="btn" onClick={() => void install(s.id)}>Open demo world</button>
              </div>
            ))}
          </div>
        </>
      );
  return (
    <>
      <div className="row" style={{ marginBottom: 24 }}>
        <div className="grow">
          <h1 className="title">Your worlds</h1>
          <div className="muted">One wiki per series or campaign. Everything is stored locally as Markdown and JSON.</div>
        </div>
        <button className="btn" onClick={() => setJoining(true)}>Join synced world…</button>
        <button className="btn" onClick={() => void importBackup()}>Import backup…</button>
        <button className="btn primary" onClick={() => setCreating(true)}>＋ New world</button>
      </div>
      {error && <div className="card">Could not reach the local API: {(error as Error).message}. If you started the dev server twice, stop the other copy (only one can own the API port and the data folder) and reload.</div>}
      {isLoading && <div className="muted">Loading…</div>}
      {data && data.length === 0 && (
        <div className="card" style={{ textAlign: 'center', padding: 48 }}>
          <h2 style={{ marginTop: 0 }}>Welcome to Worldloom</h2>
          <p className="muted">Build a spoiler-aware wiki for any fictional world. Open a demo world below, or start your own.</p>
          <button className="btn primary" onClick={() => setCreating(true)}>Create my first world</button>
        </div>
      )}
      {(!data || data.length === 0) && demos}
      {data && data.length > 0 && (
      <div className="home-split">
        <FolderTree folders={folders} worlds={data} selected={folderOk ? selected : ALL} onSelect={select} />
        <div>
          <div className="row folder-crumbs" aria-label="Current folder">
            <button type="button" className="btn ghost" onClick={() => select(ALL)}>All worlds</button>
            {selected === UNFILED && <><span className="muted">/</span><strong>Unfiled</strong></>}
            {current && pathTo(folders, current.id).map((f, i, all) => (
              <span key={f.id} className="row" style={{ gap: 6 }}><span className="muted">/</span>{i === all.length - 1 ? <strong>{f.name}</strong> : <button type="button" className="btn ghost" onClick={() => select(f.id)}>{f.name}</button>}</span>
            ))}
          </div>
          {subfolders.length > 0 && (
            <div className="grid folder-grid">
              {subfolders.map((f) => (
                <button type="button" key={f.id} className="card folder-card" onClick={() => select(f.id)}>📁 <strong>{f.name}</strong></button>
              ))}
            </div>
          )}
          {shown.length === 0 && subfolders.length === 0 && <div className="muted" style={{ padding: '24px 4px' }}>{selected === UNFILED ? 'Every world is in a folder.' : 'No worlds in this folder yet. Drag a world onto it in the sidebar, or create one here.'}</div>}
      <div className="grid">
        {shown.map((w) => (
          <a key={w.slug} className="card world-card" href={`#/w/${w.slug}`} draggable onDragStart={(e) => dragWorld(e, w.slug)} onClick={w.locked ? (e) => { e.preventDefault(); useApp.getState().setUnlock(w.slug); } : undefined}>
            <div className="cover" style={{ background: `linear-gradient(135deg, ${w.accent}, var(--accent))` }} />
            <div className="body">
              <h3 style={{ margin: '0 0 4px' }}>{w.locked ? '🔒 ' : w.encrypted ? '🔓 ' : ''}{w.name}</h3>
              <div className="muted" style={{ minHeight: 40 }}>{w.locked ? 'Locked — click to enter your passphrase.' : w.description || 'No description'}</div>
              <div className="row muted" style={{ fontSize: '.8rem', margin: '10px 0 6px' }}>
                <span>{w.pageCount} pages</span><span className="grow" /><span>{w.completeness}% complete</span>
              </div>
              <div className="bar"><i style={{ width: `${w.completeness}%` }} /></div>
              <div className="row muted" style={{ fontSize: '.75rem', marginTop: 8 }}>
                <span className="grow">{w.lastEdited ? `Edited ${new Date(w.lastEdited).toLocaleDateString()}` : ''}</span>
                {folders.length > 0 && <MoveToFolder slug={w.slug} folder={w.folder} folders={folders} />}
              </div>
            </div>
          </a>
        ))}
      </div>
        </div>
      </div>
      )}
      {data && data.length > 0 && demos}
      {creating && <NewWorld close={() => setCreating(false)} folder={current?.id} />}
      {joining && <JoinDialog close={() => setJoining(false)} />}
    </>
  );
}

function NewWorld({ close, folder }: { close: () => void; folder?: string }) {
  const [name, setName] = useState('');
  const [tpl, setTpl] = useState<keyof typeof TEMPLATES>('series');
  const [accent, setAccent] = useState('#7c5cff');
  const [busy, setBusy] = useState(false);
  const qc = useQueryClient();
  const create = async () => {
    setBusy(true);
    try {
      const t = TEMPLATES[tpl];
      const w = await api.post<{ slug: string }>('/worlds', { name, accent, pack: tpl === 'campaign' ? 'ttrpg-campaign' : tpl === 'series' ? 'series-lore' : undefined, continuities: t.continuities, sources: t.sources, folder });
      await qc.invalidateQueries();
      close();
      go(`/w/${w.slug}`);
    } catch (e) {
      useApp.getState().toast((e as Error).message);
      setBusy(false);
    }
  };
  return (
    <div className="overlay" onMouseDown={close}>
      <form className="dialog" role="dialog" aria-modal="true" aria-label="New world" onMouseDown={(e) => e.stopPropagation()} onSubmit={(e) => { e.preventDefault(); if (name.trim()) void create(); }}>
        <h3 style={{ margin: 0 }}>New world</h3>
        <label className="f">Name<input autoFocus value={name} onChange={(e) => setName(e.target.value)} placeholder="My Series" /></label>
        <label className="f">Template
          <select value={tpl} onChange={(e) => setTpl(e.target.value as keyof typeof TEMPLATES)}>
            {Object.entries(TEMPLATES).map(([k, v]) => <option key={k} value={k}>{v.label}</option>)}
          </select>
        </label>
        <label className="f">Accent color<input type="color" value={accent} onChange={(e) => setAccent(e.target.value)} style={{ height: 36, padding: 2 }} /></label>
        <div className="row"><span className="grow" /><button type="button" className="btn ghost" onClick={close}>Cancel</button><button className="btn primary" disabled={!name.trim() || busy}>Create</button></div>
      </form>
    </div>
  );
}
