/** Dev-only component gallery (see gallery.html). Uses the real classes; hover and press things to check states. */
import '@fontsource-variable/inter';
import '@fontsource-variable/literata';
import './tokens.css';
import './components.css';
import './styles.css';
import './motion.css';
import { StrictMode, useEffect, useState, type ReactNode } from 'react';
import { createRoot } from 'react-dom/client';
import { applyWorldAccent } from './accent';
import { Icon } from './components/Icon';

const ACCENTS = { default: undefined, ember: '#f08a4b', tide: '#22b8cf', rose: '#ef5d6f', gold: '#d9a520' };

function Group({ title, children }: { title: string; children: ReactNode }) {
  return <section className="card" style={{ display: 'grid', gap: 12, alignContent: 'start' }}><h2 className="home-h" style={{ margin: 0 }}>{title}</h2>{children}</section>;
}
const Line = ({ children }: { children: ReactNode }) => <div className="row" style={{ flexWrap: 'wrap' }}>{children}</div>;

function Gallery() {
  const q = new URLSearchParams(location.search);
  const [theme, setTheme] = useState(q.get('theme') ?? 'dark');
  const [accent, setAccent] = useState(q.get('accent') ?? 'default');
  useEffect(() => { document.documentElement.dataset.theme = theme; }, [theme]);
  useEffect(() => { applyWorldAccent(document.documentElement.style, ACCENTS[accent as keyof typeof ACCENTS]); }, [accent]);
  return (
    <div style={{ height: '100%', overflow: 'auto', padding: 24 }}>
      <Line>
        <h1 className="title grow" style={{ margin: 0 }}>Component gallery</h1>
        <select aria-label="Theme" className="compact" value={theme} onChange={(e) => setTheme(e.target.value)}><option>dark</option><option>light</option></select>
        <select aria-label="World accent" className="compact" value={accent} onChange={(e) => setAccent(e.target.value)}>{Object.keys(ACCENTS).map((a) => <option key={a}>{a}</option>)}</select>
      </Line>
      <div className="grid" style={{ gridTemplateColumns: 'repeat(auto-fill, minmax(380px, 1fr))', marginTop: 16 }}>
        <Group title="Buttons">
          <Line><button className="btn primary">Primary</button><button className="btn">Secondary</button><button className="btn ghost">Ghost</button><button className="btn danger">Danger</button><button className="btn danger solid">Delete</button></Line>
          <Line><button className="btn primary" disabled>Primary off</button><button className="btn" disabled>Secondary off</button><button className="btn on">Selected</button></Line>
          <Line><button className="btn small">Small</button><button className="btn"><Icon name="edit" size={14} />With icon</button><button className="btn icon-btn" aria-label="Settings"><Icon name="settings" /></button></Line>
          <Line><span className="seg"><button className="on" aria-pressed="true">Blocks</button><button aria-pressed="false">Source</button></span></Line>
        </Group>
        <Group title="Form controls">
          <label className="f">Text<input placeholder="Placeholder" /></label>
          <label className="f">Select<select><option>Draft</option><option>Complete</option></select></label>
          <label className="f">Disabled<input disabled value="Read only" readOnly /></label>
          <label className="f">Long text<textarea rows={2} defaultValue="A line of text." /></label>
          <Line><label className="row"><input type="checkbox" defaultChecked /> Checked</label><label className="row"><input type="checkbox" /> Unchecked</label><label className="row"><input type="radio" defaultChecked /> Radio</label></Line>
          <label className="f">Range<input type="range" /></label>
        </Group>
        <Group title="Chips, badges, pills, progress">
          <div className="chips"><button className="chip">Chip</button><button className="chip on">Selected chip</button><span className="chip off">Off</span></div>
          <Line><span className="badge">Draft</span><span className="badge stub">Stub</span><span className="badge complete">Complete</span></Line>
          <Line><button className="pill author"><Icon name="edit" size={14} />Author mode</button><button className="pill reader"><Icon name="eye" size={14} />Reader mode</button></Line>
          <div className="bar"><i style={{ width: '38%' }} /></div>
        </Group>
        <Group title="Cards, callouts, text">
          <a className="card" href="#gallery">A card that is a link lifts on hover</a>
          <div className="callout">A note.</div>
          <div className="callout warn">A warning, marked by its text as well as its edge.</div>
          <p style={{ margin: 0 }}>Body text, <a href="#gallery">a link</a>, <span className="muted">muted text</span> and <code>code</code>.</p>
        </Group>
        <Group title="Dialog and palette">
          <div className="dialog" style={{ width: '100%' }}><h3>Delete this world?</h3><div className="muted">A backup is made first.</div><Line><span className="grow" /><button className="btn">Cancel</button><button className="btn danger solid">Delete world</button></Line></div>
          <div className="palette" style={{ width: '100%' }}><input aria-label="Search" placeholder="Type a command…" /><div className="list"><div className="item sel"><strong>Selected command</strong><span className="snip">Ctrl/Cmd+K</span></div><div className="item"><strong>Another command</strong></div></div></div>
        </Group>
        <Group title="Menus, toast, hover card">
          <div className="be-menu" style={{ position: 'static' }}><div className="be-menu-group">Insert</div><button className="on"><span className="be-menu-icon">H</span><span className="be-menu-label">Heading</span><span className="be-menu-hint">Section title</span></button><button><span className="be-menu-icon">▦</span><span className="be-menu-label">Table</span><span className="be-menu-hint">Rows and columns</span></button></div>
          <div className="toast"><span>Saved to backups</span><button className="btn small">Undo</button></div>
          <div className="hovercard" style={{ position: 'static' }}><strong>Keld Pass</strong><div className="muted">The only road north.</div></div>
        </Group>
        <Group title="Table and entries">
          <table className="cmp"><thead><tr><th>Field</th><th>Web novel</th></tr></thead><tbody><tr><th>Status</th><td>Alive</td></tr><tr className="differs"><th>Tier (differs)</th><td>Blaze</td></tr></tbody></table>
          <Line><a className="entry" href="#gallery">Brannoch Keld <small className="muted">character</small></a></Line>
        </Group>
        <Group title="Empty and loading">
          <div className="empty"><h2>No tier lists yet</h2><p className="muted">Name one above to start.</p><button className="btn primary">Create tier list</button></div>
          <span className="skeleton" style={{ width: '70%' }} /><span className="skeleton" /><span className="skeleton" style={{ width: '45%' }} />
        </Group>
      </div>
    </div>
  );
}

createRoot(document.getElementById('root')!).render(<StrictMode><Gallery /></StrictMode>);
