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
