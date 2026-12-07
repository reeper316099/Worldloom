/**
 * In-app replacement for window.confirm: the macOS webview the desktop app runs in has no confirm popup,
 * so window.confirm there answers "no" without ever asking.
 */
import { create } from 'zustand';

interface Ask { title: string; message: string; confirmLabel: string }
const useConfirm = create<{ ask?: Ask & { done: (ok: boolean) => void } }>(() => ({}));

export function askConfirm(ask: Ask): Promise<boolean> {
  useConfirm.getState().ask?.done(false);
  return new Promise((resolve) => useConfirm.setState({ ask: { ...ask, done: (ok) => { useConfirm.setState({ ask: undefined }); resolve(ok); } } }));
}

export function ConfirmHost() {
  const ask = useConfirm((s) => s.ask);
  if (!ask) return null;
  return (
    <div className="overlay confirm-overlay" onMouseDown={() => ask.done(false)}>
      <div className="dialog" role="alertdialog" aria-modal="true" aria-label={ask.title} onMouseDown={(e) => e.stopPropagation()}
        onKeyDown={(e) => { if (e.key === 'Escape') { e.stopPropagation(); ask.done(false); } }}>
        <h3>{ask.title}</h3>
        <p>{ask.message}</p>
        <div className="row"><span className="grow" /><button type="button" className="btn ghost" autoFocus onClick={() => ask.done(false)}>Cancel</button><button type="button" className="btn danger solid" onClick={() => ask.done(true)}>{ask.confirmLabel}</button></div>
      </div>
    </div>
  );
}
