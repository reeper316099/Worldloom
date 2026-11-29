/**
 * AppFlowy/Notion-style block editor for page bodies. Edits the same Markdown the files hold
 * (see markdown.ts for the lossless conversion): slash menu, [[ autocomplete, drag handles,
 * a selection toolbar, and spoiler / continuity / DM / callout blocks as real blocks.
 */
import { useEffect, useMemo, useRef, useState } from 'react';
import { EditorContent, useEditor, BubbleMenu, type Editor } from '@tiptap/react';
import { Extension } from '@tiptap/core';
import { NodeSelection, TextSelection } from '@tiptap/pm/state';
import StarterKit from '@tiptap/starter-kit';
import Placeholder from '@tiptap/extension-placeholder';
import TaskList from '@tiptap/extension-task-list';
import TaskItem from '@tiptap/extension-task-item';
import { api, q, type Hit, type World } from '../api';
import { docToMd, mdToDoc, type PMNode } from './markdown';
import { Directive, FencedCode, LinkMark, Macro, MacroBlock, RawBlock, Spacing, WikiLink, directiveContext } from './nodes';

interface Cmd { id: string; label: string; hint: string; icon: string; keywords?: string; run: (e: Editor) => void }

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
    { id: 'raw', label: 'Markdown block', hint: 'Write raw Markdown (tables, footnotes…)', icon: 'M↓', keywords: 'table raw source', run: (e) => insertBlock(e, { type: 'rawBlock', content: [{ type: 'text', text: '| a | b |\n| - | - |\n|   |   |' }] }) },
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

interface Trigger { kind: 'slash' | 'link'; query: string; from: number; to: number; x: number; y: number }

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
  return { kind, query: m[1]!, from, to: sel.from, x: c.left - box.left, y: c.bottom - box.top + 4 };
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
  const cmds = useMemo(() => commands(world), [world]);

  const editor = useEditor({
    extensions: [
      StarterKit.configure({ codeBlock: false, dropcursor: { color: 'var(--primary)', width: 2 } }),
      FencedCode, TaskList, TaskItem.configure({ nested: true }), LinkMark, Spacing, RawBlock, Directive, MacroBlock, WikiLink, Macro, MenuKeys,
      Placeholder.configure({ placeholder: ({ node }) => (node.type.name === 'heading' ? 'Heading' : "Type '/' for blocks, '[[' to link a page"), includeChildren: true }),
    ],
    content: mdToDoc(value) as never,
    editorProps: { attributes: { class: 'be-doc prose', spellcheck: String(spell), 'aria-label': 'Page body' } },
    onUpdate: ({ editor: e }) => {
      cb.current(docToMd(e.getJSON() as PMNode));
      setTrigger(findTrigger(e));
    },
    onSelectionUpdate: ({ editor: e }) => setTrigger(findTrigger(e)),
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
  const items = trigger?.kind === 'link' ? [...hits.map((h) => ({ key: h.id, label: h.title, hint: h.alias ? `alias “${h.alias}”` : h.type })), ...(trigger.query.trim() ? [{ key: '__new', label: trigger.query.trim(), hint: 'link to a new page' }] : [])] : filtered.map((c) => ({ key: c.id, label: c.label, hint: c.hint, icon: c.icon }));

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
        <span className="be-handle-btn grip" draggable onDragStart={dragStart} title="Drag to move">⋮⋮</span>
      </div>
      {/* tippy moves the bubble element out of the tree, so it gets a wrapper of its own */}
      <div>{editor && (
        <BubbleMenu editor={editor} tippyOptions={{ duration: 120, aria: { content: null, expanded: false } }} shouldShow={({ editor: e, state }) => !state.selection.empty && !e.isActive('codeBlock') && !e.isActive('rawBlock') && !(state.selection instanceof NodeSelection)}>
          <div className="be-bubble">
            <button type="button" className={editor.isActive('bold') ? 'on' : ''} onClick={() => editor.chain().focus().toggleBold().run()}><b>B</b></button>
            <button type="button" className={editor.isActive('italic') ? 'on' : ''} onClick={() => editor.chain().focus().toggleItalic().run()}><i>I</i></button>
            <button type="button" className={editor.isActive('strike') ? 'on' : ''} onClick={() => editor.chain().focus().toggleStrike().run()}><s>S</s></button>
            <button type="button" className={editor.isActive('code') ? 'on' : ''} onClick={() => editor.chain().focus().toggleCode().run()}>{'</>'}</button>
            <button type="button" title="Link to a wiki page" onClick={() => {
              const { from, to } = editor.state.selection;
              const text = editor.state.doc.textBetween(from, to, ' ');
              editor.chain().focus().insertContentAt({ from, to }, { type: 'wikiLink', attrs: { raw: `[[${text}]]` } }).run();
            }}>[[ ]]</button>
            <button type="button" title="Web link" className={editor.isActive('link') ? 'on' : ''} onClick={() => {
              if (editor.isActive('link')) { editor.chain().focus().unsetMark('link').run(); return; }
              const href = window.prompt('Link address (https://…)');
              if (href && /^https?:\/\//.test(href)) editor.chain().focus().setMark('link', { href }).run();
            }}>🔗</button>
          </div>
        </BubbleMenu>
      )}</div>
      <EditorContent editor={editor} />
      {trigger && items.length > 0 && (
        <div className="be-menu" style={{ left: trigger.x, top: trigger.y }} role="listbox" aria-label={trigger.kind === 'slash' ? 'Insert block' : 'Link to page'}>
          {items.map((it, i) => (
            <button type="button" key={it.key} role="option" aria-selected={i === active} className={`${i === active ? 'on' : ''} ${'icon' in it ? '' : 'no-icon'}`} onMouseEnter={() => setActive(i)} onMouseDown={(e) => { e.preventDefault(); choose(i); }}>
              {'icon' in it && <span className="be-menu-icon">{(it as { icon?: string }).icon}</span>}
              <span className="be-menu-label">{it.label}</span>
              <span className="be-menu-hint">{it.hint}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
