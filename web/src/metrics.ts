import type { Sample, Series } from './engine';

// The Grafana dashboard's queries (monitoring/grafana/dashboards/loadtest.json),
// worked out in the page from samples of the engine's Prometheus registry:
//
//   rate(x[w])                rise of a counter over the window, per second
//   histogram_quantile(0.95)  the bucket the 95th percentile falls in, then
//                             linear interpolation inside it, as Prometheus does
//
// Outcomes that count as errors, as on the dashboard: error_status,
// error_transport and assertion_failed.

export const WINDOW_S = 5;
const isError = (outcome: string) => outcome.startsWith('error') || outcome === 'assertion_failed';

/** The newest sample, and the oldest one still inside the window before it. */
export function windowOf(samples: Sample[], window = WINDOW_S): [Sample, Sample] | null {
  if (samples.length < 2) return null;
  const now = samples[samples.length - 1];
  let then = samples[0];
  for (const s of samples) if (now.t - s.t <= window) { then = s; break; }
  return then === now ? null : [then, now];
}

const key = (s: Series) => `${s.name}|${Object.entries(s.labels).sort().map((e) => e.join('=')).join(',')}`;

function index(sample: Sample) {
  const m = new Map<string, Series>();
  for (const s of sample.series) m.set(key(s), s);
  return m;
}

export interface Point {
  /** Requests per second, all outcomes. */
  rps: number;
  /** Percent of requests that were errors. */
  errorPct: number;
  /** 95th percentile latency in ms, or null with no requests in the window. */
  p95: number | null;
}

// Each series counts toward its own target, toward "all", and a flow step
// ("<flow>.<step>") also toward "flow:<flow>".
const groups = (target: string) => {
  const dot = target.indexOf('.');
  return dot > 0 ? [target, 'all', `flow:${target.slice(0, dot)}`] : [target, 'all'];
};

/** Per target and flow step, per flow ("flow:<name>"), and "all" for all traffic together. */
export function pointAt(then: Sample, now: Sample): Record<string, Point> {
  const before = index(then);
  const dt = Math.max(now.t - then.t, 1e-9);
  const reqs: Record<string, { all: number; err: number }> = {};
  const buckets: Record<string, Map<number, number>> = {};
  const add = (target: string, f: (r: { all: number; err: number }) => void) => {
    for (const t of groups(target)) f((reqs[t] ??= { all: 0, err: 0 }));
  };
  for (const s of now.series) {
    const prev = before.get(key(s));
    if (s.name === 'loadtest_requests_total') {
      const d = Math.max(0, s.value - (prev?.value ?? 0));
      add(s.labels.target, (r) => { r.all += d; if (isError(s.labels.outcome)) r.err += d; });
    } else if (s.name === 'loadtest_request_duration_seconds' && s.buckets) {
      const old = new Map(prev?.buckets ?? []);
      for (const t of groups(s.labels.target)) {
        const b = (buckets[t] ??= new Map());
        for (const [le, c] of s.buckets) b.set(le, (b.get(le) ?? 0) + c - (old.get(le) ?? 0));
      }
      // The +Inf bucket is the request count itself.
      for (const t of groups(s.labels.target)) {
        const b = buckets[t];
        b.set(Infinity, (b.get(Infinity) ?? 0) + (s.count ?? 0) - (prev?.count ?? 0));
      }
    }
  }
  const out: Record<string, Point> = {};
  for (const [t, r] of Object.entries(reqs)) {
    out[t] = {
      rps: r.all / dt,
      errorPct: r.all > 0 ? (100 * r.err) / r.all : 0,
      p95: buckets[t] ? quantile(0.95, [...buckets[t]].sort((a, b) => a[0] - b[0])) : null,
    };
  }
  return out;
}

/**
 * Prometheus's histogram_quantile on cumulative buckets [upper bound in s, count].
 * Returns ms. Inside the +Inf bucket it answers the highest finite bound, as Prometheus does.
 */
export function quantile(q: number, buckets: [number, number][]): number | null {
  if (!buckets.length) return null;
  const total = buckets[buckets.length - 1][1];
  if (total <= 0) return null;
  const rank = q * total;
  let lower = 0, below = 0;
  for (const [le, count] of buckets) {
    if (count >= rank) {
      if (le === Infinity) return lower * 1000;
      return (lower + ((le - lower) * (rank - below)) / Math.max(count - below, 1e-9)) * 1000;
    }
    lower = le;
    below = count;
  }
  return lower * 1000;
}

/** Gauges by one label, such as active virtual users by flow. */
export function gauges(sample: Sample, name: string, label: string): Record<string, number> {
  const out: Record<string, number> = {};
  for (const s of sample.series) if (s.name === name) out[s.labels[label]] = s.value;
  return out;
}

/** One line of the Monte Carlo report: "[level=4.00x] broke 1/3 trials (33%) — last trial: error_rate=2.1% p95=79ms". */
export interface Level { level: number; broke: number; trials: number; errorPct: number; p95: string }

export function parseLevels(output: string): Level[] {
  const re = /\[level=([\d.]+)x\] broke (\d+)\/(\d+) trials \(\d+%\) — last trial: error_rate=([\d.]+)% p95=(\S+)/g;
  return [...output.matchAll(re)].map((m) => ({ level: +m[1], broke: +m[2], trials: +m[3], errorPct: +m[4], p95: m[5] }));
}
