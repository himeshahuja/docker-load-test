import { useEffect, useRef, useState } from 'react';
import { tokens } from '../design';

// A small line chart drawn on forest: each series a dash pattern in cardstock,
// labelled at its end, and the "all traffic" line, when shown, in spark.

export interface Line { id: string; label: string; values: (number | null)[]; highlight?: boolean }

const DASHES = ['', '6 4', '2 4', '10 4 2 4', '1 3'];
const PAD = { l: 44, r: 96, t: 12, b: 10 };

function niceMax(v: number) {
  if (v <= 0) return 1;
  const p = 10 ** Math.floor(Math.log10(v));
  return [1, 2, 2.5, 5, 10].map((m) => m * p).find((m) => m >= v)!;
}

const auto = (v: number) => (v === 0 ? '0' : v < 1 ? v.toFixed(2) : v < 10 ? v.toFixed(1).replace(/\.0$/, '') : v.toFixed(0));

export function LineChart({ title, unit, lines, span, format = auto }: {
  title: string; unit: string; lines: Line[]; span: number; format?: (v: number) => string;
}) {
  // Drawn at its real size in pixels, so text stays the same size in any column.
  const ref = useRef<HTMLDivElement>(null);
  const [W, setW] = useState(520);
  useEffect(() => {
    const ro = new ResizeObserver(([e]) => setW(Math.max(240, Math.round(e.contentRect.width))));
    ro.observe(ref.current!);
    return () => ro.disconnect();
  }, []);
  const H = W > 700 ? 200 : 150;
  const all = lines.flatMap((l) => l.values.filter((v): v is number => v != null));
  const top = niceMax(Math.max(0, ...all) * 1.1);
  const x = (i: number) => PAD.l + ((W - PAD.l - PAD.r) * i) / Math.max(span - 1, 1);
  const y = (v: number) => PAD.t + (H - PAD.t - PAD.b) * (1 - v / top);
  let dash = 0;
  const shown = lines.map((l) => ({ ...l, dash: l.highlight ? '' : DASHES[dash++ % DASHES.length] }));
  // Spread end labels apart so they never overlap.
  const ends = shown
    .map((l) => { const i = l.values.findLastIndex((v) => v != null); return { l, i, v: i >= 0 ? l.values[i]! : null }; })
    .filter((e) => e.v != null)
    .sort((a, b) => y(a.v!) - y(b.v!));
  let last = -Infinity;
  for (const e of ends) { const want = Math.max(y(e.v!), last + 13); (e as { ly?: number }).ly = want; last = want; }

  return (
    <figure className="chart">
      <figcaption className="label label--on-forest">{title}<span className="chart__unit">{unit}</span></figcaption>
      <div ref={ref} className="chart__box">
      <svg viewBox={`0 0 ${W} ${H}`} width={W} height={H} role="img" aria-label={title}>
        {(all.length ? [0, 0.5, 1] : [0]).map((f) => (
          <g key={f}>
            <line x1={PAD.l} x2={W - PAD.r} y1={y(top * f)} y2={y(top * f)} stroke={tokens.onForest} strokeOpacity={0.14} />
            <text x={PAD.l - 8} y={y(top * f) + 4} textAnchor="end" className="chart__tick">{format(top * f)}</text>
          </g>
        ))}
        {shown.map((l) => {
          let d = '';
          l.values.forEach((v, i) => { if (v != null) d += `${d && l.values[i - 1] != null ? 'L' : 'M'}${x(i).toFixed(1)},${y(v).toFixed(1)}`; });
          return <path key={l.id} d={d} fill="none" stroke={l.highlight ? tokens.spark : tokens.onForest}
            strokeOpacity={l.highlight ? 1 : 0.85} strokeWidth={l.highlight ? 2 : 1.4} strokeDasharray={l.dash} />;
        })}
        {ends.map((e) => (
          <text key={e.l.id} x={x(e.i) + 6} y={(e as { ly?: number }).ly! + 4}
            className={`chart__end${e.l.highlight ? ' chart__end--spark' : ''}`}>{e.l.label}</text>
        ))}
      </svg>
      </div>
    </figure>
  );
}
