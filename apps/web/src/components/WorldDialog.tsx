/** Create a world, or edit how one appears in the library (name, icon, category, tags, colour, folder). */
import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { api, type Folder, type WorldSummary } from '../api';
import { go } from '../router';
import { useApp } from '../store';
import { CATEGORIES, categoryIcon, parseTags } from '../library';
import { EmojiPicker } from './EmojiPicker';
import { LookPicker } from './LookPicker';
import { pathTo } from './FolderTree';
import { deleteWorld } from '../deleteWorld';

const TEMPLATES = {
  series: {
    label: 'Series lore (show / anime / novel)',
    pack: 'series-lore',
    continuities: [{ id: 'wn', name: 'Web Novel', isPrimary: true }, { id: 'adaptation', name: 'Adaptation' }],
    sources: [
      { id: 'wn', name: 'Web Novel', kind: 'web_novel', continuityId: 'wn', units: { label: 'Chapter' } },
      { id: 'adaptation', name: 'Adaptation', kind: 'anime', continuityId: 'adaptation', units: { label: 'Episode' } },
    ],
  },
  campaign: {
    label: 'TTRPG campaign',
    pack: 'ttrpg-campaign',
    continuities: [{ id: 'campaign', name: 'Campaign canon', isPrimary: true }],
    sources: [{ id: 'sessions', name: 'Sessions', kind: 'campaign', continuityId: 'campaign', units: { label: 'Session' } }],
  },
  blank: { label: 'Blank', pack: undefined, continuities: undefined, sources: undefined },
} as const;

const ACCENTS = ['#7c5cff', '#4f8cff', '#22b8cf', '#2fbf71', '#d9a520', '#f08a4b', '#ef5d6f', '#d65db1', '#8d99ae'];

export function WorldDialog({ close, world, folders, folder, knownCategories }: { close: () => void; world?: WorldSummary; folders: Folder[]; folder?: string; knownCategories: string[] }) {
  const qc = useQueryClient();
  const [name, setName] = useState(world?.name ?? '');
  const [description, setDescription] = useState(world?.description ?? '');
  const [icon, setIcon] = useState(world?.icon ?? '');
  const [category, setCategory] = useState(world?.category ?? '');
  const [tags, setTags] = useState((world?.tags ?? []).join(', '));
  const [accent, setAccent] = useState(world?.accent ?? ACCENTS[0]!);
  const [look, setLook] = useState({ skin: world?.skin ?? '', emblemShape: world?.emblemShape ?? '', emblemGlyph: world?.emblemGlyph ?? '' });
  const [dest, setDest] = useState(world?.folder ?? folder ?? '');
  const [tpl, setTpl] = useState<keyof typeof TEMPLATES>('series');
  const [busy, setBusy] = useState(false);
  const categories = [...new Set([...CATEGORIES.map((c) => c.name), ...knownCategories])];

  const save = async () => {
    setBusy(true);
    try {
      const meta = { name: name.trim(), description, icon, category: category.trim(), tags: parseTags(tags), accent, ...look };
      if (world) {
        await api.patch(`/worlds/${world.slug}`, meta);
        if (dest !== (world.folder ?? '')) await api.put(`/worlds/${world.slug}/folder`, { folderId: dest || null });
        await qc.invalidateQueries();
        close();
      } else {
        const t = TEMPLATES[tpl];
        const w = await api.post<{ slug: string }>('/worlds', { ...meta, icon: icon || (category ? categoryIcon(category) : ''), pack: t.pack, continuities: t.continuities, sources: t.sources, folder: dest || undefined });
        await qc.invalidateQueries();
        close();
        go(`/w/${w.slug}`);
      }
    } catch (e) {
      useApp.getState().toast((e as Error).message);
      setBusy(false);
    }
  };
  const title = world ? 'Edit world' : 'New world';
  return (
    <div className="overlay" onMouseDown={close}>
      <form className="dialog world-dialog" role="dialog" aria-modal="true" aria-label={title} onMouseDown={(e) => e.stopPropagation()} onSubmit={(e) => { e.preventDefault(); if (name.trim()) void save(); }}>
        <h3>{title}</h3>
        <div className="row" style={{ alignItems: 'end' }}>
          <div className="f"><span>Icon</span><EmojiPicker value={icon} onChange={setIcon} label="World icon" fallback={categoryIcon(category)} className="big" /></div>
          <label className="f grow">Name<input autoFocus value={name} onChange={(e) => setName(e.target.value)} placeholder="My Series" /></label>
        </div>
        <div className="f"><span>Category</span>
          <div className="chips" role="group" aria-label="Category">
            {categories.map((c) => <button type="button" key={c} className={`chip pick ${category === c ? 'on' : ''}`} aria-pressed={category === c} onClick={() => setCategory(category === c ? '' : c)}>{categoryIcon(c)} {c}</button>)}
          </div>
          <input aria-label="Custom category" placeholder="…or type your own category" value={categories.includes(category) ? '' : category} onChange={(e) => setCategory(e.target.value)} maxLength={40} />
        </div>
        <label className="f">Tags (comma separated)<input value={tags} onChange={(e) => setTags(e.target.value)} placeholder="sci-fi, rewatch, finished" /></label>
        <label className="f">Description<textarea rows={2} value={description} onChange={(e) => setDescription(e.target.value)} /></label>
        <div className="f"><span>Colour</span>
          <div className="swatches" role="group" aria-label="Accent colour">
            {ACCENTS.map((c) => <button type="button" key={c} className={accent === c ? 'on' : ''} style={{ background: c }} aria-label={`Colour ${c}`} aria-pressed={accent === c} onClick={() => setAccent(c)} />)}
            <input type="color" aria-label="Custom colour" value={accent} onChange={(e) => setAccent(e.target.value)} />
          </div>
        </div>
        <LookPicker id={world?.slug} value={look} onChange={setLook} />
        <div className="row">
          {!world && (
            <label className="f grow">Template
              <select value={tpl} onChange={(e) => setTpl(e.target.value as keyof typeof TEMPLATES)}>
                {Object.entries(TEMPLATES).map(([k, v]) => <option key={k} value={k}>{v.label}</option>)}
              </select>
            </label>
          )}
          {folders.length > 0 && (
            <label className="f grow">Folder
              <select value={dest} onChange={(e) => setDest(e.target.value)}>
                <option value="">No folder</option>
                {folders.map((f) => <option key={f.id} value={f.id}>{pathTo(folders, f.id).map((x) => x.name).join(' / ')}</option>)}
              </select>
            </label>
          )}
        </div>
        <div className="row">{world && <button type="button" className="btn ghost danger" onClick={() => void deleteWorld(world, qc).then((gone) => { if (gone) close(); })}>Delete world…</button>}<span className="grow" /><button type="button" className="btn ghost" onClick={close}>Cancel</button><button className="btn primary" disabled={!name.trim() || busy}>{world ? 'Save' : 'Create'}</button></div>
      </form>
    </div>
  );
}
