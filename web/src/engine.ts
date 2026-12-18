// The page's side of the Go engine. The engine itself runs in a worker
// (engine.worker.ts), so nothing it does can block scrolling or taps.

export interface ServerModel {
  /** Requests the server works on at once. */
  workers: number;
  /** Requests that may wait for a worker; any more get 503 at once. */
  queue: number;
  /** Mean service time of a plain GET, in ms (search 1.5x, login 2x, checkout 3x, upload 4x). */
  serviceMs: number;
  /** Fraction of served requests that fail with 500. */
  failure: number;
}

export interface Sample { t: number; series: Series[] }
export interface Series {
  name: string;
  labels: Record<string, string>;
  value: number;
  count?: number;
  sum?: number;
  buckets?: [number, number][];
}

export type ToEngine =
  | { type: 'load'; base: string }
  | { type: 'start'; yaml: string; server: ServerModel; files: Record<string, string> }
  | { type: 'stop' }
  | { type: 'gather'; id: number };

export type FromEngine =
  | { type: 'progress'; f: number }
  | { type: 'ready' }
  | { type: 'error'; message: string }
  | { type: 'out'; text: string }
  | { type: 'started'; err: string }
  | { type: 'done'; err: string }
  | { type: 'sample'; id: number; json: string };

export interface Engine {
  /** Starts a run. Resolves to an error message, or "" once it is running. */
  start(yaml: string, server: ServerModel, files: Record<string, string>, out: (text: string) => void, done: () => void): Promise<string>;
  stop(): void;
  /** The engine's Prometheus registry right now. */
  gather(): Promise<Sample>;
}

let loading: Promise<Engine> | null = null;

/** Starts the worker and loads the engine once; `progress` gets the fraction downloaded. */
export function loadEngine(progress: (f: number) => void): Promise<Engine> {
  loading ??= new Promise<Engine>((resolve, reject) => {
    const worker = new Worker(new URL('./engine.worker.ts', import.meta.url), { type: 'module' });
    let out: (text: string) => void = () => {};
    let done: () => void = () => {};
    let started: ((err: string) => void) | null = null;
    const samples = new Map<number, (s: Sample) => void>();
    let next = 0;
    const send = (m: ToEngine) => worker.postMessage(m);

    const engine: Engine = {
      start(yaml, server, files, o, d) {
        out = o;
        done = d;
        return new Promise((r) => { started = r; send({ type: 'start', yaml, server, files }); });
      },
      stop: () => send({ type: 'stop' }),
      gather() {
        const id = next++;
        return new Promise((r) => { samples.set(id, r); send({ type: 'gather', id }); });
      },
    };

    worker.onmessage = (e: MessageEvent<FromEngine>) => {
      const m = e.data;
      switch (m.type) {
        case 'progress': progress(m.f); break;
        case 'ready': progress(1); resolve(engine); break;
        case 'error': if (started) { started(m.message); started = null; } else reject(new Error(m.message)); break;
        case 'out': out(m.text); break;
        case 'started': started?.(m.err); started = null; break;
        case 'done': done(); break;
        case 'sample': samples.get(m.id)?.(JSON.parse(m.json)); samples.delete(m.id); break;
      }
    };
    worker.onerror = (e) => reject(new Error(e.message || 'The engine could not start'));
    send({ type: 'load', base: new URL(import.meta.env.BASE_URL, location.href).href });
  });
  return loading;
}
