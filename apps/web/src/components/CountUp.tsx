/** A number that counts up the first time it is shown (once per id until the app restarts). */
import { useLayoutEffect, useState } from 'react';
import { reducedMotion } from '../motion';

const seen = new Set<string>();
const DURATION = 220;

export function CountUp({ id, value }: { id: string; value: number }) {
  const [frame, setFrame] = useState<number | null>(null);
  useLayoutEffect(() => {
    if (value <= 0 || seen.has(id) || document.hidden || reducedMotion()) return;
    seen.add(id);
    const start = performance.now();
    let raf = 0;
    const step = (now: number) => {
      const t = Math.min(1, Math.max(0, now - start) / DURATION);
      setFrame(t < 1 ? Math.round(value * t) : null);
      if (t < 1) raf = requestAnimationFrame(step);
    };
    setFrame(0);
    raf = requestAnimationFrame(step);
    return () => { cancelAnimationFrame(raf); setFrame(null); };
  }, [id, value]);
  return <>{frame ?? value}</>;
}
