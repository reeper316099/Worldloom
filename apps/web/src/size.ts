/** Bytes as people read them, in the same decimal units Finder uses: 0 KB, 840 KB, 3.2 MB, 1.4 GB. */
export function formatBytes(bytes: number): string {
  if (bytes < 999_500) return `${bytes > 0 ? Math.max(1, Math.round(bytes / 1000)) : 0} KB`;
  if (bytes < 999_950_000) return `${(bytes / 1_000_000).toFixed(1)} MB`;
  return `${(bytes / 1_000_000_000).toFixed(1)} GB`;
}
