import type { ReactNode } from 'react';

type Tone = 'cardstock' | 'forest' | 'forest-deep';

export function Section({ tone = 'cardstock', label, children }:
  { tone?: Tone; label?: string; children: ReactNode }) {
  return (
    <section className={`section section--${tone}`}>
      {label && <div className="label"><span className="label__mark" />{label}</div>}
      {children}
    </section>
  );
}
