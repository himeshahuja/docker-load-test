import type { ReactNode } from 'react';

export function Tag({ variant = 'outline', children }:
  { variant?: 'final' | 'outline' | 'archive' | 'new'; children: ReactNode }) {
  return <span className={`tag tag--${variant}`}>{children}</span>;
}
