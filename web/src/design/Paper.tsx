import type { ReactNode } from 'react';
import { PaperGrain } from './PaperGrain';

export function Paper({ children }: { children: ReactNode }) {
  return (
    <div className="paper">
      {children}
      <PaperGrain />
    </div>
  );
}
