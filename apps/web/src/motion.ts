/** The JavaScript half of motion.css: anything animated from code asks here first. */
export const reducedMotion = () => typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;

export const scrollBehavior = (): ScrollBehavior => (reducedMotion() ? 'auto' : 'smooth');

/** Runs a visual change inside a crossfade when the webview can; otherwise just runs it. */
export function crossfade(change: () => void) {
  const doc = document as unknown as { startViewTransition?: (cb: () => void) => { ready: Promise<void> } };
  if (!doc.startViewTransition || document.hidden || reducedMotion()) return change();
  // `ready` rejects when a newer transition replaces this one; the change itself still happens
  doc.startViewTransition(change).ready.catch(() => {});
}
