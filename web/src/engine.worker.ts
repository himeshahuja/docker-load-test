// Runs the Go engine (public/loadtest.wasm) in a worker, so its scheduler,
// timers and the compile of a 20 MB module never hold up the page. The page
// talks to it only through messages; see engine.ts.
import type { ToEngine, FromEngine } from './engine';

interface Api {
  start(yaml: string, server: unknown, files: Record<string, string>): string;
  stop(): void;
  gather(): string;
}

declare const __WASM_BYTES__: number;
const g = globalThis as unknown as {
  Go: new () => { importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> };
  fs: { writeSync(fd: number, buf: Uint8Array): number };
  loadtest?: Api;
  loadtestReady?: () => void;
  loadtestDone?: (err: string) => void;
};

const post = (m: FromEngine) => postMessage(m);

// The engine prints the way the CLI does. Its output is sent on in batches,
// at most ten times a second, so a chatty run doesn't flood the page.
let pending = '';
let flushTimer: ReturnType<typeof setTimeout> | null = null;
const flush = () => {
  flushTimer = null;
  if (pending) { post({ type: 'out', text: pending }); pending = ''; }
};

async function load(base: string): Promise<Api> {
  await import(/* @vite-ignore */ `${base}wasm_exec.js`);
  const decoder = new TextDecoder();
  g.fs.writeSync = (_fd, buf) => {
    pending += decoder.decode(buf);
    flushTimer ??= setTimeout(flush, 100);
    return buf.length;
  };

  const res = await fetch(`${base}loadtest.wasm`);
  if (!res.ok || !res.body) throw new Error(`Could not load the engine (${res.status})`);
  // Count the bytes as they arrive while the browser compiles them. Content-Length
  // may be the compressed size, so use the size the build recorded.
  let got = 0, last = 0;
  const counted = res.body.pipeThrough(new TransformStream<Uint8Array, Uint8Array>({
    transform(chunk, ctl) {
      got += chunk.length;
      const f = Math.min(0.99, got / Math.max(__WASM_BYTES__, got));
      if (f - last > 0.01) { last = f; post({ type: 'progress', f }); }
      ctl.enqueue(chunk);
    },
  }));
  const go = new g.Go();
  const wasm = new Response(counted, { headers: { 'Content-Type': 'application/wasm' } });
  const { instance } = await WebAssembly.instantiateStreaming(wasm, go.importObject);
  const ready = new Promise<void>((r) => { g.loadtestReady = r; });
  g.loadtestDone = (err) => { flush(); post({ type: 'done', err }); };
  void go.run(instance);
  await ready;
  return g.loadtest!;
}

let api: Promise<Api> | null = null;

onmessage = async (e: MessageEvent<ToEngine>) => {
  const m = e.data;
  try {
    if (m.type === 'load') {
      api ??= load(m.base);
      await api;
      post({ type: 'ready' });
      return;
    }
    const a = await api!;
    if (m.type === 'start') post({ type: 'started', err: a.start(m.yaml, m.server, m.files) });
    else if (m.type === 'stop') a.stop();
    else if (m.type === 'gather') post({ type: 'sample', id: m.id, json: a.gather() });
  } catch (err) {
    post({ type: 'error', message: (err as Error).message });
  }
};
