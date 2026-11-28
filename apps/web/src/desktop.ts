/**
 * Desktop bridge. Under the Wails shell the page gets its per-launch token and native helpers from Go
 * bindings (window.go.main.Desktop), menu actions and live events arrive as Wails runtime events.
 * In a plain browser (dev server, `worldloom-server`) nothing here is needed.
 */
interface WailsDesktop {
  Config(): Promise<{ baseUrl: string; token: string; transport?: string }>;
  ChooseFolder(): Promise<string>;
  ChooseDataDir(): Promise<string>;
  RevealDataDir(): Promise<void>;
  Smoke(): Promise<boolean>;
  SmokeDone(report: string): Promise<void>;
}
interface WailsRuntime { EventsOn(name: string, cb: (...a: unknown[]) => void): () => void }
declare global {
  interface Window {
    go?: { main?: { Desktop?: WailsDesktop } };
    runtime?: WailsRuntime;
  }
}

export async function initDesktop(): Promise<void> {
  const d = window.go?.main?.Desktop;
  if (!d) return;
  window.worldloom = await d.Config();
  const rt = window.runtime;
  window.worldloomDesktop = {
    chooseFolder: async () => (await d.ChooseFolder()) || null,
    chooseDataDir: async () => (await d.ChooseDataDir()) || null,
    revealDataDir: () => d.RevealDataDir(),
    onMenu: (cb) => rt?.EventsOn('menu', (a) => cb(String(a))) ?? (() => undefined),
  };
}

/** Live events: Wails runtime events in the desktop app, SSE in a browser. Returns an unsubscribe function. */
export function subscribeEvents(onEvent: () => void): () => void {
  const cfg = window.worldloom ?? { baseUrl: '', token: 'dev-token' };
  if (cfg.transport === 'wails' && window.runtime) return window.runtime.EventsOn('wl-event', () => onEvent());
  const es = new EventSource(`${cfg.baseUrl}/api/v1/events?access_token=${cfg.token}`);
  es.onmessage = () => onEvent();
  return () => es.close();
}

/** Desktop smoke test: prove the token bridge and the in-process API work, report back to Go, and quit. */
export async function runSmoke(api: { get<T>(p: string): Promise<T> }): Promise<void> {
  const d = window.go?.main?.Desktop;
  if (!d || !(await d.Smoke())) return;
  const report: Record<string, unknown> = { transport: window.worldloom?.transport, hasRuntime: !!window.runtime };
  try {
    const worlds = await api.get<Array<{ slug: string }>>('/worlds');
    const starters = await api.get<Array<{ id: string }>>('/starter-worlds');
    report.worlds = worlds.length;
    report.starters = starters.map((s) => s.id);
    report.root = !!document.getElementById('root')?.childElementCount;
  } catch (e) {
    report.error = String(e);
  }
  await d.SmokeDone(JSON.stringify(report));
}
