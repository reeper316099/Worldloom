/** Settings: the zips under backups/. Bring a world back from one, or delete old ones to free disk space. */
import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from '../api';
import { formatBytes } from '../size';
import { useApp } from '../store';
import { askConfirm } from './Confirm';

interface BackupWorld { slug: string; name: string; exists: boolean; encrypted: boolean }
interface Backup { id: string; library: boolean; reason: string; createdAt: string; bytes: number; worlds: BackupWorld[] }
interface BackupList { backups: Backup[]; totalBytes: number; otherBytes: number }

const WHY: Record<string, string> = { 'pre-world-delete': 'Before deleting', 'pre-bulk-delete': 'Before deleting pages', launch: 'At launch', manual: 'Manual' };
const why = (reason: string) => WHY[reason] ?? reason.replace(/-/g, ' ').replace(/^./, (c) => c.toUpperCase());
const when = (iso: string) => new Date(iso).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' });

export function BackupsCard() {
  const list = useQuery({ queryKey: ['backups'], queryFn: () => api.get<BackupList>('/backups') });
  const qc = useQueryClient();
  const [keep, setKeep] = useState(5);
  const [busy, setBusy] = useState(false);
  const toast = useApp.getState().toast;
  const backups = list.data?.backups ?? [];

  const run = async (job: () => Promise<void>) => {
    setBusy(true);
    try { await job(); } catch (e) { toast((e as Error).message); }
    await qc.invalidateQueries();
    setBusy(false);
  };
  const restore = async (b: Backup, w: BackupWorld) => {
    const ok = await askConfirm({
      title: `Restore “${w.name}”?`,
      message: `${w.exists ? 'It is still in your library, so the backup is added beside it as a copy. Nothing is overwritten.' : 'It comes back to your library.'} This is how it was on ${when(b.createdAt)}.${b.library ? '' : ' Page history is not part of this backup.'}`,
      confirmLabel: 'Restore',
    });
    if (ok) await run(async () => { await api.post('/backups/restore', { id: b.id, world: w.slug }); toast(`Restored “${w.name}”.`); });
  };
  const remove = async (b: Backup) => {
    const gone = b.worlds.filter((w) => !w.exists).map((w) => w.name);
    const ok = await askConfirm({
      title: 'Delete this backup?',
      message: `${b.library ? 'The whole-library backup' : `The backup of “${b.worlds[0]?.name ?? 'this world'}”`} from ${when(b.createdAt)} is removed for good.${gone.length ? ` It holds ${gone.join(', ')}, no longer in your library.` : ''}`,
      confirmLabel: 'Delete backup',
    });
    if (ok) await run(async () => { await api.post('/backups/delete', { id: b.id }); toast('Backup deleted.'); });
  };
  const prune = async () => {
    const ok = await askConfirm({
      title: 'Delete old backups?',
      message: `Keeps the newest ${keep === 1 ? 'backup' : `${keep} backups`} of each world, and of the whole library, and removes the older ones for good.`,
      confirmLabel: 'Delete old backups',
    });
    if (ok) await run(async () => {
      const r = await api.post<{ removed: number; freedBytes: number }>('/backups/prune', { keep });
      toast(r.removed ? `Deleted ${r.removed} ${r.removed === 1 ? 'backup' : 'backups'}, freeing ${formatBytes(r.freedBytes)}.` : 'There was nothing older to delete.');
    });
  };

  return (
    <section className="card backups-card" aria-labelledby="backups-h">
      <h3 id="backups-h">Backups</h3>
      {list.error ? <div role="alert">{(list.error as Error).message}</div> : !list.data ? <div className="muted">…</div> : (
        <>
          <div className="muted">{backups.length} {backups.length === 1 ? 'backup' : 'backups'}, {formatBytes(list.data.totalBytes)} on disk, including {formatBytes(list.data.otherBytes)} of small recovery copies that are always kept.</div>
          {backups.length > 0 && (
            <>
              <div className="row">
                <label className="row">Keep the newest<select className="compact" aria-label="Backups to keep" value={keep} onChange={(e) => setKeep(Number(e.target.value))}>{[1, 3, 5, 10].map((n) => <option key={n} value={n}>{n}</option>)}</select>of each</label>
                <button type="button" className="btn" disabled={busy} onClick={() => void prune()}>Delete older…</button>
              </div>
              <ul className="backup-list">
                {backups.map((b) => (
                  <li key={b.id}>
                    <div className="row">
                      <strong className="grow">{b.library ? 'Whole library' : b.worlds[0]?.name ?? b.id}</strong>
                      <span className="muted">{why(b.reason)} · {when(b.createdAt)} · {formatBytes(b.bytes)}</span>
                      <button type="button" className="btn ghost danger" disabled={busy} aria-label={`Delete backup from ${when(b.createdAt)}`} onClick={() => void remove(b)}>Delete</button>
                    </div>
                    {b.worlds.length === 0 && <div className="muted">This file could not be read.</div>}
                    {b.worlds.map((w) => (
                      <div className="row backup-world" key={w.slug}>
                        <span className="grow">{w.name}{w.exists ? '' : ' (not in your library)'}{w.encrypted ? ' · encrypted' : ''}</span>
                        <button type="button" className="btn" disabled={busy} aria-label={`Restore ${w.name}`} onClick={() => void restore(b, w)}>{w.exists ? 'Restore a copy' : 'Restore'}</button>
                      </div>
                    ))}
                  </li>
                ))}
              </ul>
            </>
          )}
        </>
      )}
    </section>
  );
}
