import { useEffect, useRef, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api, type FieldDef, type RawPage } from '../api';
import { go, wPath } from '../router';
import { useTypes, useWorld } from '../hooks';
import { useApp } from '../store';
import { CodeEditor } from '../components/CodeEditor';
import { BlockEditor } from '../blockeditor/BlockEditor';
import { RenameDialog } from '../components/RenameDialog';
import { RevealPicker, type Reveal } from '../components/RevealPicker';
import type { World } from '../api';
import { EmojiPicker } from '../components/EmojiPicker';
import { CoverPicker } from '../components/PageCover';
import { Icon } from '../components/Icon';
import { usePageTree } from '../components/PageTree';
import { allFolders } from '../pagefolders';
import { Loading } from '../components/States';

interface Wrapped { value?: unknown; byContinuity?: Record<string, unknown>; reveal?: unknown; cite?: unknown }
const isWrapped = (v: unknown): v is Wrapped => !!v && typeof v === 'object' && !Array.isArray(v) && ('value' in v || 'byContinuity' in v);
const rawText = (raw: unknown) => (isWrapped(raw) ? asText(raw.value) : String(raw ?? ''));
const withText = (raw: unknown, v: string) => (isWrapped(raw) ? { ...raw, value: v } : v);
const revealOf = (raw: unknown) => (isWrapped(raw) ? (raw.reveal as Reveal | undefined) : undefined);
function withReveal(raw: unknown, r?: Reveal): unknown {
  if (r) return isWrapped(raw) ? { ...raw, reveal: r } : { value: String(raw ?? ''), reveal: r };
  if (!isWrapped(raw)) return raw;
  const { reveal: _drop, ...rest } = raw; // eslint-disable-line @typescript-eslint/no-unused-vars
  return rest.byContinuity && Object.keys(rest.byContinuity).length ? rest : (rest.value ?? '');
}
const asText = (v: unknown) => (Array.isArray(v) ? v.join(', ') : v && typeof v === 'object' ? JSON.stringify(v) : v === undefined || v === null ? '' : String(v));

export function EditorScreen({ w, ref_ }: { w: string; ref_: string }) {
  const raw = useQuery({ queryKey: ['raw', w, ref_], queryFn: () => api.get<RawPage>(`/worlds/${w}/pages/${encodeURIComponent(ref_)}/raw?mode=author`), staleTime: Infinity });
  if (raw.error) return <div className="card">Page not found. <a href={`#/w/${w}`}>Back</a></div>;
  if (!raw.data) return <Loading label="Loading editor" />;
  return <Editor w={w} page={raw.data} />;
}

function Editor({ w, page }: { w: string; page: RawPage }) {
  const types = useTypes(w);
  const { data: world } = useWorld(w);
  const qc = useQueryClient();
  const [body, setBody] = useState(page.body);
  const [fields, setFields] = useState<Record<string, unknown>>(() => Object.fromEntries(Object.entries(page.fields).map(([k, v]) => [k, isWrapped(v) ? { ...v, value: asText(v.value), byContinuity: Object.fromEntries(Object.entries(v.byContinuity ?? {}).map(([c, x]) => [c, asText(x)])) } : asText(v)])));
  const [reveal, setReveal] = useState<Reveal | undefined>(page.reveal as Reveal | undefined);
  const [dmOnly, setDmOnly] = useState(!!page.dmOnly);
  const editorApi = useRef<{ wrap: (open: string, close: string) => void }>();
  const [blockGate, setBlockGate] = useState<Reveal | undefined | false>(false);
  const [applies, setApplies] = useState<'all' | string[]>(page.appliesTo);
  const [meta, setMeta] = useState({ status: page.status, aliases: page.aliases.join(', '), tags: page.tags.join(', ') });
  const [html, setHtml] = useState('');
  const [state, setState] = useState<'saved' | 'saving' | 'dirty' | 'error'>('saved');
  const [renaming, setRenaming] = useState(false);
  const [icon, setIcon] = useState(page.icon ?? '');
  const [cover, setCover] = useState(page.cover ?? '');
  const [picking, setPicking] = useState(false);
  // The folder is saved on its own (not by autosave), so moving the page in the sidebar is never overwritten.
  const tree = usePageTree(w);
  const folder = tree.data?.find((p) => p.id === page.id)?.folder ?? (tree.data ? '' : page.folder ?? '');
  const saveFolder = async (v: string) => {
    if (v.trim() === folder) return;
    try { await api.patch(`/worlds/${w}/pages/${page.id}`, { folder: v }); await tree.refetch(); } catch (e) { useApp.getState().toast((e as Error).message); }
  };
  const [props, setProps] = useState(() => localStorage.getItem('wl-editor-props') !== '0');
  const toggleProps = () => { setProps(!props); try { localStorage.setItem('wl-editor-props', props ? '0' : '1'); } catch { /* private mode */ } };
  const [vim, setVim] = useState(false);
  const [view, setView] = useState<'blocks' | 'source'>(() => (localStorage.getItem('wl-editor-view') === 'source' ? 'source' : 'blocks'));
  const [preview, setPreview] = useState(() => localStorage.getItem('wl-editor-preview') === '1');
  useEffect(() => { try { localStorage.setItem('wl-editor-view', view); localStorage.setItem('wl-editor-preview', preview ? '1' : '0'); } catch { /* private mode */ } }, [view, preview]);
  const showPreview = view === 'source' || preview;
  const [spell, setSpell] = useState(false);
  const dirty = useRef(false);
  const focus = useApp((s) => s.focus);
  const continuity = useApp((s) => s.continuity);
  const type = types.data?.find((t) => t.slug === page.type);

  // live preview (server-rendered so syntax, links and infobox match the real page)
  useEffect(() => {
    const t = setTimeout(() => {
      api.post<{ html: string }>(`/worlds/${w}/render?mode=author`, { body, pageId: page.id, continuity }).then((r) => setHtml(r.html)).catch(() => undefined);
    }, 250);
    return () => clearTimeout(t);
  }, [body, w, page.id, continuity]);

  // debounced autosave; server keeps revisions
  useEffect(() => {
    if (!dirty.current) return;
    setState('dirty');
    const t = setTimeout(async () => {
      setState('saving');
      try {
        const split = (s: string) => s.split(',').map((x) => x.trim()).filter(Boolean);
        const f: Record<string, unknown> = {};
        const conv = (def: { type: string; multiple?: boolean } | undefined, v: unknown) => (def?.type === 'multiselect' || def?.multiple ? split(String(v ?? '')) : v);
        for (const [k, v] of Object.entries(fields)) {
          const def = type?.fields.find((d) => d.key === k);
          const orig = page.fields[k];
          void orig;
          if (isWrapped(v)) {
            const by = Object.fromEntries(Object.entries(v.byContinuity ?? {}).filter(([, x]) => x !== '').map(([c, x]) => [c, conv(def, x)]));
            const val = v.value === '' || v.value === undefined ? undefined : conv(def, v.value);
            if (val === undefined && !Object.keys(by).length) continue;
            f[k] = { ...v, ...(val !== undefined ? { value: val } : { value: undefined }), ...(Object.keys(by).length ? { byContinuity: by } : { byContinuity: undefined }) };
          } else if (v !== '') f[k] = conv(def, v);
        }
        await api.patch(`/worlds/${w}/pages/${page.id}`, { body, icon, cover, fields: f, status: meta.status, aliases: split(meta.aliases), tags: split(meta.tags), appliesTo: applies, reveal: reveal ?? null, dmOnly });
        dirty.current = false;
        setState('saved');
        void qc.invalidateQueries({ queryKey: ['page'] });
      } catch (e) {
        setState('error');
        useApp.getState().toast(`Save failed: ${(e as Error).message}`);
      }
    }, 1200);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [body, fields, meta, applies, reveal, dmOnly, icon, cover]);

  const touch = () => { dirty.current = true; };
  return (
    <>
      <div className="editor-bar">
        <a className="btn ghost" href={`#/w/${w}/p/${page.slug}`}>← Done</a>
        <span className={`save-state ${state}`} aria-live="polite">{state === 'saved' ? 'Saved' : state === 'saving' ? 'Saving…' : state === 'error' ? 'Error' : 'Unsaved changes'}</span>
        <span className="grow" />
        <div className="seg" role="group" aria-label="Editor view">
          <button type="button" className={view === 'blocks' ? 'on' : ''} onClick={() => setView('blocks')} title="Block editor">Blocks</button>
          <button type="button" className={view === 'source' ? 'on' : ''} onClick={() => setView('source')} title="Edit the Markdown source">Source</button>
        </div>
        {view === 'blocks' && <label className="row muted opt"><input type="checkbox" checked={preview} onChange={(e) => setPreview(e.target.checked)} />Preview</label>}
        {view === 'source' && <label className="row muted opt"><input type="checkbox" checked={vim} onChange={(e) => setVim(e.target.checked)} />Vim</label>}
        <label className="row muted opt"><input type="checkbox" checked={spell} onChange={(e) => setSpell(e.target.checked)} />Spellcheck</label>
        {world && view === 'source' && <button className="btn ghost" title="Wrap the selection in a spoiler block" onClick={() => setBlockGate(blockGate === false ? undefined : false)}>▧ Spoiler block</button>}
        <button className="btn ghost" onClick={() => useApp.getState().toggleFocus()}>{focus ? 'Exit focus' : 'Focus'}</button>
        <button className="btn ghost" onClick={() => setRenaming(true)}>Rename</button>
        <button className={`btn ghost ${props ? 'on' : ''}`} aria-pressed={props} onClick={toggleProps}><Icon name="panel" /> Properties</button>
      </div>
      {world && blockGate !== false && (
        <div className="card row" style={{ marginBottom: 12 }}>
          <strong>Wrap selection in spoiler block:</strong>
          <RevealPicker world={world} value={blockGate} label="Block gate" onChange={(r) => setBlockGate(r)} />
          <button className="btn primary" disabled={!blockGate} onClick={() => {
            if (!blockGate) return;
            const attrs = 'arcId' in blockGate ? `arc="${blockGate.arcId}"` : `src="${blockGate.sourceId}" at=${blockGate.at}`;
            editorApi.current?.wrap(`:::spoiler{${attrs}}\n`, '\n:::\n');
            setBlockGate(false);
          }}>Wrap</button>
          <button className="btn ghost" onClick={() => setBlockGate(false)}>Cancel</button>
        </div>
      )}
      <div className={`editor doc ${showPreview ? '' : 'no-preview'} ${props ? '' : 'no-props'}`}>
        <div className="pane main-pane">
          {cover && <div className={`page-cover cover-${cover}`} />}
          <div className={`doc-head ${cover ? 'has-cover' : ''}`}>
            <div className="doc-tools">
              <EmojiPicker value={icon} onChange={(v) => { touch(); setIcon(v); }} label="Page icon" fallback="☺" className={`doc-icon ${icon ? 'set' : ''}`} />
              <button type="button" className="btn ghost small" aria-expanded={picking} onClick={() => setPicking(!picking)}>{cover ? 'Change cover' : 'Add cover'}</button>
            </div>
            {picking && <CoverPicker value={cover} onChange={(v) => { touch(); setCover(v); setPicking(false); }} />}
            <h1 className="doc-title">{page.title}</h1>
          </div>
          {view === 'blocks'
            ? <BlockEditor key={`blocks-${page.id}`} value={body} w={w} world={world} spell={spell} onChange={(v) => { if (v !== body) { touch(); setBody(v); } }} />
            : <CodeEditor key={`source-${page.id}`} apiRef={editorApi} value={body} world={w} vimMode={vim} spell={spell} onChange={(v) => { touch(); setBody(v); }} />}
        </div>
        {showPreview && <div className="pane prev"><article className="prose" dangerouslySetInnerHTML={{ __html: html }} /></div>}
        {props && <aside className="pane form" aria-label="Page properties">
          <label className="f">Status
            <select value={meta.status} onChange={(e) => { touch(); setMeta({ ...meta, status: e.target.value }); }}>
              <option>stub</option><option>draft</option><option>complete</option>
            </select>
          </label>
          <label className="f">Folder
            <input key={folder} defaultValue={folder} list="wl-page-folders" placeholder="Outer/Inner" onBlur={(e) => void saveFolder(e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter') e.currentTarget.blur(); }} />
            <datalist id="wl-page-folders">{allFolders((tree.data ?? []).map((p) => p.folder ?? '')).map((f) => <option key={f} value={f} />)}</datalist>
          </label>
          <label className="f">Aliases (comma separated)<input value={meta.aliases} onChange={(e) => { touch(); setMeta({ ...meta, aliases: e.target.value }); }} /></label>
          <label className="f">Tags<input value={meta.tags} onChange={(e) => { touch(); setMeta({ ...meta, tags: e.target.value }); }} /></label>
          <hr style={{ width: '100%', border: 0, borderTop: '1px solid var(--border)' }} />
          {world && (
            <fieldset style={{ border: '1px solid var(--border)', borderRadius: 'var(--radius-sm)', padding: 8, display: 'grid', gap: 6 }}>
              <legend className="muted" style={{ fontSize: 'var(--text-xs)' }}>Spoiler gate (whole page)</legend>
              <RevealPicker world={world} value={reveal} label="Page gate" onChange={(r) => { touch(); setReveal(r); }} />
              <label className="row"><input type="checkbox" style={{ width: 'auto' }} checked={dmOnly} onChange={(e) => { touch(); setDmOnly(e.target.checked); }} />DM-only (hidden in player view)</label>
            </fieldset>
          )}
          {world && world.continuities.length > 1 && (
            <fieldset style={{ border: '1px solid var(--border)', borderRadius: 'var(--radius-sm)', padding: 8 }}>
              <legend className="muted" style={{ fontSize: 'var(--text-xs)' }}>Applies to</legend>
              <label className="row"><input type="checkbox" style={{ width: 'auto' }} checked={applies === 'all'} onChange={(e) => { touch(); setApplies(e.target.checked ? 'all' : world.continuities.map((c) => c.id)); }} />All continuities</label>
              {applies !== 'all' && world.continuities.map((c) => (
                <label className="row" key={c.id}><input type="checkbox" style={{ width: 'auto' }} checked={applies.includes(c.id)} onChange={(e) => { touch(); setApplies(e.target.checked ? [...applies, c.id] : applies.filter((x) => x !== c.id)); }} />{c.name}</label>
              ))}
            </fieldset>
          )}
          {type?.fields.map((d) => d.perContinuity && world && world.continuities.length > 1 ? (
            <PerContinuity key={d.key} def={d} raw={fields[d.key]} world={world}
              onChange={(next) => { touch(); setFields({ ...fields, [d.key]: next }); }} />
          ) : (
            <FieldInput key={d.key} def={d} world={world} value={rawText(fields[d.key])} reveal={revealOf(fields[d.key])}
              onChange={(v) => { touch(); setFields({ ...fields, [d.key]: withText(fields[d.key], v) }); }}
              onReveal={(r) => { touch(); setFields({ ...fields, [d.key]: withReveal(fields[d.key], r) }); }} />
          ))}
          {!type?.fields.length && <div className="muted">This type has no fields.</div>}
        </aside>}
      </div>
      {renaming && <RenameDialog w={w} id={page.id} title={page.title} close={() => setRenaming(false)} onDone={(slug) => go(wPath(w, 'p', slug, 'edit'))} />}
    </>
  );
}

function FieldInput({ def, value, onChange, world, reveal, onReveal }: { def: FieldDef; value: string; onChange: (v: string) => void; world?: World; reveal?: Reveal; onReveal: (r?: Reveal) => void }) {
  const [gating, setGating] = useState(false);
  const common = { id: 'f-' + def.key, value };
  let input;
  if (def.type === 'select') input = <select {...common} onChange={(e) => onChange(e.target.value)}><option value="" />{def.options?.map((o) => <option key={o}>{o}</option>)}</select>;
  else if (def.type === 'longtext') input = <textarea rows={3} {...common} onChange={(e) => onChange(e.target.value)} />;
  else if (def.type === 'boolean') input = <select {...common} onChange={(e) => onChange(e.target.value)}><option value="" /><option>true</option><option>false</option></select>;
  else input = <input type={def.type === 'number' || def.type === 'stat' ? 'number' : 'text'} {...common} placeholder={def.type === 'relation' ? (def.multiple ? 'Titles, comma separated' : 'Page title') : ''} onChange={(e) => onChange(e.target.value)} />;
  return (
    <div className="f">
      <div className="row"><label htmlFor={'f-' + def.key} className="grow">{def.label}</label>
        {world && <button type="button" className={`btn ghost gate-btn ${reveal ? 'on' : ''}`} aria-label={`Spoiler gate for ${def.label}`} title="Spoiler gate for this value" onClick={() => setGating(!gating)}><Icon name="lock" size={14} /></button>}
      </div>
      {input}
      {world && (gating || reveal) && <RevealPicker world={world} value={reveal} label={`${def.label} gate`} onChange={onReveal} />}
    </div>
  );
}

function PerContinuity({ def, raw, world, onChange }: { def: FieldDef; raw: unknown; world: World; onChange: (v: Wrapped | string) => void }) {
  const continuities = world.continuities;
  const w: Wrapped = isWrapped(raw) ? raw : { value: typeof raw === 'string' ? raw : '' };
  const set = (patch: Partial<Wrapped>) => onChange({ ...w, ...patch });
  const input = (value: string, on: (v: string) => void, label: string) => def.type === 'select'
    ? <select aria-label={label} value={value} onChange={(e) => on(e.target.value)}><option value="" />{def.options?.map((o) => <option key={o}>{o}</option>)}</select>
    : <input aria-label={label} value={value} onChange={(e) => on(e.target.value)} />;
  return (
    <fieldset style={{ border: '1px solid var(--border)', borderRadius: 'var(--radius-sm)', padding: 8, display: 'grid', gap: 6 }}>
      <legend className="muted" style={{ fontSize: 'var(--text-xs)' }}>{def.label} · per continuity</legend>
      <RevealPicker world={world} value={revealOf(w)} label={`${def.label} gate`} onChange={(r) => onChange(withReveal(w, r) as Wrapped | string)} />
      <label className="f">Default{input(asText(w.value), (v) => set({ value: v }), `${def.label} default`)}</label>
      {continuities.map((c) => (
        <label className="f" key={c.id}>{c.name}
          {input(asText(w.byContinuity?.[c.id]), (v) => set({ byContinuity: { ...(w.byContinuity ?? {}), [c.id]: v } }), `${def.label} ${c.name}`)}
        </label>
      ))}
    </fieldset>
  );
}
