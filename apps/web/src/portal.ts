/**
 * Portal: when you enter a universe, one ring grows from the middle of the screen and fades, in the colour of that universe's
 * skin. One pulse of 260 ms, animating only transform and opacity, so nothing flashes. Navigation is never delayed: the ring
 * plays over the new screen. It is skipped under reduced motion and in Plain mode.
 */
import { skinFor } from './skin';

const MS = 260;

export function playPortal(world: string) {
  if (matchMedia('(prefers-reduced-motion: reduce)').matches || 'plain' in document.documentElement.dataset) return;
  const ring = document.createElement('div');
  ring.className = 'portal-ring';
  ring.dataset.skin = skinFor(world);
  ring.setAttribute('aria-hidden', 'true');
  document.body.appendChild(ring);
  const done = () => ring.remove();
  ring.addEventListener('animationend', done, { once: true });
  setTimeout(done, MS + 100); // if the animation never reports back
}

/** Any link marked data-portal="<world slug>" plays the ring when it is clicked (plain left-click, no modifier keys). */
export function installPortalLinks(): () => void {
  const onClick = (e: MouseEvent) => {
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    const a = (e.target as Element | null)?.closest<HTMLElement>('a[data-portal]');
    if (a?.dataset.portal) playPortal(a.dataset.portal);
  };
  document.addEventListener('click', onClick);
  return () => document.removeEventListener('click', onClick);
}
