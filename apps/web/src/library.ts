/** World categories (what kind of thing a world is about). Any other text is a custom category. */
export const CATEGORIES: Array<{ name: string; icon: string }> = [
  { name: 'TV show', icon: '📺' },
  { name: 'Anime', icon: '🌸' },
  { name: 'Movie', icon: '🎬' },
  { name: 'Game', icon: '🎮' },
  { name: 'Book', icon: '📚' },
  { name: 'Web novel', icon: '📖' },
  { name: 'Manga / Manhwa', icon: '🗯️' },
  { name: 'Comic', icon: '💥' },
  { name: 'Tabletop', icon: '🎲' },
  { name: 'Original', icon: '✨' },
];
export const UNCATEGORIZED = 'Uncategorized';
export const categoryIcon = (name?: string) => CATEGORIES.find((c) => c.name === name)?.icon ?? (name ? '🏷️' : '🌐');

export const parseTags = (s: string) => s.split(',').map((t) => t.trim().replace(/^#/, '')).filter(Boolean);

/** A steady colour per page type for dots and tile edges. Decoration only: the type's name is always shown too. */
const TYPE_COLORS = ['#d9657a', '#5fa87a', '#4f9fd6', '#9a7be0', '#c29a3c', '#d9834a', '#35a79c', '#c46bb0'];
export const typeColor = (types: Array<{ slug: string; color?: string }> | undefined, slug: string | undefined) => {
  const i = types?.findIndex((t) => t.slug === slug) ?? -1;
  return types?.[i]?.color ?? (i < 0 ? 'var(--primary)' : TYPE_COLORS[i % TYPE_COLORS.length]!);
};
