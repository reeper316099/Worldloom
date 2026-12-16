import { useSearch, useTypes } from '../hooks';
import { typeColor } from '../library';
import { Empty, Loading } from '../components/States';
import { Orn } from '../components/Ornaments';

export function SearchScreen({ w, text }: { w: string; text: string }) {
  const { data, isFetching } = useSearch(w, text);
  const types = useTypes(w);
  const name = (slug?: string) => types.data?.find((t) => t.slug === slug)?.name ?? slug;
  return (
    <div className="reading-column">
      <header className="page-head"><div className="grow"><div className="eyebrow"><Orn name="planet" size={16} />Find</div><h1 className="title">Search</h1><div className="muted flavor">Jump anywhere</div></div></header>
      <div className="muted search-count">{isFetching ? 'Searching…' : `${data?.length ?? 0} result(s) for “${text}”`}</div>
      {!data && isFetching && <Loading label="Searching" />}
      {data?.length === 0 && !isFetching && (
        <Empty title="Nothing matched">
          <p className="muted">Try fewer words, or filter with <code>type:character</code> or <code>tag:villain</code>.</p>
          <a className="btn" href={`#/w/${w}/new?title=${encodeURIComponent(text)}`}>Create a page</a>
        </Empty>
      )}
      <div className="results">
        {data?.map((h) => (
          <a key={h.id} className="card result" href={`#/w/${w}/p/${h.slug}`} style={{ ['--type' as string]: typeColor(types.data, h.type) }}>
            <span className="result-head"><strong>{h.title}</strong> <span className="badge">{name(h.type)}</span></span>
            <span className="muted result-snippet">{h.snippet}</span>
          </a>
        ))}
      </div>
    </div>
  );
}
