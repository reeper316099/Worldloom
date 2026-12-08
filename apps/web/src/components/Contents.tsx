/** The Contents box at the top of a page, built from the headings the viewer can actually see. */
import { useMemo, useState } from 'react';
import { contentsTree, type Entry } from '../contents';
import { scrollBehavior } from '../motion';

/** Heading links cannot be plain anchors: the app uses the URL hash to choose the screen. */
export function jumpTo(id: string) {
  const el = document.getElementById(id);
  if (!el) return;
  for (let p = el.closest('details'); p; p = p.parentElement?.closest('details') ?? null) p.open = true;
  el.scrollIntoView({ behavior: scrollBehavior(), block: 'start' });
}

const headingsIn = (html: string) =>
  [...new DOMParser().parseFromString(html, 'text/html').querySelectorAll('h1[id], h2[id], h3[id], h4[id]')]
    .map((el) => ({ id: el.id, text: (el.textContent ?? '').trim(), depth: Number(el.tagName[1]) }));

export function Contents({ html }: { html: string }) {
  const tree = useMemo(() => contentsTree(headingsIn(html)), [html]);
  const [open, setOpen] = useState(() => localStorage.getItem('wl-contents') !== '0');
  const toggle = () => { setOpen(!open); try { localStorage.setItem('wl-contents', open ? '0' : '1'); } catch { /* private mode */ } };
  // nothing to navigate with a single heading; a page with its own {{toc}} already has a list
  const total = tree.length + tree.reduce((n, e) => n + e.children.length, 0);
  if (total < 2 || html.includes('class="toc"')) return null;
  const list = (entries: Entry[]) => (
    <ol>
      {entries.map((e) => (
        <li key={e.id}>
          <button type="button" onClick={() => jumpTo(e.id)}><span className="num">{e.number}</span> {e.text}</button>
          {e.children.length > 0 && list(e.children)}
        </li>
      ))}
    </ol>
  );
  return (
    <nav className="contents" aria-label="Contents">
      <div className="contents-head"><strong>Contents</strong><button type="button" aria-expanded={open} onClick={toggle}>{open ? 'hide' : 'show'}</button></div>
      {open && list(tree)}
    </nav>
  );
}
