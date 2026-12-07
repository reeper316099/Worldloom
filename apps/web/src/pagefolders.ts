/** Page folders are a "Outer/Inner" path on each page; these helpers turn those paths into a tree. */
export const MAX_DEPTH = 8;

export const parentOf = (path: string) => path.split('/').slice(0, -1).join('/');
export const nameOf = (path: string) => path.split('/').pop() ?? '';
export const joinPath = (parent: string, name: string) => (parent ? `${parent}/${name}` : name);
export const isWithin = (path: string, folder: string) => path === folder || path.startsWith(folder + '/');
/** `path` after the folder `from` has become `to` (`to` may be '' for the top level). */
export const repath = (path: string, from: string, to: string) =>
  !isWithin(path, from) ? path : [to, path.slice(from.length + 1)].filter(Boolean).join('/');

/** Every folder implied by the paths, including the ancestors, sorted by name within each parent. */
export function allFolders(paths: Iterable<string>): string[] {
  const out = new Set<string>();
  for (const p of paths) for (let cur = p; cur; cur = parentOf(cur)) out.add(cur);
  return [...out].sort((a, b) => a.localeCompare(b));
}

/** The deepest level reached by `folder` and everything under it, counting `folder` itself as 1. */
export const height = (folder: string, folders: string[]) =>
  Math.max(1, ...folders.filter((f) => isWithin(f, folder)).map((f) => f.split('/').length - folder.split('/').length + 1));
