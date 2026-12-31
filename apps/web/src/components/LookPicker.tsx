/** Pick how a world looks: its skin and its emblem. "Automatic" keeps the one made from the world's id. */
import { EMBLEM_GLYPHS, EMBLEM_SHAPES, autoEmblem, type EmblemGlyph, type EmblemShape } from '../emblem';
import { SKINS, SKIN_NAMES, autoSkin, type Look } from '../skin';
import { Emblem } from './Emblem';

/** `id` is the world's slug; a new world has none yet, so its automatic look cannot be previewed. */
export function LookPicker({ id, value, onChange }: { id?: string; value: Required<Look>; onChange: (v: Required<Look>) => void }) {
  const auto = autoEmblem(id ?? '');
  const skin = SKINS.find((s) => s === value.skin) ?? (id ? autoSkin(id) : 'prime');
  const shape = EMBLEM_SHAPES.find((s) => s === value.emblemShape) ?? auto.shape;
  const glyph = EMBLEM_GLYPHS.find((g) => g === value.emblemGlyph) ?? auto.glyph;
  const marks = <T extends EmblemShape | EmblemGlyph>(label: string, key: 'emblemShape' | 'emblemGlyph', all: readonly T[], draw: (x: T) => { shape: EmblemShape; glyph: EmblemGlyph }) => (
    <div className="look-row" role="group" aria-label={label}>
      <button type="button" className={`chip pick ${value[key] ? '' : 'on'}`} aria-pressed={!value[key]} onClick={() => onChange({ ...value, [key]: '' })}>Automatic</button>
      {all.map((x) => (
        <button type="button" key={x} className={`look-mark ${value[key] === x ? 'on' : ''}`} aria-label={`${label}: ${x}`} title={x} aria-pressed={value[key] === x} onClick={() => onChange({ ...value, [key]: x })}>
          <Emblem id="" size={28} {...draw(x)} />
        </button>
      ))}
    </div>
  );
  return (
    <>
      <div className="f"><span>Look</span>
        <div className="look-row" role="group" aria-label="Look">
          <button type="button" className={`chip pick ${value.skin ? '' : 'on'}`} aria-pressed={!value.skin} onClick={() => onChange({ ...value, skin: '' })}>Automatic</button>
          {SKINS.map((s) => (
            <button type="button" key={s} data-skin={s} className={`look-skin ${value.skin === s ? 'on' : ''}`} aria-pressed={value.skin === s} onClick={() => onChange({ ...value, skin: s })}>
              <i aria-hidden="true" />{SKIN_NAMES[s]}
            </button>
          ))}
        </div>
      </div>
      <div className="f"><span>Emblem</span>
        <div className="row">
          {(id || (value.emblemShape && value.emblemGlyph)) && <span className="look-preview" data-skin={skin}><Emblem id="" size={48} shape={shape} glyph={glyph} label="Emblem preview" /></span>}
          <div className="grow look-marks">
            {marks('Emblem frame', 'emblemShape', EMBLEM_SHAPES, (x) => ({ shape: x, glyph }))}
            {marks('Emblem mark', 'emblemGlyph', EMBLEM_GLYPHS, (x) => ({ shape, glyph: x }))}
          </div>
        </div>
      </div>
    </>
  );
}
