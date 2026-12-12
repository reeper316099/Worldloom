/** A small set of line icons (24px grid, drawn for this app) so navigation does not depend on emoji fonts. */
const P: Record<string, string> = {
  home: 'M3 11l9-7 9 7M5 10v10h14V10M10 20v-6h4v6',
  graph: 'M6 7a2 2 0 100-4 2 2 0 000 4zM18 9a2 2 0 100-4 2 2 0 000 4zM12 21a2 2 0 100-4 2 2 0 000 4zM7.5 6.5l9 .5M7 6.8l4 10.4M17 8.8l-4 8.4',
  tree: 'M12 3v5M5 14v-3h14v3M12 8v3M3 14h4v5H3zM10 14h4v5h-4zM17 14h4v5h-4z',
  timeline: 'M3 12h18M7 12V7M12 12v5M17 12V8M7 5.5v.1M12 19v.1M17 6v.1',
  tiers: 'M4 18h16M6 12h12M9 6h6',
  compare: 'M8 4v16M8 4L4 8m4-4l4 4M16 20V4m0 16l-4-4m4 4l4-4',
  boards: 'M4 4h16v4H4zM4 10h10v4H4zM4 16h13v4H4z',
  canon: 'M5 4h11a3 3 0 013 3v13H8a3 3 0 01-3-3V4zM5 17a3 3 0 013-3h11',
  types: 'M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z',
  data: 'M12 3v12m0 0l-4-4m4 4l4-4M4 17v3h16v-3',
  search: 'M11 18a7 7 0 100-14 7 7 0 000 14zM20 20l-4-4',
  plus: 'M12 5v14M5 12h14',
  settings: 'M12 15a3 3 0 100-6 3 3 0 000 6zM19 12l2-1-2-4-2 1-2-1-1-3H10L9 7 7 8 5 7 3 11l2 1-2 1 2 4 2-1 2 1 1 3h4l1-3 2-1 2 1 2-4z',
  progress: 'M4 20V10m6 10V4m6 16v-7M3 20h18',
  edit: 'M4 20h4l11-11-4-4L4 16zM13 7l4 4',
  more: 'M5 12h.01M12 12h.01M19 12h.01',
  trash: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5',
  panel: 'M4 5h16v14H4zM15 5v14',
  link: 'M10 14a4 4 0 005.7 0l3-3a4 4 0 00-5.7-5.7l-1.5 1.5M14 10a4 4 0 00-5.7 0l-3 3a4 4 0 005.7 5.7l1.5-1.5',
  lock: 'M6 11h12v9H6zM9 11V8a3 3 0 016 0v3',
  eye: 'M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12zM12 15a3 3 0 100-6 3 3 0 000 6z',
  moon: 'M20 14.5A8 8 0 019.5 4a8 8 0 1010.5 10.5z',
  sun: 'M12 16a4 4 0 100-8 4 4 0 000 8zM12 2v2M12 20v2M2 12h2M20 12h2M5 5l1.5 1.5M17.5 17.5L19 19M19 5l-1.5 1.5M6.5 17.5L5 19',
  monitor: 'M3 5h18v11H3zM9 20h6M12 16v4',
  shuffle: 'M3 7h4l10 10h4M3 17h4l3-3M14 10l3-3h4M18 4l3 3-3 3M18 14l3 3-3 3',
  outline: 'M4 6h16M8 12h12M12 18h8',
  chevron: 'M9 6l6 6-6 6',
  command: 'M9 6a3 3 0 10-3 3h12a3 3 0 10-3-3v12a3 3 0 103-3H6a3 3 0 103 3z',
};
export function Icon({ name, size = 16 }: { name: string; size?: number }) {
  return (
    <svg className="icon" width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={name === 'more' ? 3 : 1.7} strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d={P[name] ?? P.types} />
    </svg>
  );
}
