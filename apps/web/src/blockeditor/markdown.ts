/**
 * Markdown <-> block document for the block editor.
 *
 * Pages stay Markdown files. Every block the editor understands is converted to a rich node only if
 * serializing that node gives back exactly the same text ("round-trip guard"); anything else becomes a
 * raw Markdown block that is edited as text. So opening and saving a page never changes it unless the
 * user edits it.
 */

export interface Mark { type: string; attrs?: Record<string, unknown> }
export interface PMNode { type: string; attrs?: Record<string, unknown>; content?: PMNode[]; text?: string; marks?: Mark[] }

// ------------------------------------------------------------------ inline

const DELIMS: Array<[string, string]> = [['bold', '**'], ['strike', '~~'], ['italic', '*']];

/** Parse inline Markdown (emphasis, code, links, [[wiki links]], {{macros}}) into text nodes and atoms. */
export function parseInline(src: string, marks: Mark[] = []): PMNode[] {
  const out: PMNode[] = [];
  let buf = '';
  const flush = () => {
    if (buf) out.push(marks.length ? { type: 'text', text: buf, marks: [...marks] } : { type: 'text', text: buf });
    buf = '';
  };
  let i = 0;
  while (i < src.length) {
    const rest = src.slice(i);
    if (rest[0] === '\n') {
      flush();
      out.push({ type: 'hardBreak' });
      i++;
      continue;
    }
    if (rest[0] === '`') {
      const m = /^(`+)([^`]|[^`][\s\S]*?[^`])\1(?!`)/.exec(rest);
      if (m && !m[2]!.includes('\n')) {
        flush();
        out.push({ type: 'text', text: m[2]!, marks: [...marks, { type: 'code' }] });
        i += m[0].length;
        continue;
      }
    }
    if (rest.startsWith('[[')) {
      const end = rest.indexOf(']]');
      if (end > 2 && !rest.slice(2, end).includes('\n') && !rest.slice(2, end).includes('[')) {
        flush();
        out.push({ type: 'wikiLink', attrs: { raw: rest.slice(0, end + 2) }, ...(marks.length ? { marks: [...marks] } : {}) });
        i += end + 2;
        continue;
      }
    }
    if (rest.startsWith('{{')) {
      const end = rest.indexOf('}}');
      if (end > 2 && !/[{}\n]/.test(rest.slice(2, end))) {
        flush();
        out.push({ type: 'macro', attrs: { raw: rest.slice(0, end + 2) }, ...(marks.length ? { marks: [...marks] } : {}) });
        i += end + 2;
        continue;
      }
    }
    if (rest[0] === '[' && !rest.startsWith('[[')) {
      const m = /^\[([^\][\n]+)\]\(([^()\s]+)\)/.exec(rest);
      if (m) {
        flush();
        out.push(...parseInline(m[1]!, [...marks, { type: 'link', attrs: { href: m[2] } }]));
        i += m[0].length;
        continue;
      }
    }
    let matched = false;
    for (const [type, d] of DELIMS) {
      if (!rest.startsWith(d) || marks.some((m) => m.type === type)) continue;
      // a closing delimiter that is not part of a longer run of the same character
      const body = rest.slice(d.length);
      if (!body || /^\s/.test(body)) break;
      let j = -1;
      for (let k = 0; k < body.length; k++) {
        if (body.startsWith('`', k)) { const close = body.indexOf('`', k + 1); if (close > 0) { k = close; continue; } }
        if (body.startsWith('[[', k)) { const close = body.indexOf(']]', k); if (close > 0) { k = close + 1; continue; } }
        if (body.startsWith(d, k) && !/\s/.test(body[k - 1] ?? ' ') && (d !== '*' || (body[k + 1] !== '*' && body[k - 1] !== '*'))) { j = k; break; }
      }
      if (j > 0) {
        flush();
        out.push(...parseInline(body.slice(0, j), [...marks, { type }]));
        i += d.length + j + d.length;
        matched = true;
      }
      break;
    }
    if (matched) continue;
    buf += rest[0];
    i++;
  }
  flush();
  return out;
}

const markOrder = ['link', 'bold', 'italic', 'strike', 'code'];
const open = (m: Mark) => (m.type === 'bold' ? '**' : m.type === 'italic' ? '*' : m.type === 'strike' ? '~~' : m.type === 'code' ? '`' : m.type === 'link' ? '[' : '');
const close = (m: Mark) => (m.type === 'link' ? `](${String(m.attrs?.href ?? '')})` : open(m));
const sameMark = (a: Mark, b: Mark) => a.type === b.type && JSON.stringify(a.attrs ?? {}) === JSON.stringify(b.attrs ?? {});

export function serializeInline(nodes: PMNode[] = []): string {
  let out = '';
  let active: Mark[] = [];
  const sorted = (ms: Mark[] = []) => [...ms].sort((a, b) => markOrder.indexOf(a.type) - markOrder.indexOf(b.type));
  for (const n of nodes) {
    const want = n.type === 'hardBreak' ? [] : sorted(n.marks);
    // keep the longest common prefix of active marks, close the rest (innermost first)
    let keep = 0;
    while (keep < active.length && keep < want.length && sameMark(active[keep]!, want[keep]!)) keep++;
    for (let k = active.length - 1; k >= keep; k--) out += close(active[k]!);
    active = active.slice(0, keep);
    for (const m of want.slice(keep)) { out += open(m); active.push(m); }
    if (n.type === 'text') out += n.text ?? '';
    else if (n.type === 'hardBreak') out += '\n';
    else if (n.type === 'wikiLink' || n.type === 'macro') out += String(n.attrs?.raw ?? '');
  }
  for (let k = active.length - 1; k >= 0; k--) out += close(active[k]!);
  return out;
}

// ------------------------------------------------------------------ blocks

const raw = (text: string): PMNode => ({ type: 'rawBlock', attrs: { lang: 'markdown' }, ...(text ? { content: [{ type: 'text', text }] } : {}) });
const inline = (src: string) => parseInline(src);
const withGap = (n: PMNode, gap: number): PMNode => ({ ...n, attrs: { ...(n.attrs ?? {}), gap } });

const directiveOpen = /^(:{3,})([A-Za-z][\w-]*)(\{[^\n]*\})?[ \t]*$/;
const directiveClose = /^(:{3,})[ \t]*$/;
const fenceOpen = /^(`{3,}|~{3,})([^`\n]*)$/;

/** Split a Markdown source into top-level block sources, each with the number of newlines before it. */
function splitBlocks(md: string): Array<{ src: string; gap: number }> {
  const lines = md.split('\n');
  const out: Array<{ src: string; gap: number }> = [];
  let i = 0;
  let gap = 0;
  const isBlankish = (l: string) => l.trim() === '';
  while (i < lines.length) {
    const line = lines[i]!;
    if (isBlankish(line)) { gap++; i++; continue; }
    const start = i;
    const f = fenceOpen.exec(line);
    const d = directiveOpen.exec(line);
    if (f) {
      i++;
      while (i < lines.length && !(lines[i]!.startsWith(f[1]![0]!.repeat(f[1]!.length)) && lines[i]!.trim().replace(new RegExp(`^\\${f[1]![0]}+`), '') === '')) i++;
      i = Math.min(i + 1, lines.length);
    } else if (d) {
      // a container closes on a bare fence of the same length, counting nested containers of that length
      let depth = 0;
      i++;
      while (i < lines.length) {
        const o = directiveOpen.exec(lines[i]!);
        const c = directiveClose.exec(lines[i]!);
        if (o && o[1]!.length === d[1]!.length) depth++;
        else if (c && c[1]!.length === d[1]!.length) { if (depth === 0) break; depth--; }
        i++;
      }
      i = Math.min(i + 1, lines.length);
    } else if (/^#{1,6}\s/.test(line) || /^(\*\*\*|---|___)\s*$/.test(line) || /^\{\{[^{}]*\}\}\s*$/.test(line)) {
      i++;
    } else {
      // paragraph-like run: until a blank line or the start of a different block kind
      i++;
      while (i < lines.length && !isBlankish(lines[i]!) && !fenceOpen.test(lines[i]!) && !directiveOpen.test(lines[i]!) && !directiveClose.test(lines[i]!) && !/^#{1,6}\s/.test(lines[i]!)) i++;
    }
    out.push({ src: lines.slice(start, i).join('\n'), gap: out.length === 0 ? gap : gap + 1 });
    gap = 0;
  }
  return out;
}

/** Cells of one table line: split on unescaped pipes, but not inside [[wiki|links]]. */
function cells(line: string): string[] {
  const out: string[] = [];
  let cur = '';
  let depth = 0;
  const inner = line.slice(1, -1);
  for (let i = 0; i < inner.length; i++) {
    if (inner.startsWith('[[', i)) { depth++; cur += '[['; i++; continue; }
    if (inner.startsWith(']]', i) && depth) { depth--; cur += ']]'; i++; continue; }
    if (inner[i] === '\\' && inner[i + 1] === '|') { cur += '\\|'; i++; continue; }
    if (inner[i] === '|' && !depth) { out.push(cur); cur = ''; continue; }
    cur += inner[i];
  }
  out.push(cur);
  return out.map((c) => c.trim());
}

function tableNode(lines: string[]): PMNode | undefined {
  if (lines.length < 2 || !lines.every((l) => l.startsWith('|') && l.endsWith('|') && l.length > 1)) return undefined;
  const head = cells(lines[0]!);
  const delim = cells(lines[1]!);
  if (delim.length !== head.length || !delim.every((d) => /^:?-+:?$/.test(d))) return undefined;
  const rows = [head, ...lines.slice(2).map(cells)];
  if (!rows.every((r) => r.length === head.length)) return undefined;
  return {
    type: 'table',
    attrs: { delim },
    content: rows.map((r, i) => ({
      type: 'tableRow',
      content: r.map((c) => ({ type: i === 0 ? 'tableHeader' : 'tableCell', content: [{ type: 'paragraph', ...(c ? { content: inline(c) } : {}) }] })),
    })),
  };
}

function serializeTable(n: PMNode): string {
  const rows = (n.content ?? []).map((row) => (row.content ?? []).map((cell) =>
    (cell.content ?? []).map((p) => serializeInline(p.content)).join(' ').replace(/\n/g, ' ')));
  const width = Math.max(1, ...rows.map((r) => r.length));
  const delim = Array.isArray(n.attrs?.delim) ? (n.attrs.delim as string[]) : [];
  // a pipe typed into a cell must be escaped (pipes inside [[links]] are kept as they are)
  const esc = (c: string) => c.replace(/(\[\[[^\]]*\]\])|(?<!\\)\|/g, (_m, link: string | undefined) => link ?? '\\|');
  const line = (r: string[]) => `| ${Array.from({ length: width }, (_, k) => esc(r[k] ?? '')).join(' | ')} |`;
  const sep = `| ${Array.from({ length: width }, (_, k) => delim[k] ?? '---').join(' | ')} |`;
  return [line(rows[0] ?? []), sep, ...rows.slice(1).map(line)].join('\n');
}

/** One block source -> node (before the round-trip guard). */
function blockNode(src: string): PMNode {
  const first = src.split('\n')[0]!;
  let m: RegExpExecArray | null;
  if ((m = fenceOpen.exec(first))) {
    const lines = src.split('\n');
    const closeLine = lines.at(-1)!;
    if (lines.length < 2 || !closeLine.startsWith(m[1]!)) return raw(src);
    const text = lines.slice(1, -1).join('\n');
    return { type: 'codeBlock', attrs: { language: m[2]!.trim() || null, fence: m[1], info: m[2] }, ...(text ? { content: [{ type: 'text', text }] } : {}) };
  }
  if ((m = directiveOpen.exec(first))) {
    const lines = src.split('\n');
    if (lines.length < 2 || !directiveClose.test(lines.at(-1)!) || directiveClose.exec(lines.at(-1)!)![1] !== m[1]) return raw(src);
    const inner = lines.slice(1, -1).join('\n');
    const content = parseBlocks(inner);
    return { type: 'directive', attrs: { name: m[2], params: m[3] ?? '', fence: m[1] }, content: content.length ? content : [{ type: 'paragraph' }] };
  }
  if ((m = /^(#{1,6})\s+(.*)$/.exec(src)) && !src.includes('\n')) {
    return { type: 'heading', attrs: { level: m[1]!.length }, content: inline(m[2]!) };
  }
  if (/^(\*\*\*|---|___)\s*$/.test(src)) return { type: 'horizontalRule', attrs: { raw: src } };
  if (/^\{\{[^{}]*\}\}\s*$/.test(src) && !/^\{\{\s*\/?claim/.test(src)) return { type: 'macroBlock', attrs: { raw: src } };
  const lines = src.split('\n');
  const table = tableNode(lines);
  if (table) return table;
  if (lines.every((l) => /^- \[[ xX]\] /.test(l))) {
    return { type: 'taskList', content: lines.map((l) => ({ type: 'taskItem', attrs: { checked: l[3] !== ' ', mark: l[3] }, content: [{ type: 'paragraph', content: inline(l.slice(6)) }] })) };
  }
  if (lines.every((l) => /^[-*+] /.test(l)) && lines.every((l) => l[0] === first[0])) {
    return { type: 'bulletList', attrs: { bullet: first[0] }, content: lines.map((l) => ({ type: 'listItem', content: [{ type: 'paragraph', content: inline(l.slice(2)) }] })) };
  }
  if ((m = /^(\d+)([.)]) /.exec(first)) && lines.every((l, k) => new RegExp(`^${Number(m![1]) + k}\\${m![2]} `).test(l))) {
    return { type: 'orderedList', attrs: { start: Number(m[1]), delim: m[2] }, content: lines.map((l) => ({ type: 'listItem', content: [{ type: 'paragraph', content: inline(l.replace(/^\d+[.)] /, '')) }] })) };
  }
  if (lines.every((l) => /^> /.test(l))) {
    return { type: 'blockquote', content: [{ type: 'paragraph', content: inline(lines.map((l) => l.slice(2)).join('\n')) }] };
  }
  if (lines.some((l) => /^\s*([-*+]|\d+[.)])\s/.test(l) || /^\s*\|/.test(l) || /^ {4}|\t/.test(l) || /^\[\^/.test(l) || /^>/.test(l) || /^<\w/.test(l))) return raw(src);
  return { type: 'paragraph', content: inline(src) };
}

/** Parse blocks with the round-trip guard (anything that would not survive becomes a raw block). */
export function parseBlocks(md: string): PMNode[] {
  return splitBlocks(md).map(({ src, gap }) => {
    let node = blockNode(src);
    if (node.type !== 'rawBlock' && serializeBlock(node) !== src) node = raw(src);
    return withGap(node, gap);
  });
}

function serializeBlock(n: PMNode): string {
  const text = (n.content ?? []).map((c) => c.text ?? '').join('');
  switch (n.type) {
    case 'paragraph': return serializeInline(n.content);
    case 'heading': return `${'#'.repeat(Number(n.attrs?.level ?? 1))} ${serializeInline(n.content)}`;
    case 'codeBlock': {
      const fence = String(n.attrs?.fence ?? '```');
      const info = n.attrs?.info !== undefined && n.attrs?.info !== null ? String(n.attrs.info) : String(n.attrs?.language ?? '');
      return `${fence}${info}\n${text ? text + '\n' : ''}${fence}`;
    }
    case 'rawBlock': return text;
    case 'table': return serializeTable(n);
    case 'horizontalRule': return String(n.attrs?.raw ?? '---');
    case 'macroBlock': return String(n.attrs?.raw ?? '');
    case 'directive': {
      const fence = String(n.attrs?.fence ?? ':::');
      const inner = serializeBlocks(n.content ?? []);
      return `${fence}${String(n.attrs?.name ?? 'callout')}${String(n.attrs?.params ?? '')}\n${inner}${inner ? '\n' : ''}${fence}`;
    }
    case 'bulletList': {
      const b = String(n.attrs?.bullet ?? '-');
      return (n.content ?? []).map((li) => listItem(`${b} `, li)).join('\n');
    }
    case 'orderedList': {
      const start = Number(n.attrs?.start ?? 1), delim = String(n.attrs?.delim ?? '.');
      return (n.content ?? []).map((li, k) => listItem(`${start + k}${delim} `, li)).join('\n');
    }
    case 'taskList':
      return (n.content ?? []).map((li) => listItem(`- [${li.attrs?.checked ? (li.attrs?.mark && li.attrs.mark !== ' ' ? String(li.attrs.mark) : 'x') : ' '}] `, li)).join('\n');
    case 'blockquote':
      return serializeBlocks(n.content ?? []).split('\n').map((l) => (l ? `> ${l}` : '>')).join('\n');
    default:
      return serializeInline(n.content);
  }
}

/** A list item: its first paragraph after the marker, anything else (nested lists, more paragraphs) indented below. */
function listItem(marker: string, li: PMNode): string {
  const [first, ...rest] = li.content ?? [];
  let out = marker + (first?.type === 'paragraph' ? serializeInline(first.content) : first ? serializeBlock(first) : '');
  const pad = ' '.repeat(marker.startsWith('- [') ? 2 : marker.length);
  for (const c of rest) {
    const tight = c.type === 'bulletList' || c.type === 'orderedList' || c.type === 'taskList';
    out += (tight ? '\n' : '\n\n') + serializeBlock(c).split('\n').map((l) => (l ? pad + l : l)).join('\n');
  }
  return out;
}

/** Blocks -> Markdown, restoring the recorded spacing (new blocks get one blank line before them). */
export function serializeBlocks(nodes: PMNode[]): string {
  let out = '';
  nodes.forEach((n, k) => {
    const gap = typeof n.attrs?.gap === 'number' ? n.attrs.gap : k === 0 ? 0 : 2;
    out += (k === 0 ? '\n'.repeat(gap) : '\n'.repeat(Math.max(gap, 1))) + serializeBlock(n);
  });
  return out;
}

/** A whole page body. Trailing newlines are kept as a document attribute. */
export function mdToDoc(md: string): PMNode {
  const trailing = /\n*$/.exec(md)![0].length;
  const body = md.slice(0, md.length - trailing);
  const content = parseBlocks(body);
  return { type: 'doc', attrs: { trailing }, content: content.length ? content : [{ type: 'paragraph' }] };
}

export function docToMd(doc: PMNode): string {
  const blocks = (doc.content ?? []).filter((n, k, all) => !(all.length === 1 && n.type === 'paragraph' && !n.content?.length));
  const trailing = typeof doc.attrs?.trailing === 'number' ? doc.attrs.trailing : 1;
  const md = serializeBlocks(blocks);
  return md ? md + '\n'.repeat(trailing) : '';
}
