/** Page covers are built-in woven gradients (ids c1–c8), so nothing is uploaded or fetched. */
export const COVERS = ['c1', 'c2', 'c3', 'c4', 'c5', 'c6', 'c7', 'c8'];

export function CoverPicker({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  return (
    <div className="cover-picker" role="group" aria-label="Page cover">
      {COVERS.map((c, i) => <button type="button" key={c} className={`cover-${c} ${value === c ? 'on' : ''}`} aria-label={`Cover ${i + 1}`} aria-pressed={value === c} onClick={() => onChange(c)} />)}
      <button type="button" className="none" onClick={() => onChange('')}>No cover</button>
    </div>
  );
}
