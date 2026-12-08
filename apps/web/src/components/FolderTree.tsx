/** Sidebar tree of virtual world folders (config/folders.json). Worlds never move on disk. */
import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { api, type Folder, type WorldSummary } from '../api';
import { useApp } from '../store';
import { askConfirm } from './Confirm';
import { Icon } from './Icon';

export const ALL = '__all';
export const UNFILED = '__unfiled';

const DND_WORLD = 'application/x-worldloom-world';
const DND_FOLDER = 'application/x-worldloom-folder';

export function childrenOf(folders: Folder[], parent: string | undefined) {
  return folders.filter((f) => (f.parentId ?? '') === (parent ?? ''));
}

/** Path of folders from the top level down to `id` (for breadcrumbs). */
export function pathTo(folders: Folder[], id: string): Folder[] {
  const out: Folder[] = [];
  let cur = folders.find((f) => f.id === id);
  for (let i = 0; cur && i < 16; i++) {
    out.unshift(cur);
    cur = cur.parentId ? folders.find((f) => f.id === cur!.parentId) : undefined;
  }
  return out;
}

/** World counts per folder, including subfolders. */
function counts(folders: Folder[], worlds: WorldSummary[]) {
  const direct = new Map<string, number>();
  for (const w of worlds) if (w.folder) direct.set(w.folder, (direct.get(w.folder) ?? 0) + 1);
  const total = (id: string): number => (direct.get(id) ?? 0) + childrenOf(folders, id).reduce((s, c) => s + total(c.id), 0);
  return total;
}

export const dragWorld = (e: React.DragEvent, slug: string) => {
  e.dataTransfer.setData(DND_WORLD, slug);
  e.dataTransfer.effectAllowed = 'move';
};

async function moveWorld(slug: string, folderId: string | null) {
  await api.put(`/worlds/${slug}/folder`, { folderId });
}

export function FolderTree({ folders, worlds, selected, onSelect }: { folders: Folder[]; worlds: WorldSummary[]; selected: string; onSelect: (id: string) => void }) {
  const qc = useQueryClient();
  const [open, setOpen] = useState<Record<string, boolean>>(() => { try { return JSON.parse(localStorage.getItem('wl-folders-open') ?? '{}'); } catch { return {}; } });
  const [editing, setEditing] = useState<string>();
  const [over, setOver] = useState<string>();
  const total = counts(folders, worlds);
  const toggle = (id: string) => setOpen((o) => { const n = { ...o, [id]: !o[id] }; try { localStorage.setItem('wl-folders-open', JSON.stringify(n)); } catch { /* private mode */ } return n; });
  const refresh = () => qc.invalidateQueries({ queryKey: ['worlds'] }).then(() => qc.invalidateQueries({ queryKey: ['folders'] }));
  const run = async (fn: () => Promise<unknown>) => { try { await fn(); await refresh(); } catch (e) { useApp.getState().toast((e as Error).message); } };

  const create = (parentId?: string) => run(async () => {
    const f = await api.post<Folder>('/folders', { name: 'New folder', parentId });
    if (parentId) setOpen((o) => ({ ...o, [parentId]: true }));
    setEditing(f.id);
  });
  const rename = (f: Folder, name: string) => { setEditing(undefined); if (name.trim() && name.trim() !== f.name) void run(() => api.patch(`/folders/${f.id}`, { name: name.trim() })); };
  const remove = async (f: Folder) => {
    if (!(await askConfirm({ title: `Delete the folder “${f.name}”?`, message: 'Its worlds and subfolders move up one level; no world is deleted.', confirmLabel: 'Delete folder' }))) return;
    void run(async () => { await api.del(`/folders/${f.id}`); if (selected === f.id) onSelect(f.parentId ?? ALL); });
  };
  const drop = (e: React.DragEvent, target: string | null) => {
    e.preventDefault();
    setOver(undefined);
    const slug = e.dataTransfer.getData(DND_WORLD);
    const folder = e.dataTransfer.getData(DND_FOLDER);
    if (slug) void run(() => moveWorld(slug, target));
    else if (folder && folder !== target) void run(() => api.patch(`/folders/${folder}`, { parentId: target ?? '' }));
  };
  const dropProps = (target: string | null) => ({
    onDragOver: (e: React.DragEvent) => { if ([...e.dataTransfer.types].some((t) => t === DND_WORLD || t === DND_FOLDER)) { e.preventDefault(); setOver(target ?? UNFILED); } },
    onDragLeave: () => setOver(undefined),
    onDrop: (e: React.DragEvent) => drop(e, target),
  });

  const node = (f: Folder, depth: number): React.ReactNode => {
    const kids = childrenOf(folders, f.id);
    const isOpen = !!open[f.id];
    return (
      <li key={f.id} role="treeitem" aria-expanded={kids.length ? isOpen : undefined} aria-selected={selected === f.id}>
        <div className={`ft-row ${selected === f.id ? 'on' : ''} ${over === f.id ? 'drop' : ''}`} style={{ paddingLeft: 6 + depth * 14 }}
          draggable={editing !== f.id} onDragStart={(e) => { e.dataTransfer.setData(DND_FOLDER, f.id); e.dataTransfer.effectAllowed = 'move'; }} {...dropProps(f.id)}>
          <button type="button" className="ft-chev" aria-label={isOpen ? 'Collapse' : 'Expand'} onClick={() => toggle(f.id)} style={{ visibility: kids.length ? 'visible' : 'hidden' }}>{isOpen ? '▾' : '▸'}</button>
          {editing === f.id
            ? <input className="ft-edit" autoFocus onFocus={(e) => e.target.select()} defaultValue={f.name} aria-label="Folder name" onBlur={(e) => rename(f, e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter') (e.target as HTMLInputElement).blur(); if (e.key === 'Escape') setEditing(undefined); }} />
            : <button type="button" className="ft-name" onClick={() => onSelect(f.id)} onDoubleClick={() => setEditing(f.id)} title={f.name}>📁 {f.name}</button>}
          <span className="ft-count">{total(f.id) || ''}</span>
          <span className="ft-actions">
            <button type="button" title="New subfolder" aria-label={`New folder inside ${f.name}`} onClick={() => void create(f.id)}>＋</button>
            <button type="button" title="Rename" aria-label={`Rename ${f.name}`} onClick={() => setEditing(f.id)}>✎</button>
            <button type="button" title="Delete folder" aria-label={`Delete ${f.name}`} onClick={() => void remove(f)}><Icon name="trash" size={13} /></button>
          </span>
        </div>
        {kids.length > 0 && isOpen && <ul role="group">{kids.map((k) => node(k, depth + 1))}</ul>}
      </li>
    );
  };

  return (
    <nav className="folder-tree" aria-label="World folders">
      <div className="ft-head"><span>Folders</span><button type="button" className="btn ghost" title="New folder" aria-label="New folder" onClick={() => void create(selected !== ALL && selected !== UNFILED ? selected : undefined)}>＋ Folder</button></div>
      <ul role="tree">
        <li role="treeitem" aria-selected={selected === ALL}><div className={`ft-row ${selected === ALL ? 'on' : ''}`}><span className="ft-chev" /><button type="button" className="ft-name" onClick={() => onSelect(ALL)}>🌐 All worlds</button><span className="ft-count">{worlds.length}</span></div></li>
        <li role="treeitem" aria-selected={selected === UNFILED}><div className={`ft-row ${selected === UNFILED ? 'on' : ''} ${over === UNFILED ? 'drop' : ''}`} {...dropProps(null)}><span className="ft-chev" /><button type="button" className="ft-name" onClick={() => onSelect(UNFILED)} title="Worlds not in any folder (drop here to take a world out of its folder)">🗂 Unfiled</button><span className="ft-count">{worlds.filter((w) => !w.folder).length || ''}</span></div></li>
        {childrenOf(folders, undefined).map((f) => node(f, 0))}
      </ul>
      {folders.length === 0 && <p className="muted ft-hint">Make folders to sort your worlds. Drag a world onto a folder to move it; folders can go inside folders.</p>}
    </nav>
  );
}

/** Keyboard-friendly alternative to drag and drop on world cards. */
export function MoveToFolder({ slug, folder, folders }: { slug: string; folder?: string; folders: Folder[] }) {
  const qc = useQueryClient();
  const label = (f: Folder) => pathTo(folders, f.id).map((x) => x.name).join(' / ');
  const sorted = [...folders].sort((a, b) => label(a).localeCompare(label(b)));
  return (
    <select className="move-to" aria-label="Move to folder" value={folder ?? ''} onClick={(e) => { e.preventDefault(); e.stopPropagation(); }}
      onChange={async (e) => {
        try { await moveWorld(slug, e.target.value || null); await qc.invalidateQueries({ queryKey: ['worlds'] }); }
        catch (err) { useApp.getState().toast((err as Error).message); }
      }}>
      <option value="">No folder</option>
      {sorted.map((f) => <option key={f.id} value={f.id}>{label(f)}</option>)}
    </select>
  );
}
