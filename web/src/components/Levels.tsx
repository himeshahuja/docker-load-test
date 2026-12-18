import type { Level } from '../metrics';

/** The Monte Carlo levels as the engine reported them: the share of trials that broke at each load multiple. */
export function Levels({ levels, planned }: { levels: Level[]; planned: number[] }) {
  return (
    <figure className="levels">
      <figcaption className="label label--on-forest">Trials that broke, by load level</figcaption>
      <div className="levels__bars">
        {planned.map((lv) => {
          const r = levels.find((l) => l.level === lv);
          const frac = r ? r.broke / r.trials : 0;
          return (
            <div key={lv} className={`levels__col${r ? '' : ' levels__col--pending'}`}>
              <div className="levels__track">
                <div className={`levels__fill${frac === 1 ? ' levels__fill--all' : ''}`} style={{ height: `${Math.max(frac * 100, r ? 2 : 0)}%` }} />
              </div>
              <span className="levels__value">{r ? `${r.broke}/${r.trials}` : '…'}</span>
              <span className="levels__x">{lv}×</span>
              {r && <span className="levels__detail">{r.errorPct}% err · p95 {r.p95}</span>}
            </div>
          );
        })}
      </div>
    </figure>
  );
}
