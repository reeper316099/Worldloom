/**
 * AppFlowy/Notion-style block editor for page bodies. Edits the same Markdown the files hold
 * (see markdown.ts for the lossless conversion): slash menu, [[ autocomplete, drag handles,
 * a block menu on the drag handle, tables, toggles, an outline, and spoiler / continuity / DM / callout blocks.
 */
import { Fragment, useEffect, useMemo, useRef, useState } from 'react';
import { EditorContent, useEditor, BubbleMenu, type Editor } from '@tiptap/react';
import { Extension } from '@tiptap/core';
import { NodeSelection, TextSelection } from '@tiptap/pm/state';
import StarterKit from '@tiptap/starter-kit';
import Placeholder from '@tiptap/extension-placeholder';
import TaskList from '@tiptap/extension-task-list';
import TaskItem from '@tiptap/extension-task-item';
import Table from '@tiptap/extension-table';
import TableRow from '@tiptap/extension-table-row';
import TableCell from '@tiptap/extension-table-cell';
import TableHeader from '@tiptap/extension-table-header';
import { api, q, type Hit, type World } from '../api';
import { scrollBehavior } from '../motion';
import { docToMd, mdToDoc, type PMNode } from './markdown';
import { Directive, FencedCode, LinkMark, Macro, MacroBlock, RawBlock, Spacing, WikiLink, directiveContext } from './nodes';
import { Icon } from '../components/Icon';

interface Cmd { id: string; label: string; hint: string; icon: string; keywords?: string; group?: string; shortcut?: string; run: (e: Editor) => void }

const GROUPS: Record<string, string[]> = {
  Basic: ['p', 'h1', 'h2', 'h3', 'quote', 'hr', 'code'],
  Lists: ['ul', 'ol', 'todo', 'toggle'],
  Insert: ['table', 'callout', 'infobox', 'toc', 'embed', 'raw'],
  Lore: ['spoiler', 'continuity', 'diff', 'dm', 'cite', 'claim'],
};
const SHORTCUTS: Record<string, string> = { h1: '#', h2: '##', h3: '###', ul: '-', ol: '1.', todo: '[ ]', quote: '>', code: '```', hr: '---' };

const cell = (type: 'tableHeader' | 'tableCell'): PMNode => ({ type, content: [{ type: 'paragraph' }] });
const row = (type: 'tableHeader' | 'tableCell', n: number): PMNode => ({ type: 'tableRow', content: Array.from({ length: n }, () => cell(type)) });

/** Position and node of the top-level block at `pos`. */
const blockAt = (e: Editor, pos: number) => ({ pos, node: e.state.doc.nodeAt(pos) });

const TURN_INTO: Array<[string, string]> = [['p', 'Text'], ['h1', 'Heading 1'], ['h2', 'Heading 2'], ['h3', 'Heading 3'], ['ul', 'Bulleted list'], ['ol', 'Numbered list'], ['todo', 'To-do list'], ['quote', 'Quote'], ['toggle', 'Toggle'], ['callout', 'Callout'], ['spoiler', 'Spoiler']];

function turnInto(e: Editor, pos: number, to: string, source: string) {
  const { node } = blockAt(e, pos);
  if (!node) return;
  if (to === 'toggle' || to === 'callout' || to === 'spoiler') { // wrap the whole block
    const params = to === 'toggle' ? '{title="Toggle"}' : to === 'callout' ? '{type="note"}' : `{src="${source}" at=1}`;
    e.chain().focus().insertContentAt({ from: pos, to: pos + node.nodeSize }, { type: 'directive', attrs: { name: to, params, fence: node.type.name === 'directive' ? '::::' : ':::', gap: node.attrs.gap }, content: [node.toJSON()] }).run();
    return;
  }
  const chain = e.chain().focus().setTextSelection({ from: pos + 1, to: pos + node.nodeSize - 1 }).clearNodes();
  if (to === 'p') chain.setParagraph();
  else if (to === 'ul') chain.toggleBulletList();
  else if (to === 'ol') chain.toggleOrderedList();
  else if (to === 'todo') chain.toggleTaskList();
  else if (to === 'quote') chain.toggleBlockquote();
  else chain.setHeading({ level: Number(to[1]) as 1 | 2 | 3 });
  chain.run();
}

function moveBlock(e: Editor, pos: number, dir: -1 | 1) {
  const { doc } = e.state;
  const node = doc.nodeAt(pos);
  if (!node) return;
  const $pos = doc.resolve(pos);
  const index = $pos.index(0);
  if (index + dir < 0 || index + dir >= doc.childCount) return;
  const other = doc.child(index + dir);
  const target = dir < 0 ? pos - other.nodeSize : pos + other.nodeSize;
  const tr = e.state.tr.delete(pos, pos + node.nodeSize).insert(target, node);
  e.view.dispatch(tr.scrollIntoView());
}

const para = (text = ''): PMNode => ({ type: 'paragraph', ...(text ? { content: [{ type: 'text', text }] } : {}) });
const directive = (name: string, params = '', fence = ':::'): PMNode => ({ type: 'directive', attrs: { name, params, fence }, content: [para()] });

/**
 * Insert a block from the slash menu: it replaces the (now empty) line the command was typed on, and the cursor
 * goes into the new block's first text position so you can type straight away.
 */
function insertBlock(e: Editor, node: PMNode | PMNode[]) {
  const { $from } = e.state.selection;
  const emptyLine = $from.parent.type.name === 'paragraph' && $from.parent.content.size === 0 && $from.depth > 0;
  const from = emptyLine ? $from.before() : e.state.selection.from;
  const to = emptyLine ? $from.after() : e.state.selection.to;
  e.chain().focus().insertContentAt({ from, to }, node as never).run();
  // first position inside the inserted block that can hold text
  const doc = e.state.doc;
  let target = -1;
  doc.nodesBetween(from, Math.min(doc.content.size, from + 4 + JSON.stringify(node).length), (n, pos) => {
    if (target >= 0) return false;
    if (n.isTextblock && pos >= from) { target = pos + 1; return false; }
    return true;
  });
  if (target > 0) e.chain().setTextSelection(target).focus().run();
}

function commands(world?: World): Cmd[] {
  const firstSource = world?.sources[0]?.id ?? 'wn';
  const cont = world?.continuities.map((c) => c.id) ?? ['canon'];
  return [
    { id: 'p', label: 'Text', hint: 'Plain paragraph', icon: '¶', run: (e) => e.chain().focus().setParagraph().run() },
    { id: 'h1', label: 'Heading 1', hint: 'Big section title', icon: 'H1', keywords: 'title', run: (e) => e.chain().focus().setHeading({ level: 1 }).run() },
    { id: 'h2', label: 'Heading 2', hint: 'Section', icon: 'H2', run: (e) => e.chain().focus().setHeading({ level: 2 }).run() },
    { id: 'h3', label: 'Heading 3', hint: 'Subsection', icon: 'H3', run: (e) => e.chain().focus().setHeading({ level: 3 }).run() },
    { id: 'ul', label: 'Bulleted list', hint: '- item', icon: '•', keywords: 'bullet', run: (e) => e.chain().focus().toggleBulletList().run() },
    { id: 'ol', label: 'Numbered list', hint: '1. item', icon: '1.', keywords: 'ordered', run: (e) => e.chain().focus().toggleOrderedList().run() },
    { id: 'todo', label: 'To-do list', hint: '- [ ] task', icon: '☐', keywords: 'task check', run: (e) => e.chain().focus().toggleTaskList().run() },
    { id: 'quote', label: 'Quote', hint: '> quote', icon: '❝', run: (e) => e.chain().focus().toggleBlockquote().run() },
    { id: 'code', label: 'Code', hint: 'Code block', icon: '</>', run: (e) => e.chain().focus().toggleCodeBlock().run() },
    { id: 'hr', label: 'Divider', hint: '---', icon: '—', keywords: 'line rule', run: (e) => e.chain().focus().setHorizontalRule().run() },
    { id: 'spoiler', label: 'Spoiler block', hint: 'Hidden until the reader gets there', icon: '▧', keywords: 'gate reveal', run: (e) => insertBlock(e, directive('spoiler', `{src="${firstSource}" at=1}`)) },
    { id: 'continuity', label: 'Continuity block', hint: 'Only in some continuities', icon: '⑂', keywords: 'canon version', run: (e) => insertBlock(e, directive('continuity', `{ids="${cont[0]}"}`)) },
    { id: 'diff', label: 'Continuity diff', hint: 'Side-by-side per continuity', icon: '⇄', keywords: 'compare', run: (e) => insertBlock(e, { type: 'directive', attrs: { name: 'diff', params: '', fence: '::::' }, content: cont.slice(0, 2).map((c) => directive('continuity', `{ids="${c}"}`)) }) },
    { id: 'dm', label: 'DM-only block', hint: 'Hidden in player view', icon: '🎲', keywords: 'gm secret', run: (e) => insertBlock(e, directive('dm')) },
    { id: 'callout', label: 'Callout', hint: 'Highlighted note', icon: '💡', keywords: 'note tip warning', run: (e) => insertBlock(e, directive('callout', '{type="note"}')) },
    { id: 'infobox', label: 'Infobox', hint: 'The page’s field box', icon: '▤', run: (e) => insertBlock(e, [{ type: 'macroBlock', attrs: { raw: '{{infobox}}' } }, para()]) },
    { id: 'toc', label: 'Table of contents', hint: 'Lists the headings', icon: '☰', run: (e) => insertBlock(e, [{ type: 'macroBlock', attrs: { raw: '{{toc}}' } }, para()]) },
    { id: 'embed', label: 'Embed a page', hint: 'Show another page’s section', icon: '⧉', keywords: 'transclude', run: (e) => insertBlock(e, [{ type: 'macroBlock', attrs: { raw: '{{embed: Page#Section}}' } }, para()]) },
    { id: 'cite', label: 'Citation', hint: 'Source chip', icon: '📖', keywords: 'source src', run: (e) => e.chain().focus().insertContent({ type: 'macro', attrs: { raw: `{{src: ${world?.sources[0]?.name ?? 'Source'} 1}}` } }).run() },
    { id: 'claim', label: 'Claim', hint: 'Mark a confirmed / theory claim', icon: '⟨⟩', keywords: 'theory fact', run: (e) => e.chain().focus().insertContent([{ type: 'macro', attrs: { raw: '{{claim: confirmed}}' } }, { type: 'text', text: 'claim' }, { type: 'macro', attrs: { raw: '{{/claim}}' } }]).run() },
    { id: 'toggle', label: 'Toggle section', hint: 'Collapsible block', icon: '▸', keywords: 'collapse details fold', run: (e) => insertBlock(e, directive('toggle', '{title="Details"}')) },
    { id: 'table', label: 'Table', hint: 'Rows and columns', icon: '▦', keywords: 'grid', run: (e) => insertBlock(e, [{ type: 'table', content: [row('tableHeader', 3), row('tableCell', 3), row('tableCell', 3)] }, para()]) },
    { id: 'raw', label: 'Markdown block', hint: 'Write raw Markdown (footnotes…)', icon: 'M↓', keywords: 'table raw source', run: (e) => insertBlock(e, { type: 'rawBlock', content: [{ type: 'text', text: '| a | b |\n| - | - |\n|   |   |' }] }) },
  ];
}

/** Keyboard routing for the floating menus (slash and [[): the active menu gets first look at keys. */
const menuKeys: { handler?: (key: string) => boolean } = {};
const MenuKeys = Extension.create({
  name: 'menuKeys',
  priority: 1000,
  addKeyboardShortcuts() {
    const k = (key: string) => () => menuKeys.handler?.(key) ?? false;
    return { ArrowDown: k('ArrowDown'), ArrowUp: k('ArrowUp'), Enter: k('Enter'), Tab: k('Enter'), Escape: k('Escape') };
  },
});

interface Trigger { up?: boolean; kind: 'slash' | 'link'; query: string; from: number; to: number; x: number; y: number }

function findTrigger(e: Editor): Trigger | undefined {
  const { state, view } = e;
  const sel = state.selection;
  if (!sel.empty || !(sel instanceof TextSelection)) return undefined;
  const $p = sel.$from;
  if ($p.parent.type.spec.code) return undefined;
  const before = $p.parent.textBetween(0, $p.parentOffset, undefined, '￼');
  let m = /\[\[([^[\]\n￼]*)$/.exec(before);
  let kind: Trigger['kind'] = 'link';
  if (!m) { m = /(?:^|\s)\/([\w-]*)$/.exec(before); kind = 'slash'; }
  if (!m) return undefined;
  const len = kind === 'link' ? m[1]!.length + 2 : m[1]!.length + 1;
  const from = sel.from - len;
  const c = view.coordsAtPos(from);
  const box = view.dom.closest('.be-wrap')!.getBoundingClientRect();
  // Open upwards when the menu would not fit below the cursor.
  const pane = view.dom.closest('.pane');
  const floor = Math.min(window.innerHeight, pane?.getBoundingClientRect().bottom ?? window.innerHeight);
  const up = floor - c.bottom < 340 && c.top > floor - c.bottom;
  return { kind, query: m[1]!, from, to: sel.from, x: c.left - box.left, y: up ? c.top - box.top - 4 : c.bottom - box.top + 4, up };
}

/** Where the table toolbar floats: just above the table holding the cursor, so showing it never moves the text. */
function tableTopOf(editor: Editor, wrap: HTMLElement | null) {
  const { $from } = editor.state.selection;
  for (let d = $from.depth; d > 0; d--) {
    if ($from.node(d).type.name !== 'table') continue;
    const el = editor.view.nodeDOM($from.before(d)) as HTMLElement | null;
    return el && wrap ? Math.max(0, el.getBoundingClientRect().top - wrap.getBoundingClientRect().top - 36) : 0;
  }
  return 0;
}

export function BlockEditor({ value, onChange, world, w, spell }: { value: string; onChange: (md: string) => void; world?: World; w: string; spell: boolean }) {
  const cb = useRef(onChange);
  cb.current = onChange;
  directiveContext.world = world;
  const [trigger, setTrigger] = useState<Trigger>();
  const [active, setActive] = useState(0);
  const [hits, setHits] = useState<Hit[]>([]);
  const [handle, setHandle] = useState<{ top: number; pos: number }>();
  const wrap = useRef<HTMLDivElement>(null);
  const tableTop = () => (editor ? tableTopOf(editor, wrap.current) : 0);
  const [blockMenu, setBlockMenu] = useState<{ pos: number; top: number; turn: boolean }>();
  const [linking, setLinking] = useState<string>();
  const [, setTick] = useState(0); // re-render for the outline, word count and table toolbar
  const cmds = useMemo(() => {
    const all = commands(world);
    // grouped order, which is also the keyboard order
    return Object.entries(GROUPS).flatMap(([group, ids]) => ids.map((id) => ({ ...all.find((c) => c.id === id)!, group, shortcut: SHORTCUTS[id] })));
  }, [world]);

  const editor = useEditor({
    extensions: [
      StarterKit.configure({ codeBlock: false, dropcursor: { color: 'var(--primary)', width: 2 } }),
      FencedCode, TaskList, TaskItem.configure({ nested: true }), Table.configure({ resizable: false }), TableRow, TableHeader, TableCell, LinkMark, Spacing, RawBlock, Directive, MacroBlock, WikiLink, Macro, MenuKeys,
      Placeholder.configure({ placeholder: ({ node }) => (node.type.name === 'heading' ? 'Heading' : "Type '/' for blocks, '[[' to link a page"), includeChildren: true }),
    ],
    content: mdToDoc(value) as never,
    editorProps: { attributes: { class: 'be-doc prose', spellcheck: String(spell), 'aria-label': 'Page body' } },
    onUpdate: ({ editor: e }) => {
      cb.current(docToMd(e.getJSON() as PMNode));
      setTrigger(findTrigger(e));
      setTick((n) => n + 1);
    },
    onSelectionUpdate: ({ editor: e }) => { setTrigger(findTrigger(e)); setTick((n) => n + 1); },
  }, [w]);

  useEffect(() => { editor?.setOptions({ editorProps: { attributes: { class: 'be-doc prose', spellcheck: String(spell), 'aria-label': 'Page body' } } }); }, [editor, spell]);
  useEffect(() => setActive(0), [trigger?.kind, trigger?.query]);

  // [[ autocomplete
  useEffect(() => {
    if (trigger?.kind !== 'link') return;
    let live = true;
    const t = setTimeout(() => {
      api.get<Hit[]>(`/worlds/${w}/suggest${q({ mode: 'author', q: trigger.query })}`).then((h) => live && setHits(h)).catch(() => undefined);
    }, 80);
    return () => { live = false; clearTimeout(t); };
  }, [trigger?.kind, trigger?.query, w]);

  const filtered = trigger?.kind === 'slash'
    ? cmds.filter((c) => !trigger.query || `${c.label} ${c.keywords ?? ''} ${c.id}`.toLowerCase().includes(trigger.query.toLowerCase()))
    : [];
  useEffect(() => {
    if (!blockMenu) return;
    const close = (e: Event) => { if (!(e.target as HTMLElement).closest?.('.be-block-menu')) setBlockMenu(undefined); };
    const esc = (e: KeyboardEvent) => { if (e.key === 'Escape') setBlockMenu(undefined); };
    document.addEventListener('mousedown', close);
    document.addEventListener('keydown', esc);
    return () => { document.removeEventListener('mousedown', close); document.removeEventListener('keydown', esc); };
  }, [blockMenu]);

  const headings: Array<{ level: number; text: string; pos: number }> = [];
  let words = 0;
  editor?.state.doc.descendants((n, pos) => {
    if (n.type.name === 'heading') headings.push({ level: n.attrs.level as number, text: n.textContent, pos });
    if (n.isText) words += (n.text!.match(/[\p{L}\p{N}'’-]+/gu) ?? []).length;
    return true;
  });
  const blockAction = (run: (e: Editor, pos: number) => void) => () => { if (editor && blockMenu) run(editor, blockMenu.pos); setBlockMenu(undefined); };
  const applyLink = () => {
    const href = (linking ?? '').trim();
    if (editor && /^(https?:\/\/|mailto:)\S+$/.test(href)) editor.chain().focus().extendMarkRange('link').setMark('link', { href }).run();
    else if (editor && !href) editor.chain().focus().extendMarkRange('link').unsetMark('link').run();
    setLinking(undefined);
  };

  const items = trigger?.kind === 'link' ? [...hits.map((h) => ({ key: h.id, label: h.title, hint: h.alias ? `alias “${h.alias}”` : h.type })), ...(trigger.query.trim() ? [{ key: '__new', label: trigger.query.trim(), hint: 'link to a new page' }] : [])] : filtered.map((c) => ({ key: c.id, label: c.label, hint: c.hint, icon: c.icon, group: c.group, shortcut: c.shortcut }));

  const choose = (i: number) => {
    if (!editor || !trigger) return;
    const range = { from: trigger.from, to: trigger.to };
    if (trigger.kind === 'slash') {
      const c = filtered[i];
      if (!c) return;
      editor.chain().focus().deleteRange(range).run();
      c.run(editor);
    } else {
      const it = items[i];
      if (!it) return;
      const after = editor.state.doc.textBetween(range.to, Math.min(range.to + 2, editor.state.doc.content.size), undefined, '￼') === ']]' ? 2 : 0;
      editor.chain().focus().insertContentAt({ from: range.from, to: range.to + after }, [{ type: 'wikiLink', attrs: { raw: `[[${it.label}]]` } }, { type: 'text', text: ' ' }]).run();
    }
    setTrigger(undefined);
  };
  menuKeys.handler = (key) => {
    if (!trigger || !items.length) return false;
    if (key === 'ArrowDown') setActive((a) => (a + 1) % items.length);
    else if (key === 'ArrowUp') setActive((a) => (a - 1 + items.length) % items.length);
    else if (key === 'Enter') choose(active);
    else if (key === 'Escape') setTrigger(undefined);
    return true;
  };

  // block handle: follows the hovered top-level block; drag to move, + to insert below
  const onMove = (ev: React.MouseEvent) => {
    if (!editor || !wrap.current) return;
    const dom = editor.view.dom;
    let el = ev.target as HTMLElement | null;
    while (el && el.parentElement !== dom) el = el.parentElement;
    if (!el || el.parentElement !== dom) return;
    const pos = editor.view.posAtDOM(el, 0);
    const $pos = editor.state.doc.resolve(Math.min(pos, editor.state.doc.content.size));
    const top = $pos.depth > 0 ? $pos.before(1) : pos;
    const box = wrap.current.getBoundingClientRect();
    setHandle({ top: el.getBoundingClientRect().top - box.top, pos: top });
  };
  const dragStart = (ev: React.DragEvent) => {
    if (!editor || !handle) return;
    const view = editor.view;
    const sel = NodeSelection.create(view.state.doc, handle.pos);
    view.dispatch(view.state.tr.setSelection(sel));
    const slice = sel.content();
    ev.dataTransfer.effectAllowed = 'move';
    ev.dataTransfer.setData('text/plain', '');
    const dom = view.nodeDOM(handle.pos) as HTMLElement | null;
    if (dom) ev.dataTransfer.setDragImage(dom, 0, 0);
    view.dragging = { slice, move: true };
  };
  const openBlockMenu = () => { if (handle) setBlockMenu({ pos: handle.pos, top: handle.top + 26, turn: false }); };
  const insertBelow = () => {
    if (!editor || !handle) return;
    const node = editor.state.doc.nodeAt(handle.pos);
    const at = handle.pos + (node?.nodeSize ?? 0);
    editor.chain().insertContentAt(at, { type: 'paragraph', content: [{ type: 'text', text: '/' }] }).setTextSelection(at + 2).focus().run();
  };

  return (
    <div className="be-wrap" ref={wrap} onMouseMove={onMove}>
      {/* always mounted (only hidden): conditional siblings next to the bubble menu break React's DOM bookkeeping */}
      <div className="be-handle" style={{ top: handle?.top ?? 0, visibility: handle ? 'visible' : 'hidden' }} contentEditable={false}>
        <button type="button" className="be-handle-btn" title="Add a block below" onClick={insertBelow}>+</button>
        {/* not a <button>: dragging one never starts in some engines */}
        <span role="button" tabIndex={0} className="be-handle-btn grip" draggable onDragStart={dragStart} title="Drag to move, click for options" aria-label="Block options"
          onClick={openBlockMenu} onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); openBlockMenu(); } }}>⋮⋮</span>
      </div>
      {blockMenu && (
        <div className="be-block-menu" role="menu" aria-label="Block options" style={{ top: blockMenu.top }}>
          {!blockMenu.turn ? (
            <>
              <button type="button" role="menuitem" onClick={() => setBlockMenu({ ...blockMenu, turn: true })}>⟳ Turn into <span className="be-menu-hint">›</span></button>
              <button type="button" role="menuitem" onClick={blockAction((e, pos) => { const n = e.state.doc.nodeAt(pos); if (n) e.chain().focus().insertContentAt(pos + n.nodeSize, { ...n.toJSON(), attrs: { ...n.attrs, gap: null } }).run(); })}>⧉ Duplicate</button>
              <button type="button" role="menuitem" onClick={blockAction((e, pos) => moveBlock(e, pos, -1))}>↑ Move up</button>
              <button type="button" role="menuitem" onClick={blockAction((e, pos) => moveBlock(e, pos, 1))}>↓ Move down</button>
              <button type="button" role="menuitem" className="danger" onClick={blockAction((e, pos) => { const n = e.state.doc.nodeAt(pos); if (n) e.chain().focus().deleteRange({ from: pos, to: pos + n.nodeSize }).run(); })}><Icon name="trash" size={13} /> Delete</button>
            </>
          ) : TURN_INTO.map(([id, label]) => (
            <button type="button" role="menuitem" key={id} onClick={blockAction((e, pos) => turnInto(e, pos, id, world?.sources[0]?.id ?? 'wn'))}>{label}</button>
          ))}
        </div>
      )}
      {/* tippy moves the bubble element out of the tree, so it gets a wrapper of its own */}
      <div>{editor && (
        <BubbleMenu editor={editor} tippyOptions={{ duration: 120, aria: { content: null, expanded: false }, maxWidth: 'none', onHidden: () => setLinking(undefined) }} shouldShow={({ editor: e, state }) => !state.selection.empty && !e.isActive('codeBlock') && !e.isActive('rawBlock') && !(state.selection instanceof NodeSelection)}>
          <div className="be-bubble">
            {linking !== undefined ? (
              <form onSubmit={(e) => { e.preventDefault(); applyLink(); }}>
                <input autoFocus aria-label="Link address" placeholder="https://…  (empty removes)" value={linking} onChange={(e) => setLinking(e.target.value)} onKeyDown={(e) => { if (e.key === 'Escape') setLinking(undefined); }} />
                <button type="submit">Apply</button>
              </form>
            ) : (
              <>
                <select aria-label="Text style" value={editor.isActive('heading') ? `h${editor.getAttributes('heading').level as number}` : 'p'} onChange={(e) => {
                  const v = e.target.value;
                  if (v === 'p') editor.chain().focus().setParagraph().run(); else editor.chain().focus().setHeading({ level: Number(v[1]) as 1 | 2 | 3 }).run();
                }}>
                  <option value="p">Text</option><option value="h1">Heading 1</option><option value="h2">Heading 2</option><option value="h3">Heading 3</option>
                </select>
                <button type="button" aria-label="Bold" className={editor.isActive('bold') ? 'on' : ''} onClick={() => editor.chain().focus().toggleBold().run()}><b>B</b></button>
                <button type="button" aria-label="Italic" className={editor.isActive('italic') ? 'on' : ''} onClick={() => editor.chain().focus().toggleItalic().run()}><i>I</i></button>
                <button type="button" aria-label="Strikethrough" className={editor.isActive('strike') ? 'on' : ''} onClick={() => editor.chain().focus().toggleStrike().run()}><s>S</s></button>
                <button type="button" aria-label="Code" className={editor.isActive('code') ? 'on' : ''} onClick={() => editor.chain().focus().toggleCode().run()}>{'</>'}</button>
                <button type="button" title="Link to a wiki page" onClick={() => {
                  const { from, to } = editor.state.selection;
                  const text = editor.state.doc.textBetween(from, to, ' ');
                  editor.chain().focus().insertContentAt({ from, to }, { type: 'wikiLink', attrs: { raw: `[[${text}]]` } }).run();
                }}>[[ ]]</button>
                <button type="button" aria-label="Web link" title="Web link" className={editor.isActive('link') ? 'on' : ''} onClick={() => setLinking((editor.getAttributes('link').href as string | undefined) ?? '')}><Icon name="link" size={14} /></button>
              </>
            )}
          </div>
        </BubbleMenu>
      )}</div>
      {editor?.isActive('table') && (
        <div className="be-table-bar" role="toolbar" aria-label="Table" style={{ top: tableTop() }}>
          <button type="button" onClick={() => editor.chain().focus().addRowAfter().run()}>＋ Row</button>
          <button type="button" onClick={() => editor.chain().focus().addColumnAfter().run()}>＋ Column</button>
          <button type="button" onClick={() => editor.chain().focus().deleteRow().run()}>− Row</button>
          <button type="button" onClick={() => editor.chain().focus().deleteColumn().run()}>− Column</button>
          <button type="button" className="danger" onClick={() => editor.chain().focus().deleteTable().run()}>Delete table</button>
        </div>
      )}
      <EditorContent editor={editor} />
      <div className="be-count">{words} {words === 1 ? 'word' : 'words'}</div>
      {headings.length > 1 && (
        <nav className="be-outline" aria-label="Outline">
          {headings.map((h) => (
            <button type="button" key={h.pos} className={`d${h.level}`} onClick={() => {
              (editor!.view.nodeDOM(h.pos) as HTMLElement | null)?.scrollIntoView({ behavior: scrollBehavior(), block: 'start' });
              editor!.chain().setTextSelection(h.pos + 1).focus(undefined, { scrollIntoView: false }).run();
            }}>{h.text || 'Untitled'}</button>
          ))}
        </nav>
      )}
      {trigger && items.length > 0 && (
        <div className="be-menu" style={{ left: trigger.x, top: trigger.y, transform: trigger.up ? 'translateY(-100%)' : undefined }} role="listbox" aria-label={trigger.kind === 'slash' ? 'Insert block' : 'Link to page'}>
          {items.map((it, i) => {
            const group = (it as { group?: string }).group;
            const prev = i > 0 ? (items[i - 1] as { group?: string }).group : undefined;
            const shortcut = (it as { shortcut?: string }).shortcut;
            return (
              <Fragment key={it.key}>
                {group && group !== prev && <div className="be-menu-group" role="presentation">{group}</div>}
                <button type="button" role="option" aria-selected={i === active} ref={i === active ? (el) => el?.scrollIntoView({ block: 'nearest' }) : undefined} className={`${i === active ? 'on' : ''} ${'icon' in it ? '' : 'no-icon'}`} onMouseMove={() => setActive(i)} onMouseDown={(e) => { e.preventDefault(); choose(i); }}>
                  {'icon' in it && <span className="be-menu-icon">{(it as { icon?: string }).icon}</span>}
                  <span className="be-menu-label">{it.label}</span>
                  {shortcut && <kbd>{shortcut}</kbd>}
                  <span className="be-menu-hint">{it.hint}</span>
                </button>
              </Fragment>
            );
          })}
        </div>
      )}
    </div>
  );
}
