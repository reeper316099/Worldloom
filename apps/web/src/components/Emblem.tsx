/** A universe's emblem: its frame and glyph (emblem.ts) drawn as inline SVG in the colours of the skin around it. */
import { GLYPH_PATHS, SHAPE_PATHS, emblemFor, type EmblemGlyph, type EmblemShape } from '../emblem';

interface Props {
  /** the universe's id (a world slug); picks the mark unless shape and glyph are given */
  id: string;
  size?: number;
  shape?: EmblemShape;
  glyph?: EmblemGlyph | 'lock' | 'nexus';
  /** the name to announce; leave out when the name is written next to the emblem */
  label?: string;
}

export function Emblem({ id, size = 48, shape, glyph, label }: Props) {
  const spec = emblemFor(id);
  const s = shape ?? spec.shape;
  const g = glyph ?? spec.glyph;
  return (
    <svg className="emblem" width={size} height={size} viewBox="0 0 64 64" role={label ? 'img' : undefined} aria-label={label} aria-hidden={label ? undefined : true} focusable="false">
      <path d={SHAPE_PATHS[s]} className="emblem-frame" />
      <g className="emblem-glyph" dangerouslySetInnerHTML={{ __html: GLYPH_PATHS[g] }} />
    </svg>
  );
}
