import { useEffect, useRef, useState } from 'react';
import { Button } from './design';
import { type Engine as EngineApi, type Sample, type ServerModel, loadEngine } from './engine';
import { type Point, WINDOW_S, gauges, parseLevels, pointAt, windowOf } from './metrics';
import { FILES, PRESETS } from './presets';
import { type Line, LineChart } from './components/LineChart';
import { Levels } from './components/Levels';

const TICK_MS = 500;
/** Points kept on the charts: 60 s at two a second. */
const SPAN = 120;

type Engine = { state: 'loading'; progress: number } | { state: 'ready' } | { state: 'error'; message: string };

const SLIDERS: { key: keyof ServerModel; label: string; min: number; max: number; step: number; show: (v: number) => string }[] = [
  { key: 'workers', label: 'Workers', min: 1, max: 32, step: 1, show: (v) => `${v}` },
  { key: 'serviceMs', label: 'Service time', min: 5, max: 200, step: 5, show: (v) => `${v} ms` },
  { key: 'queue', label: 'Queue', min: 0, max: 200, step: 4, show: (v) => `${v}` },
  { key: 'failure', label: 'Failures', min: 0, max: 0.1, step: 0.005, show: (v) => `${(v * 100).toFixed(1)}%` },
];

const levelsIn = (yaml: string) => {
  const m = /^\s*levels:\s*\[([^\]]*)\]/m.exec(yaml);
  return m ? m[1].split(',').map(Number).filter((n) => n > 0) : [];
};
const isMonteCarlo = (yaml: string) => /^monte_carlo:/m.test(yaml);

export default function App() {
  const [presetId, setPresetId] = useState(PRESETS[0].id);
  const preset = PRESETS.find((p) => p.id === presetId)!;
  const [yaml, setYaml] = useState(preset.yaml);
  const [server, setServer] = useState<ServerModel>(preset.server);
  const [engine, setEngine] = useState<Engine>({ state: 'loading', progress: 0 });
  const [running, setRunning] = useState(false);
  const [output, setOutput] = useState('');
  const [history, setHistory] = useState<Record<string, Point>[]>([]);
  const [users, setUsers] = useState<Record<string, number>>({});
  const api = useRef<EngineApi | null>(null);
  const samples = useRef<Sample[]>([]);
  const timer = useRef<ReturnType<typeof setInterval> | null>(null);
  const outRef = useRef<HTMLPreElement>(null);

  useEffect(() => {
    loadEngine((progress) => setEngine({ state: 'loading', progress }))
      .then((a) => { api.current = a; setEngine({ state: 'ready' }); })
      .catch((e: Error) => setEngine({ state: 'error', message: e.message }));
    return () => { if (timer.current) clearInterval(timer.current); };
  }, []);

  useEffect(() => { outRef.current?.scrollTo({ top: outRef.current.scrollHeight }); }, [output]);

  const pick = (id: string) => {
    if (running) return;
    const p = PRESETS.find((x) => x.id === id)!;
    setPresetId(id);
    setYaml(p.yaml);
    setServer(p.server);
  };

  // One sample in flight at a time: if the engine is slow to answer, skip a tick.
  const asking = useRef(false);
  const tick = async () => {
    const a = api.current;
    if (!a || asking.current) return;
    asking.current = true;
    const s = await a.gather().finally(() => { asking.current = false; });
    samples.current.push(s);
    const w = windowOf(samples.current);
    if (w) setHistory((h) => [...h, pointAt(...w)].slice(-SPAN));
    setUsers(gauges(s, 'loadtest_flow_active_users', 'flow'));
  };

  const run = async () => {
    const a = api.current;
    if (!a || running) return;
    samples.current = [];
    setHistory([]);
    setUsers({});
    let text = '';
    setOutput('');
    setRunning(true);
    const err = await a.start(yaml, server, FILES,
      (chunk) => { text += chunk; setOutput(text); },
      () => {
        if (timer.current) clearInterval(timer.current);
        timer.current = null;
        void tick();
        setRunning(false);
      });
    if (err) { setOutput(`Error: ${err}\n`); setRunning(false); return; }
    void tick();
    timer.current = setInterval(() => void tick(), TICK_MS);
  };

  const stop = () => api.current?.stop();

  const now = history[history.length - 1];
  const ids = now ? Object.keys(now).filter((k) => k !== 'all' && !k.includes('.')).sort((a, b) => (a.startsWith('flow:') ? 1 : 0) - (b.startsWith('flow:') ? 1 : 0) || a.localeCompare(b)) : [];
  const name = (id: string) => (id.startsWith('flow:') ? `${id.slice(5)} flow` : id);
  const lines = (f: (p: Point) => number | null, withAll: boolean): Line[] => [
    ...(withAll ? [{ id: 'all', label: 'all', highlight: true, values: history.map((p) => (p.all ? f(p.all) : null)) }] : []),
    ...ids.map((id) => ({ id, label: name(id), values: history.map((p) => (p[id] ? f(p[id]) : null)) })),
  ];
  const mc = isMonteCarlo(yaml);
  const levels = parseLevels(output);
  const activeUsers = Object.values(users).reduce((a, b) => a + b, 0);
  const ready = engine.state === 'ready';

  return (
    // Paper grain is a small tiled image (styles.css), not a live filter: phones
    // would repaint a full-screen filter on every scroll and every chart update.
    <div className="paper">
      <header className="intro">
        <div className="label"><span className="label__mark" />Go · WebAssembly</div>
        <h1>Docker Load Test</h1>
        <p>
          A Go load tester: targets at their own rates, multi-step user flows, Prometheus metrics, and a Monte Carlo
          search for the load that breaks a server. Here the real engine runs in your browser, compiled to
          WebAssembly, against a simulated server whose size you set.
        </p>
      </header>

      <main className="layout">
        <aside className="controls card">
          <div className="presets" role="tablist" aria-label="Scenario">
            {PRESETS.map((p) => (
              <button key={p.id} type="button" role="tab" aria-selected={p.id === presetId}
                className={`preset${p.id === presetId ? ' preset--on' : ''}`} onClick={() => pick(p.id)} disabled={running}>
                {p.name}
              </button>
            ))}
          </div>
          <p className="blurb">{preset.blurb}</p>

          <fieldset className="server" disabled={running}>
            <legend className="label">Simulated server</legend>
            {SLIDERS.map((s) => (
              <label key={s.key} className="slider">
                <span className="slider__name">{s.label}</span>
                <span className="slider__value">{s.show(server[s.key])}</span>
                <input type="range" min={s.min} max={s.max} step={s.step} value={server[s.key]}
                  onChange={(e) => setServer({ ...server, [s.key]: +e.target.value })} />
              </label>
            ))}
            <p className="note">Search costs 1.5× a plain GET, login 2×, checkout 3×, upload 4×. A full queue answers 503.</p>
          </fieldset>

          {running
            ? <Button type="button" variant="secondary" onClick={stop} disabled={mc}>{mc ? 'Running all levels…' : 'Stop'}</Button>
            : <Button type="button" onClick={run} disabled={!ready}>
                {engine.state === 'loading' ? `Loading engine ${Math.round(engine.progress * 100)}%` : engine.state === 'error' ? 'Engine failed to load' : 'Run'}
              </Button>}
          {engine.state === 'error' && <p className="note">{engine.message}</p>}
        </aside>

        <section className="dash" aria-label="Dashboard">
          <div className="stats">
            <div className="stat"><span className="stat__value">{now?.all ? now.all.rps.toFixed(1) : '—'}</span><span className="stat__label">requests/s</span></div>
            <div className="stat"><span className="stat__value">{now?.all ? `${now.all.errorPct.toFixed(1)}%` : '—'}</span><span className="stat__label">errors</span></div>
            <div className="stat"><span className="stat__value">{now?.all?.p95 != null ? `${now.all.p95.toFixed(0)} ms` : '—'}</span><span className="stat__label">p95 latency</span></div>
            <div className="stat"><span className="stat__value">{Object.keys(users).length ? activeUsers : '—'}</span><span className="stat__label">users mid-flow</span></div>
          </div>
          {mc && <Levels levels={levels} planned={levelsIn(yaml)} />}
          <div className="charts">
            <LineChart title="Requests/s" unit="by target" span={SPAN} lines={lines((p) => p.rps, true)} />
            <LineChart title="p95 latency" unit="ms" span={SPAN} lines={lines((p) => p.p95, false)} />
            <LineChart title="Error rate" unit="%" span={SPAN} lines={lines((p) => p.errorPct, false)} />
          </div>
          <p className="dash__note">
            The panels of the project's Grafana dashboard, worked out the same way from the engine's own Prometheus
            registry: rates and histogram p95 over the last {WINDOW_S} s, sampled twice a second.
          </p>
        </section>

        <div className="bottom">
        <section className="config">
          <div className="label">Config · YAML</div>
          <textarea wrap="off" value={yaml} onChange={(e) => setYaml(e.target.value)} spellCheck={false} disabled={running}
            aria-label="Config YAML" />
          <p className="note">The same schema as <code>-config</code>. Body files available: {Object.keys(FILES).join(', ')}.</p>
        </section>

        <section className="output">
          <div className="label label--on-forest"><span className="label__mark" />Program output</div>
          <pre ref={outRef}>{output || (ready ? 'The engine prints its plan here, then its report.' : 'Loading the engine…')}</pre>
        </section>
        </div>
      </main>

      <footer className="foot">
        <a href="https://github.com/himeshahuja/docker-load-test">Source on GitHub</a>
        <span>Outside the browser: Docker, real HTTP, Prometheus and Grafana, and distributed runs over SSH.</span>
      </footer>
    </div>
  );
}
