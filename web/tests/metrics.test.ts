import { describe, expect, it } from 'vitest';
import type { Sample } from '../src/engine';
import { parseLevels, pointAt, quantile, windowOf } from '../src/metrics';

const req = (target: string, outcome: string, value: number) =>
  ({ name: 'loadtest_requests_total', labels: { target, outcome }, value });
const hist = (target: string, buckets: [number, number][], count: number) =>
  ({ name: 'loadtest_request_duration_seconds', labels: { target }, value: 0, buckets, count, sum: 0 });

describe('histogram_quantile', () => {
  it('interpolates inside the bucket the rank falls in', () => {
    // 100 requests: 50 under 10 ms, 90 under 50 ms, all under 100 ms.
    const b: [number, number][] = [[0.01, 50], [0.05, 90], [0.1, 100], [Infinity, 100]];
    expect(quantile(0.5, b)).toBeCloseTo(10);
    // Rank 95 is halfway from 90 to 100 in the 50-100 ms bucket.
    expect(quantile(0.95, b)).toBeCloseTo(75);
  });

  it('answers the highest finite bound when the rank is in +Inf, and null with no requests', () => {
    expect(quantile(0.95, [[0.01, 1], [10, 2], [Infinity, 100]])).toBe(10_000);
    expect(quantile(0.95, [[0.01, 0], [Infinity, 0]])).toBeNull();
  });
});

describe('rates over a window', () => {
  const then: Sample = { t: 1, series: [req('home', 'success', 10), req('shop.pay', 'success', 2), hist('home', [[0.01, 5], [0.1, 10]], 10)] };
  const now: Sample = {
    t: 3,
    series: [req('home', 'success', 50), req('home', 'error_status', 10), req('shop.pay', 'success', 6), req('shop.pay', 'assertion_failed', 2),
      hist('home', [[0.01, 25], [0.1, 70]], 70)],
  };

  it('gives requests per second and the error share, per target, per flow and in all', () => {
    const p = pointAt(then, now);
    expect(p.home.rps).toBe(25); // (40 + 10) / 2 s
    expect(p.home.errorPct).toBe(20);
    expect(p['shop.pay'].rps).toBe(3);
    expect(p['flow:shop'].errorPct).toBeCloseTo((100 * 2) / 6);
    expect(p.all.rps).toBe(28);
  });

  it('takes p95 from the change in the buckets, not their totals', () => {
    // In the window: 20 under 10 ms, 60 under 100 ms, 60 in all. Rank 57 → 10 + 90 * (57 - 20) / 40 ms.
    expect(pointAt(then, now).home.p95).toBeCloseTo(10 + (90 * 37) / 40);
  });

  it('picks the oldest sample inside the window', () => {
    const s = [0, 1, 2, 3, 4, 5, 6, 7].map((t) => ({ t, series: [] }));
    expect(windowOf(s, 5)!.map((x) => x.t)).toEqual([2, 7]);
    expect(windowOf(s.slice(0, 1))).toBeNull();
  });
});

describe('Monte Carlo report', () => {
  it('reads the level lines the engine prints', () => {
    const out = `[level=1.00x] broke 0/3 trials (0%) — last trial: error_rate=0.0% p95=105ms
[level=16.00x] broke 3/3 trials (100%) — last trial: error_rate=30.1% p95=260ms`;
    expect(parseLevels(out)).toEqual([
      { level: 1, broke: 0, trials: 3, errorPct: 0, p95: '105ms' },
      { level: 16, broke: 3, trials: 3, errorPct: 30.1, p95: '260ms' },
    ]);
  });
});
