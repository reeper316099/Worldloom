/** Nests a flat list of headings into a numbered contents tree (1, 1.1, 1.1.1 …). */
export interface Head { id: string; text: string; depth: number }
export interface Entry extends Head { number: string; children: Entry[] }

export function contentsTree(heads: Head[]): Entry[] {
  const top: Entry[] = [];
  const open: Entry[] = []; // the chain of ancestors of the previous heading
  for (const h of heads) {
    while (open.length && open[open.length - 1]!.depth >= h.depth) open.pop();
    const parent = open[open.length - 1];
    const list = parent ? parent.children : top;
    const entry: Entry = { ...h, number: `${parent ? parent.number + '.' : ''}${list.length + 1}`, children: [] };
    list.push(entry);
    open.push(entry);
  }
  return top;
}
