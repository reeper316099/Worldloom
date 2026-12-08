/** Import articles from a Fandom / MediaWiki XML export: choose the file, match infobox kinds to types, preview, import. */
import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { api, type EntityType } from '../api';
import { useApp } from '../store';

interface Analysis { site: string; articles: number; redirects: number; merged: number; kinds: Array<{ kind: string; count: number; suggested: string }> }
interface Preview { counts: Record<string, number>; items: Array<{ title: string; type: string; action: string }>; newFields: Record<string, string[]>; dropped: Array<{ name: string; count: number }> }
interface Result { created: number; updated: number; skipped: number; errors: string[]; txId: string }

export function WikiImport({ w, types }: { w: string; types: EntityType[] }) {
  const qc = useQueryClient();
  const toast = useApp.getState().toast;
  const [xml, setXml] = useState('');
  const [found, setFound] = useState<Analysis>();
  const [mapping, setMapping] = useState<Record<string, string>>({});
  const [mode, setMode] = useState('skip');
  const [preview, setPreview] = useState<Preview>();
  const [busy, setBusy] = useState('');
  const path = `/worlds/${w}/import/fandom`;
  const typeName = (slug: string) => types.find((t) => t.slug === slug)?.name ?? slug;

  const run = async (label: string, fn: () => Promise<void>) => {
    setBusy(label);
    try { await fn(); } catch (e) { toast((e as Error).message); }
    setBusy('');
  };
  const choose = (file: File | undefined) => {
    setFound(undefined); setPreview(undefined);
    if (!file) return;
    if (file.size > 100 * 1024 * 1024) return toast('That file is over 100 MB. Export fewer categories at a time.');
    void run('Reading the file…', async () => {
      const text = await file.text();
      const a = await api.post<Analysis>(path, { xml: text, step: 'analyze' });
      setXml(text); setFound(a);
      setMapping(Object.fromEntries(a.kinds.map((k) => [k.kind, k.suggested])));
    });
  };
  const body = (step: string) => ({ xml, mapping, mode, step });
  const commit = () => run('Importing…', async () => {
    const r = await api.post<Result>(path, body('commit'));
    await qc.invalidateQueries();
    setFound(undefined); setPreview(undefined); setXml('');
    toast(`Imported: ${r.created} created, ${r.updated} updated, ${r.skipped} skipped${r.errors.length ? `, ${r.errors.length} errors (${r.errors[0]})` : ''}`, {
      label: 'Undo', run: async () => { await api.post(`/worlds/${w}/tx/${r.txId}/undo`); await qc.invalidateQueries(); toast('Import undone'); },
    });
  });
  const chosen = Object.values(mapping).some(Boolean);

  return (
    <section className="card wiki-import" aria-label="Import from a Fandom wiki">
      <h3>Import from a Fandom wiki</h3>
      <p className="muted">On the wiki, open <code>Special:Export</code>, add the pages of a category, keep only the current revision, and download the XML. Nothing is fetched by Worldloom.</p>
      <label className="btn file-btn">Choose XML file…<input type="file" accept=".xml,text/xml,application/xml" onChange={(e) => { choose(e.target.files?.[0]); e.target.value = ''; }} /></label>
      {busy && <div className="muted" role="status">{busy}</div>}
      {found && (
        <>
          <div><strong>{found.site || 'Wiki export'}</strong>: {found.articles} articles, {found.redirects} redirects (become aliases), {found.merged} tab pages (merged into their article).</div>
          <table className="wiki-kinds">
            <thead><tr><th>Infobox on the wiki</th><th>Articles</th><th>Import as</th></tr></thead>
            <tbody>
              {found.kinds.map((k) => (
                <tr key={k.kind}>
                  <td>{k.kind || <em>No infobox</em>}</td>
                  <td>{k.count}</td>
                  <td>
                    <select aria-label={`Type for ${k.kind || 'articles without an infobox'}`} value={mapping[k.kind] ?? ''} onChange={(e) => { setMapping({ ...mapping, [k.kind]: e.target.value }); setPreview(undefined); }}>
                      <option value="">Don’t import</option>
                      {types.map((t) => <option key={t.slug} value={t.slug}>{t.name}</option>)}
                    </select>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          <div className="row" style={{ flexWrap: 'wrap' }}>
            <select aria-label="If a wiki page already exists" style={{ width: 'auto' }} value={mode} onChange={(e) => { setMode(e.target.value); setPreview(undefined); }}>
              <option value="skip">If a page exists: skip</option><option value="overwrite">If a page exists: overwrite</option><option value="rename">If a page exists: keep both</option>
            </select>
            <button className="btn" disabled={!chosen || !!busy} onClick={() => void run('Preparing the preview…', async () => setPreview(await api.post<Preview>(path, body('preview'))))}>Preview wiki import</button>
            <button className="btn primary" disabled={!preview || !!busy} onClick={() => void commit()}>Import wiki pages</button>
          </div>
        </>
      )}
      {preview && (
        <div className="wiki-preview">
          <div className="chips">{Object.entries(preview.counts).map(([k, n]) => <span className="chip" key={k}>{k}: {n}</span>)}</div>
          {Object.entries(preview.newFields).map(([slug, labels]) => <div key={slug}>New fields added to <strong>{typeName(slug)}</strong>: <span className="muted">{labels.join(', ')}</span></div>)}
          {preview.dropped.length > 0 && <div>Wiki templates left out: <span className="muted">{preview.dropped.map((d) => `${d.name} ×${d.count}`).join(', ')}</span></div>}
          <div className="wiki-list">{preview.items.map((i) => <div key={i.title} className="muted"><b>{i.action}</b> · {i.title} ({typeName(i.type)})</div>)}</div>
        </div>
      )}
      <div className="muted" style={{ fontSize: 'var(--text-xs)' }}>Images and citations are not carried over, and imported pages have no spoiler gates yet. A backup is taken first, and the import can be undone from the message that follows (added fields stay).</div>
    </section>
  );
}
