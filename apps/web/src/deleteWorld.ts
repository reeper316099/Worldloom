import type { QueryClient } from '@tanstack/react-query';
import { api, type WorldSummary } from './api';
import { askConfirm } from './components/Confirm';
import { useApp } from './store';

/** Asks first, then deletes. Resolves to true when the world is gone. */
export async function deleteWorld(world: WorldSummary, qc: QueryClient): Promise<boolean> {
  const ok = await askConfirm({
    title: `Delete “${world.name}”?`,
    message: world.locked
      ? 'This world is locked, so no backup can be made. Deleting it is permanent.'
      : `Its ${world.pageCount} ${world.pageCount === 1 ? 'page' : 'pages'} will be removed from your library. A zip backup is saved in Worldloom’s backups folder first.`,
    confirmLabel: 'Delete world',
  });
  if (!ok) return false;
  try {
    await api.del(`/worlds/${world.slug}?confirm=yes`);
    try { for (const k of ['wl-page-folders', 'wl-page-open']) localStorage.removeItem(`${k}:${world.slug}`); } catch { /* private mode */ }
    useApp.getState().toast(`Deleted “${world.name}”.`);
    return true;
  } catch (e) {
    useApp.getState().toast((e as Error).message);
    return false;
  } finally {
    await qc.invalidateQueries({ queryKey: ['worlds'] });
    await qc.invalidateQueries({ queryKey: ['folders'] });
  }
}
