import { subscribeEvents } from './desktop';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { api, q, type EntityType, type ListItem, type World, type WorldSummary, type Hit, type FoldersView } from './api';
import { useApp } from './store';
import { setLooks } from './skin';

export const useWorlds = () => useQuery({ queryKey: ['worlds'], queryFn: async () => { const list = await api.get<WorldSummary[]>('/worlds'); setLooks(list); return list; } });
export const useFolders = () => useQuery({ queryKey: ['folders'], queryFn: () => api.get<FoldersView>('/folders') });
export const useWorld = (w: string) => useQuery({ queryKey: ['world', w], queryFn: () => api.get<World>(`/worlds/${w}?mode=author`) });
export const useTypes = (w: string) => useQuery({ queryKey: ['types', w], queryFn: () => api.get<EntityType[]>(`/worlds/${w}/entity-types`) });

/** Everything that depends on spoiler mode is keyed by it, so toggling refetches. */
export function useMode() {
  const mode = useApp((s) => s.mode);
  const continuity = useApp((s) => s.continuity);
  return { mode, continuity };
}
export const useList = (w: string, params: Record<string, string | number | undefined> = {}) => {
  const { mode } = useMode();
  return useQuery({ queryKey: ['list', w, mode, params], queryFn: () => api.get<{ total: number; items: ListItem[] }>(`/worlds/${w}/pages${q({ mode, ...params })}`) });
};
export const useSearch = (w: string, text: string, kind: 'search' | 'suggest' = 'search') => {
  const { mode } = useMode();
  return useQuery({
    queryKey: [kind, w, mode, text], enabled: kind === 'search' ? text.trim().length > 0 : true,
    queryFn: () => api.get<Hit[]>(`/worlds/${w}/${kind}${q({ mode, q: text })}`), placeholderData: (p) => p,
  });
};

/** Live-refresh queries when files change on disk or in another window (SSE). */
export function useLiveEvents() {
  const qc = useQueryClient();
  useEffect(() => {
    let t: number | undefined;
    // coalesce bursts of file/page events into one refresh
    const off = subscribeEvents(() => { window.clearTimeout(t); t = window.setTimeout(() => void qc.invalidateQueries(), 300); });
    return () => { window.clearTimeout(t); off(); };
  }, [qc]);
}
