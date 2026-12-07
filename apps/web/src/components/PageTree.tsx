/** The world sidebar's page folders: nested, with drag and drop. A folder lives in its pages' `folder` property. */
import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api, q, type ListItem } from '../api';
import { useMode } from '../hooks';
import { useApp } from '../store';
import { askConfirm } from './Confirm';
import { allFolders, height, isWithin, joinPath, MAX_DEPTH, nameOf, parentOf, repath } from '../pagefolders';

const DND_PAGE = 'application/x-worldloom-page';
const DND_PATH = 'application/x-worldloom-pagefolder';
const UNFILED_LIMIT = 200;

/** Every page the viewer can see; hidden stubs carry no folder and are left out. */
export function usePageTree(w: string) {
  const { mode } = useMode();
  return useQuery({
    queryKey: ['pagetree', w, mode],
    queryFn: async () => {
      const out: ListItem[] = [];
      for (let offset = 0; ; offset += 1000) {
        const r = await api.get<{ total: number; items: ListItem[] }>(`/worlds/${w}/pages${q({ mode, offset, limit: 1000 })}`);
        out.push(...r.items.filter((p) => !p.hidden));
        if (offset + 1000 >= r.total) return out;
      }
    },
  });
}

const read = <T,>(key: string, fallback: T): T => { try { return JSON.parse(localStorage.getItem(key) ?? '') as T; } catch { return fallback; } };
const write = (key: string, v: unknown) => { try { localStorage.setItem(key, JSON.stringify(v)); } catch { /* private mode */ } };

export function PageTree({ w }: { w: string }) {
  const qc = useQueryClient();
  const { mode } = useMode();
  const canEdit = mode === 'author';
  const pages = usePageTree(w).data ?? [];
  // A folder with no pages yet exists only on this device.
  const [empty, setEmpty] = useState<string[]>(() => read(`wl-page-folders:${w}`, []));
  const [open, setOpen] = useState<Record<string, boolean>>(() => read(`wl-page-open:${w}`, {}));
  const [editing, setEditing] = useState<string>();
  const [over, setOver] = useState<string>();
  const folders = allFolders([...pages.map((p) => p.folder ?? ''), ...(canEdit ? empty : [])]);

  const keepEmpty = (next: string[]) => { const n = [...new Set(next.filter(Boolean))]; setEmpty(n); write(`wl-page-folders:${w}`, n); };
  const setExpanded = (path: string, v: boolean) => setOpen((o) => { const n = { ...o, [path]: v }; write(`wl-page-open:${w}`, n); return n; });
  const run = async (fn: () => Promise<unknown>) => {
    try { await fn(); } catch (e) { useApp.getState().toast((e as Error).message); }
    await qc.invalidateQueries({ queryKey: ['pagetree', w] });
  };
  const file = (id: string, folder: string) => api.patch(`/worlds/${w}/pages/${id}`, { folder });

  /** Move or rename `from` to `to`, taking its pages and subfolders along. */
  const relocate = async (from: string, to: string) => {
    if (from === to) return;
    if (to && isWithin(to, from)) return useApp.getState().toast('A folder cannot go inside itself.');
    if (to && to.split('/').length + height(from, folders) - 1 > MAX_DEPTH) return useApp.getState().toast(`Folders can be nested at most ${MAX_DEPTH} deep.`);
    if (to && folders.includes(to) && !(await askConfirm({ title: 'Merge folders?', message: `“${to}” already exists. Its pages and these will share one folder.`, confirmLabel: 'Merge' }))) return;
    void run(async () => {
      for (const p of pages) if (p.folder && isWithin(p.folder, from)) await file(p.id, repath(p.folder, from, to));
      keepEmpty(empty.map((f) => repath(f, from, to)));
      if (to) setExpanded(to, !!open[from]);
    });
  };
  const create = (parent: string) => {
    let name = 'New folder';
    for (let i = 2; folders.includes(joinPath(parent, name)); i++) name = `New folder ${i}`;
    keepEmpty([...empty, joinPath(parent, name)]);
    if (parent) setExpanded(parent, true);
    setEditing(joinPath(parent, name));
  };
  const rename = (path: string, value: string) => {
    setEditing(undefined);
    const name = value.replaceAll('/', ' ').trim().slice(0, 80);
    if (name) void relocate(path, joinPath(parentOf(path), name));
  };
  const remove = async (path: string) => {
    if (!(await askConfirm({ title: `Delete the folder “${nameOf(path)}”?`, message: 'Its pages and subfolders move up one level; no page is deleted.', confirmLabel: 'Delete folder' }))) return;
    void run(async () => {
      for (const p of pages) if (p.folder && isWithin(p.folder, path)) await file(p.id, repath(p.folder, path, parentOf(path)));
      keepEmpty(empty.filter((f) => f !== path).map((f) => repath(f, path, parentOf(path))));
    });
  };

  const dropOn = (target: string) => !canEdit ? {} : {
    onDragOver: (e: React.DragEvent) => { if ([...e.dataTransfer.types].some((t) => t === DND_PAGE || t === DND_PATH)) { e.preventDefault(); setOver(target); } },
    onDragLeave: () => setOver(undefined),
    onDrop: (e: React.DragEvent) => {
      e.preventDefault();
      setOver(undefined);
      const id = e.dataTransfer.getData(DND_PAGE);
      const from = e.dataTransfer.getData(DND_PATH);
      if (id) {
        const was = pages.find((p) => p.id === id)?.folder ?? '';
        keepEmpty([...empty, was]); // the folder it left stays, even if now empty
        if (target) setExpanded(target, true);
        void run(() => file(id, target));
      } else if (from) void relocate(from, joinPath(target, nameOf(from)));
    },
  };

  const page = (p: ListItem, depth: number) => (
    <li key={p.id}>
      <a className="pt-page" style={{ paddingLeft: 24 + depth * 12 }} href={`#/w/${w}/p/${p.slug}`} draggable={canEdit}
        onDragStart={(e) => { e.dataTransfer.setData(DND_PAGE, p.id); e.dataTransfer.effectAllowed = 'move'; }}>
        <span aria-hidden="true">{p.icon || '·'}</span><span>{p.title}</span>
      </a>
    </li>
  );

  const node = (path: string, depth: number): React.ReactNode => {
    const isOpen = !!open[path];
    return (
      <li key={path}>
        <div className={`ft-row ${over === path ? 'drop' : ''}`} style={{ paddingLeft: 4 + depth * 12 }} draggable={canEdit && editing !== path}
          onDragStart={(e) => { e.dataTransfer.setData(DND_PATH, path); e.dataTransfer.effectAllowed = 'move'; }} {...dropOn(path)}>
          {editing === path
            ? <input className="ft-edit" autoFocus onFocus={(e) => e.target.select()} defaultValue={nameOf(path)} aria-label="Folder name" onBlur={(e) => rename(path, e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter') (e.target as HTMLInputElement).blur(); if (e.key === 'Escape') setEditing(undefined); }} />
            : <button type="button" className="ft-name" aria-expanded={isOpen} title={path} onClick={() => setExpanded(path, !isOpen)} onDoubleClick={() => canEdit && setEditing(path)}><span aria-hidden="true">{isOpen ? '▾' : '▸'} 📁 </span>{nameOf(path)}</button>}
          {canEdit && (
            <span className="ft-actions">
              {path.split('/').length < MAX_DEPTH && <button type="button" className="ft-chev" aria-label={`New folder inside ${nameOf(path)}`} title="New subfolder" onClick={() => create(path)}>＋</button>}
              <button type="button" className="ft-chev" aria-label={`Rename folder ${nameOf(path)}`} title="Rename" onClick={() => setEditing(path)}>✎</button>
              <button type="button" className="ft-chev" aria-label={`Delete folder ${nameOf(path)}`} title="Delete folder" onClick={() => void remove(path)}>✕</button>
            </span>
          )}
        </div>
        {isOpen && (
          <ul>
            {folders.filter((f) => parentOf(f) === path).map((f) => node(f, depth + 1))}
            {pages.filter((p) => p.folder === path).map((p) => page(p, depth + 1))}
          </ul>
        )}
      </li>
    );
  };

  const loose = pages.filter((p) => !p.folder);
  if (!canEdit && !folders.length) return null;
  return (
    <div className="side-section page-tree">
      <div className={`side-title row ${over === '' ? 'drop' : ''}`} {...dropOn('')}>
        <span className="grow">Folders</span>
        {canEdit && <button type="button" className="ft-chev" aria-label="New page folder" title="New folder" onClick={() => create('')}>＋</button>}
      </div>
      <ul>
        {folders.filter((f) => !parentOf(f)).map((f) => node(f, 0))}
        {loose.length > 0 && (
          <li>
            <div className={`ft-row ${over === '' ? 'drop' : ''}`} style={{ paddingLeft: 4 }} {...dropOn('')}>
              <button type="button" className="ft-name muted" aria-expanded={!!open['']} onClick={() => setExpanded('', !open[''])}><span aria-hidden="true">{open[''] ? '▾' : '▸'} </span>Unfiled ({loose.length})</button>
            </div>
            {open[''] && <ul>{loose.slice(0, UNFILED_LIMIT).map((p) => page(p, 0))}{loose.length > UNFILED_LIMIT && <li className="muted pt-more">{loose.length - UNFILED_LIMIT} more: use search</li>}</ul>}
          </li>
        )}
      </ul>
    </div>
  );
}
