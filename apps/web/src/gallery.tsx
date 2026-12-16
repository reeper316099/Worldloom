/**
 * Dev-only component gallery (see gallery.html): every shared component and state, in both themes, five world accents and
 * both densities. It uses the real classes; the .is-hover/.is-active/.is-focus hooks force a state so all of them are visible
 * at once. The production build only bundles main.tsx, so this never ships. e2e/gallery.spec.ts checks it with axe.
 */
import '@fontsource-variable/inter';
import '@fontsource-variable/literata';
import '@fontsource-variable/sora';
import '@fontsource-variable/outfit';
import './tokens.css';
import './skins.css';
import './components.css';
import './styles.css';
import './shell.css';
import './screens.css';
import './atmosphere.css';
import './kit.css';
import './motion.css';
import { StrictMode, useEffect, useState, type ReactNode } from 'react';
import { createRoot } from 'react-dom/client';
import { applyWorldAccent } from './accent';
import { Icon } from './components/Icon';
import { Emblem } from './components/Emblem';
import { Orn, OrnamentSprite, type OrnamentName } from './components/Ornaments';
import { Band, EmblemTile, UniverseCard } from './components/Universe';
import { EMBLEM_GLYPHS, EMBLEM_SHAPES } from './emblem';
import { SKINS, SKIN_NAMES, applySkin, type Skin } from './skin';

const ACCENTS = { default: undefined, ember: '#f08a4b', tide: '#22b8cf', rose: '#ef5d6f', gold: '#d9a520' };

function Group({ title, children }: { title: string; children: ReactNode }) {
  return <section className="card" style={{ display: 'grid', gap: 12, alignContent: 'start' }}><h2 className="home-h" style={{ margin: 0 }}>{title}</h2>{children}</section>;
}
const Line = ({ children }: { children: ReactNode }) => <div className="row" style={{ flexWrap: 'wrap' }}>{children}</div>;

function Gallery() {
  const q = new URLSearchParams(location.search);
  const [theme, setTheme] = useState(q.get('theme') ?? 'dark');
  const [accent, setAccent] = useState(q.get('accent') ?? 'default');
  const [skin, setSkin] = useState(q.get('skin') ?? 'prime');
  const [plain, setPlain] = useState(q.get('plain') === '1');
  const [density, setDensity] = useState(q.get('density') ?? 'comfortable');
  useEffect(() => { document.documentElement.dataset.density = density; }, [density]);
  useEffect(() => { document.documentElement.dataset.theme = theme; }, [theme]);
  useEffect(() => { applySkin(document.documentElement, skin as Skin); }, [skin]);
  useEffect(() => { if (plain) document.documentElement.dataset.plain = ''; else delete document.documentElement.dataset.plain; }, [plain]);
  useEffect(() => { applyWorldAccent(document.documentElement.style, ACCENTS[accent as keyof typeof ACCENTS]); }, [accent]);
  return (
    <div style={{ height: '100%', overflow: 'auto', padding: 24 }}>
      <OrnamentSprite />
      <Line>
        <h1 className="title grow" style={{ margin: 0 }}>Component gallery</h1>
        <select aria-label="Theme" className="compact" value={theme} onChange={(e) => setTheme(e.target.value)}><option>dark</option><option>light</option></select>
        <select aria-label="Skin" className="compact" value={skin} onChange={(e) => setSkin(e.target.value)}>{SKINS.map((k) => <option key={k} value={k}>{SKIN_NAMES[k]}</option>)}</select>
        <label className="row"><input type="checkbox" checked={plain} onChange={(e) => setPlain(e.target.checked)} /> Plain</label>
        <select aria-label="Density" className="compact" value={density} onChange={(e) => setDensity(e.target.value)}><option>comfortable</option><option>compact</option></select>
        <select aria-label="World accent" className="compact" value={accent} onChange={(e) => setAccent(e.target.value)}>{Object.keys(ACCENTS).map((a) => <option key={a}>{a}</option>)}</select>
      </Line>
      <div className="grid" style={{ gridTemplateColumns: 'repeat(auto-fill, minmax(380px, 1fr))', marginTop: 16 }}>
        <Group title="Universe kit, this page's skin">
          <UniverseCard id="saltmarsh" name="Saltmarsh" tagline="A demo world of tides and lanterns." stats={[{ label: 'pages', value: 42 }, { label: 'anchors', value: 3 }]} href="#gallery" />
          <UniverseCard id="vault-nine" name="Vault Nine" tagline="Sealed demo world." sealed href="#gallery" />
          <Line><EmblemTile id="saltmarsh" name="Saltmarsh" current /><EmblemTile id="vault-nine" name="Vault Nine" sealed /><EmblemTile id="a-world-with-a-very-long-name-indeed" name="A world with a very long name indeed" /></Line>
          <Band title="Header band" kicker="Universe"><button className="btn primary">New page</button></Band>
          <Line><span className="anchor-chip"><Orn name="anchor" size={16} />Anchor page</span><span className="anchor-chip"><Orn name="thread" size={16} />Thread</span></Line>
        </Group>
        <Group title="Atmosphere (header bands and the Nexus only)">
          <div className="atm-space" style={{ padding: 16, border: '1px solid var(--border)', borderRadius: 'var(--skin-radius)' }}><div className="glass" style={{ padding: 16 }}>Glass panel on star field: short labels only, never paragraphs.</div><div className="iri-edge" style={{ padding: 16, marginTop: 12 }}>Iridescent edge for the active item.</div></div>
          <p className="muted" style={{ margin: 0 }}>Turn on Plain in the toolbar to see the flat fallback.</p>
        </Group>
        <Group title="Emblems: every frame and glyph">
          <Line>{EMBLEM_SHAPES.map((sh) => <Emblem key={sh} id="x" shape={sh} glyph="rays" size={44} label={`${sh} frame`} />)}</Line>
          <Line>{[...EMBLEM_GLYPHS, 'lock', 'nexus'].map((g) => <Emblem key={g} id="x" shape="circle" glyph={g as 'lock'} size={44} label={`${g} glyph`} />)}</Line>
        </Group>
        <Group title="Ornaments">
          <Line>{(['ring', 'orbit', 'constellation', 'rift', 'star', 'planet', 'portal', 'thread', 'anchor'] as OrnamentName[]).map((n) => <span key={n} title={n}><Orn name={n} size={32} /></span>)}</Line>
        </Group>
        <Group title="All five skins side by side">
          {SKINS.map((k) => (
            <div key={k} className="skin-frame" data-skin={k}>
              <strong style={{ fontFamily: 'var(--font-display)' }}>{SKIN_NAMES[k]}</strong>
              <Line><button className="btn primary">Primary</button><button className="btn">Secondary</button><span className="badge">Badge</span><span className="chip on">Chip</span></Line>
              <Line><EmblemTile id={`demo-${k}`} name="Demo" current /><span className="muted">Muted text, <a href="#gallery">a link</a>.</span></Line>
              <div className="tex-strip" aria-hidden="true" />
            </div>
          ))}
        </Group>
        <Group title="Navigation">
          <nav className="crumbs" aria-label="Breadcrumb example"><span className="crumb"><a href="#gallery">Worlds</a></span><span className="crumb"><Icon name="chevron" size={13} /><a href="#gallery">The Ashen Ascent</a></span><span className="crumb"><Icon name="chevron" size={13} /><span aria-current="page">Kael Marrow</span></span></nav>
          <nav className="tabs" aria-label="Tabs example" style={{ padding: 0, gridArea: 'auto' }}><div className="tab-group"><a className="tab on" href="#gallery" aria-current="page"><Icon name="home" size={16} /><span>Overview</span></a><a className="tab is-hover" href="#gallery"><Icon name="timeline" size={16} /><span>Hover</span></a><a className="tab is-focus" href="#gallery"><Icon name="graph" size={16} /><span>Focus</span></a><a className="tab" href="#gallery"><Icon name="tree" size={16} /><span>Trees</span></a></div></nav>
          <nav className="sidebar" aria-label="Rail example" style={{ position: 'static', width: '100%', gridArea: 'auto' }}><a className="side-link on" href="#gallery" aria-current="page"><Icon name="canon" /><span>Selected</span></a><a className="side-link" href="#gallery"><Icon name="settings" /><span>Default</span></a><button type="button" className="side-link"><Icon name="plus" /><span className="grow">New page</span><kbd>⌘N</kbd></button></nav>
          <button className="jump" aria-label="Open command palette" style={{ width: '100%', maxWidth: 'none' }}><Icon name="search" size={15} /><span className="jump-text">Search or run a command</span><kbd>⌘K</kbd></button>
        </Group>
        <Group title="Button states, forced side by side">
          <Line><button className="btn">Rest</button><button className="btn is-hover">Hover</button><button className="btn is-active">Pressed</button><button className="btn is-focus">Focus</button><button className="btn" disabled>Disabled</button><button className="btn" aria-busy="true">Saving</button></Line>
          <Line><button className="btn primary">Rest</button><button className="btn primary is-hover">Hover</button><button className="btn primary is-active">Pressed</button><button className="btn primary is-focus">Focus</button><button className="btn primary" disabled>Disabled</button><button className="btn primary" aria-busy="true">Saving</button></Line>
          <Line><button className="btn ghost">Rest</button><button className="btn ghost is-hover">Hover</button><button className="btn ghost is-focus">Focus</button><button className="btn danger">Danger</button><button className="btn danger is-hover">Hover</button><button className="btn danger solid is-focus">Focus</button></Line>
        </Group>
        <Group title="Field states">
          <label className="f">Rest<input placeholder="Placeholder" /></label>
          <label className="f">Hover<input className="is-hover" defaultValue="Hovered" /></label>
          <label className="f">Focus<input className="is-focus" defaultValue="Focused" /></label>
          <label className="f">Invalid<input className="is-invalid" aria-invalid="true" aria-describedby="g-err" defaultValue="kael marrow!" /><span id="g-err" className="f-error">Use letters, numbers and dashes only.</span></label>
          <label className="f">Long value<input defaultValue="A very long page title that keeps going past the edge of the field to show that it clips and scrolls instead of growing the layout" /></label>
        </Group>
        <Group title="Callouts, badges, avatars">
          <div className="callout">A note, by its edge and its position.</div>
          <div className="callout ok"><strong>Saved.</strong> Backed up to this computer.</div>
          <div className="callout warn"><strong>Careful.</strong> Gated content is hidden in reader mode.</div>
          <div className="callout danger"><strong>Could not save.</strong> The folder is read-only.</div>
          <Line><span className="badge">Draft</span><span className="badge stub">Stub</span><span className="badge ok">Complete</span><span className="badge danger">Locked</span></Line>
          <Line><span className="avatar" aria-hidden="true">KM</span><span className="avatar lg" aria-hidden="true">AA</span><span className="truncate" style={{ maxWidth: 180 }}>A world name far too long to fit in this narrow column</span></Line>
        </Group>
        <Group title="Error, empty and loading">
          <div className="empty error" role="alert"><h2>This screen could not load</h2><p className="muted">The world folder did not respond.</p><button className="btn">Try again</button></div>
          <div className="empty"><h2>No pages yet</h2><p className="muted">Create the first page of this world.</p><button className="btn primary">New page</button></div>
          <div role="status" aria-label="Loading example"><span className="skeleton" style={{ width: '60%', marginBottom: 8 }} /><span className="skeleton" style={{ marginBottom: 8 }} /><span className="skeleton" style={{ width: '40%' }} /></div>
        </Group>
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
