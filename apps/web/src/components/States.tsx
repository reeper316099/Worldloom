/** Shared loading and empty states, so every screen says "nothing here yet" the same way. */
import type { ReactNode } from 'react';

export function Loading({ label = 'Loading', lines = 4 }: { label?: string; lines?: number }) {
  return (
    <div className="loading" role="status" aria-label={label}>
      <span className="skeleton loading-title" />
      {Array.from({ length: lines }, (_, i) => <span key={i} className="skeleton" style={{ width: `${92 - ((i * 17) % 40)}%` }} />)}
    </div>
  );
}

export function Empty({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="empty">
      <h2>{title}</h2>
      {children}
    </div>
  );
}
