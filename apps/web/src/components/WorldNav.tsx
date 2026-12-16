/** The world rail: identity, new page, the page tree and page types. The world's sections are tabs (see Shell.tsx). */
import { go } from '../router';
import { useTypes, useWorld } from '../hooks';
import { useApp } from '../store';
import { categoryIcon, typeColor } from '../library';
import { Icon } from './Icon';
import { PageTree } from './PageTree';
import { Brand, UniverseDock } from './Shell';

export function WorldNav({ slug }: { slug: string }) {
  const { data: world } = useWorld(slug);
  const types = useTypes(slug);
  return (
    <nav className="sidebar" aria-label="World">
      <Brand />
      <UniverseDock current={slug} />
      <a className="side-world" href={`#/w/${slug}`} title={world?.name ?? slug}>
        <span className="side-world-icon" aria-hidden="true">{world?.icon || categoryIcon(world?.category)}</span>
        <span className="side-world-name">{world?.name ?? slug}<small>{world?.category ?? 'World'}</small></span>
      </a>
      <button type="button" className="side-link" title="New page" onClick={() => go(`/w/${slug}/new`)}><Icon name="plus" /><span className="grow">New page</span></button>
      <div className="side-scroll">
        <PageTree key={slug} w={slug} />
        {!!types.data?.length && (
          <div className="side-section">
            <div className="side-title">Page types</div>
            {types.data.map((t) => <a key={t.slug} className="side-link" title={t.name} href={`#/w/${slug}/search?q=${encodeURIComponent('type:' + t.slug)}`}><span className="side-dot" style={{ background: typeColor(types.data, t.slug) }} /><span>{t.name}</span></a>)}
          </div>
        )}
      </div>
      <a className="side-link side-foot" href="#/" title="All worlds"><Icon name="home" /><span>All worlds</span></a>
    </nav>
  );
}
