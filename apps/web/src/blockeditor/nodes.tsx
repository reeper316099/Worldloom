/** TipTap node and mark types for Worldloom's block editor (wiki chips, directive blocks, raw Markdown). */
import { Extension, Mark, Node, InputRule, mergeAttributes } from '@tiptap/core';
import { NodeViewContent, NodeViewWrapper, ReactNodeViewRenderer, type NodeViewProps } from '@tiptap/react';
import CodeBlock from '@tiptap/extension-code-block';
import { useState } from 'react';
import type { World } from '../api';
import { RevealPicker, type Reveal } from '../components/RevealPicker';

// ------------------------------------------------------------------ shared attributes

/** Every block remembers how many newlines preceded it, so saving never reflows a page. */
export const Spacing = Extension.create({
  name: 'spacing',
  addGlobalAttributes() {
    return [
      {
        types: ['paragraph', 'heading', 'bulletList', 'orderedList', 'taskList', 'blockquote', 'codeBlock', 'horizontalRule', 'rawBlock', 'directive', 'macroBlock', 'table'],
        attributes: { gap: { default: null, rendered: false, keepOnSplit: false } },
      },
      { types: ['table'], attributes: { delim: { default: null, rendered: false } } },
      { types: ['bulletList'], attributes: { bullet: { default: '-', rendered: false } } },
      { types: ['orderedList'], attributes: { delim: { default: '.', rendered: false } } },
      { types: ['taskItem'], attributes: { mark: { default: null, rendered: false } } },
      { types: ['horizontalRule'], attributes: { raw: { default: '---', rendered: false } } },
    ];
  },
});

export const FencedCode = CodeBlock.extend({
  addAttributes() {
    return { ...this.parent?.(), fence: { default: '```', rendered: false }, info: { default: null, rendered: false } };
  },
});

export const LinkMark = Mark.create({
  name: 'link',
  inclusive: false,
  addAttributes() { return { href: { default: '' } }; },
  parseHTML() { return [{ tag: 'a[href]', getAttrs: (el) => ({ href: (el as HTMLElement).getAttribute('href') }) }]; },
  renderHTML({ HTMLAttributes }) { return ['a', mergeAttributes(HTMLAttributes, { class: 'be-link', rel: 'noopener', target: '_blank' }), 0]; },
});

// ------------------------------------------------------------------ inline chips

const linkLabel = (raw: string) => {
  const inner = raw.slice(2, -2);
  const [target, label] = inner.split('|');
  return (label ?? target ?? '').replace(/^[^:#]+:(?=[^\s])/, '').trim() || inner;
};

function Chip({ node, editor, getPos, kind }: NodeViewProps & { kind: 'wiki' | 'macro' }) {
  const raw = String(node.attrs.raw);
  // double-click turns the chip back into its text so it can be edited; typing the closing ]] / }} re-chips it
  const unwrap = () => {
    const pos = typeof getPos === 'function' ? getPos() : undefined;
    if (pos === undefined) return;
    editor.chain().focus().insertContentAt({ from: pos, to: pos + node.nodeSize }, raw).run();
  };
  const macro = /^\{\{\s*([\w/-]+)\s*:?\s*([^}]*)\}\}$/.exec(raw);
  const label = kind === 'wiki' ? linkLabel(raw) : macro ? (macro[1] === 'src' ? `📖 ${macro[2]}` : macro[1] === 'claim' ? `⟨claim: ${macro[2] || '…'}` : macro[1] === '/claim' ? '⟩' : `${macro[1]}${macro[2] ? ': ' + macro[2] : ''}`) : raw;
  return (
    <NodeViewWrapper as="span" className={`be-chip be-${kind}`} title={`${raw} (double-click to edit)`} onDoubleClick={unwrap} data-drag-handle>
      {label}
    </NodeViewWrapper>
  );
}

const atomInline = (name: string, kind: 'wiki' | 'macro', find: RegExp) => Node.create({
  name,
  group: 'inline',
  inline: true,
  atom: true,
  selectable: true,
  addAttributes() { return { raw: { default: '' } }; },
  parseHTML() { return [{ tag: `span[data-${name}]`, getAttrs: (el) => ({ raw: (el as HTMLElement).getAttribute(`data-${name}`) }) }]; },
  renderHTML({ node }) { return ['span', { [`data-${name}`]: node.attrs.raw }, String(node.attrs.raw)]; },
  renderText({ node }) { return String(node.attrs.raw); },
  addNodeView() { return ReactNodeViewRenderer((p: NodeViewProps) => <Chip {...p} kind={kind} />); },
  addInputRules() {
    return [new InputRule({ find, handler: ({ state, range, match }) => { state.tr.replaceWith(range.from, range.to, this.type.create({ raw: match[0] })); } })];
  },
});

export const WikiLink = atomInline('wikiLink', 'wiki', /\[\[[^[\]\n]+\]\]$/);
export const Macro = atomInline('macro', 'macro', /\{\{[^{}\n]+\}\}$/);

// ------------------------------------------------------------------ block nodes

/** Markdown the block view does not model (tables, footnotes, odd spacing): edited as text, saved verbatim. */
export const RawBlock = Node.create({
  name: 'rawBlock',
  group: 'block',
  content: 'text*',
  marks: '',
  code: true,
  defining: true,
  addAttributes() { return { lang: { default: 'markdown', rendered: false } }; },
  parseHTML() { return [{ tag: 'pre[data-raw]', preserveWhitespace: 'full' }]; },
  renderHTML() { return ['pre', { 'data-raw': '', class: 'be-raw' }, ['code', 0]]; },
});

function MacroBlockView({ node, updateAttributes, selected }: NodeViewProps) {
  const raw = String(node.attrs.raw);
  const [edit, setEdit] = useState(false);
  const m = /^\{\{\s*([\w-]+)\s*:?\s*([^}]*)\}\}/.exec(raw);
  const label = m?.[1] === 'infobox' ? 'Infobox' : m?.[1] === 'toc' ? 'Table of contents' : m?.[1] === 'embed' ? `Embedded: ${m[2]}` : raw;
  return (
    <NodeViewWrapper className={`be-macro-block ${selected ? 'sel' : ''}`} data-drag-handle>
      {edit
        ? <input autoFocus defaultValue={raw} onBlur={(e) => { updateAttributes({ raw: e.target.value }); setEdit(false); }} onKeyDown={(e) => { if (e.key === 'Enter') (e.target as HTMLInputElement).blur(); }} />
        : <span onDoubleClick={() => setEdit(true)} title="Double-click to edit">{m?.[1] === 'infobox' ? '▤ ' : m?.[1] === 'toc' ? '☰ ' : '⧉ '}{label}</span>}
    </NodeViewWrapper>
  );
}

export const MacroBlock = Node.create({
  name: 'macroBlock',
  group: 'block',
  atom: true,
  draggable: true,
  addAttributes() { return { raw: { default: '{{infobox}}' } }; },
  parseHTML() { return [{ tag: 'div[data-macro-block]', getAttrs: (el) => ({ raw: (el as HTMLElement).getAttribute('data-macro-block') }) }]; },
  renderHTML({ node }) { return ['div', { 'data-macro-block': node.attrs.raw }, String(node.attrs.raw)]; },
  addNodeView() { return ReactNodeViewRenderer(MacroBlockView); },
});

// ---- directive containers (:::spoiler, :::continuity, :::dm, :::callout, ::::diff)

export const DIRECTIVES: Record<string, { label: string; icon: string; tone: string }> = {
  spoiler: { label: 'Spoiler', icon: '▧', tone: 'warning' },
  continuity: { label: 'Continuity', icon: '⑂', tone: 'secondary' },
  dm: { label: 'DM only', icon: '🎲', tone: 'danger' },
  callout: { label: 'Callout', icon: '💡', tone: 'primary' },
  toggle: { label: 'Toggle', icon: '▸', tone: 'primary' },
  diff: { label: 'Continuity diff', icon: '⇄', tone: 'secondary' },
};

const attr = (params: string, key: string) => new RegExp(`${key}="([^"]*)"|${key}=([^\\s}]+)`).exec(params)?.slice(1).find((x) => x !== undefined);

/** Directive params <-> spoiler gate. */
export const gateOf = (params: string): Reveal | undefined => {
  const arc = attr(params, 'arc');
  if (arc) return { arcId: arc };
  const src = attr(params, 'src');
  return src ? { sourceId: src, at: Number(attr(params, 'at') ?? 0) } : undefined;
};
export const paramsOfGate = (r?: Reveal) => (!r ? '' : 'arcId' in r ? `{arc="${r.arcId}"}` : `{src="${r.sourceId}" at=${r.at}}`);

export interface DirectiveContext { world?: World }
export const directiveContext: DirectiveContext = {};

function DirectiveView({ node, updateAttributes }: NodeViewProps) {
  const name = String(node.attrs.name);
  const params = String(node.attrs.params ?? '');
  const d = DIRECTIVES[name] ?? { label: name, icon: '◇', tone: 'primary' };
  const world = directiveContext.world;
  const [open, setOpen] = useState(false);
  const [collapsed, setCollapsed] = useState(false);
  const ids = (attr(params, 'ids') ?? '').split(',').map((s) => s.trim()).filter(Boolean);
  const summary = name === 'spoiler' ? (() => {
    const g = gateOf(params);
    if (!g) return 'no gate';
    if ('arcId' in g) return `until arc ${world?.arcs.find((a) => a.id === g.arcId)?.name ?? g.arcId}`;
    const s = world?.sources.find((x) => x.id === g.sourceId);
    return `until ${s?.name ?? g.sourceId} ${s?.units.label.toLowerCase() ?? ''} ${g.at}`;
  })() : name === 'continuity' ? (ids.map((id) => world?.continuities.find((c) => c.id === id)?.name ?? id).join(', ') || 'no continuity') : name === 'callout' ? (attr(params, 'type') ?? 'note') : params;
  if (name === 'toggle') {
    const title = attr(params, 'title') ?? '';
    return (
      <NodeViewWrapper className={`be-toggle ${collapsed ? 'collapsed' : ''}`}>
        <div className="be-toggle-head" contentEditable={false}>
          <button type="button" className="be-toggle-chev" aria-label={collapsed ? 'Expand section' : 'Collapse section'} aria-expanded={!collapsed} onClick={() => setCollapsed(!collapsed)}>{collapsed ? '▸' : '▾'}</button>
          {/* quotes and braces would break the directive line, so they are left out of titles */}
          <input aria-label="Toggle title" value={title} placeholder="Toggle title" onChange={(e) => updateAttributes({ params: `{title="${e.target.value.replace(/["{}]/g, '')}"}` })} />
        </div>
        <NodeViewContent className="be-directive-body" />
      </NodeViewWrapper>
    );
  }
  return (
    <NodeViewWrapper className={`be-directive tone-${d.tone}`}>
      <div className="be-directive-head" contentEditable={false}>
        <span className="be-directive-icon">{d.icon}</span>
        <strong>{d.label}</strong>
        <button type="button" className="be-directive-summary" onClick={() => setOpen(!open)} title="Change settings">{summary}</button>
      </div>
      {open && (
        <div className="be-directive-settings" contentEditable={false}>
          {name === 'spoiler' && world && <RevealPicker world={world} value={gateOf(params)} label="Block gate" onChange={(r) => updateAttributes({ params: paramsOfGate(r) })} />}
          {name === 'continuity' && world && world.continuities.map((c) => (
            <label key={c.id} className="row"><input type="checkbox" style={{ width: 'auto' }} checked={ids.includes(c.id)} onChange={(e) => {
              const next = e.target.checked ? [...ids, c.id] : ids.filter((x) => x !== c.id);
              updateAttributes({ params: `{ids="${next.join(',')}"}` });
            }} />{c.name}</label>
          ))}
          {name === 'callout' && (
            <select style={{ width: 'auto' }} value={attr(params, 'type') ?? 'note'} onChange={(e) => updateAttributes({ params: `{type="${e.target.value}"}` })}>
              {['note', 'tip', 'warning', 'quote'].map((t) => <option key={t}>{t}</option>)}
            </select>
          )}
          {(name === 'dm' || name === 'diff' || !DIRECTIVES[name]) && (
            <input aria-label="Block attributes" defaultValue={params} placeholder='{key="value"}' onBlur={(e) => updateAttributes({ params: e.target.value })} />
          )}
        </div>
      )}
      <NodeViewContent className="be-directive-body" />
    </NodeViewWrapper>
  );
}

export const Directive = Node.create({
  name: 'directive',
  group: 'block',
  content: 'block+',
  defining: true,
  draggable: true,
  addAttributes() {
    return { name: { default: 'callout' }, params: { default: '' }, fence: { default: ':::' } };
  },
  parseHTML() { return [{ tag: 'div[data-directive]', getAttrs: (el) => ({ name: (el as HTMLElement).getAttribute('data-directive') }) }]; },
  renderHTML({ node, HTMLAttributes }) { return ['div', mergeAttributes(HTMLAttributes, { 'data-directive': node.attrs.name }), 0]; },
  addNodeView() { return ReactNodeViewRenderer(DirectiveView); },
});
