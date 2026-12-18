// Loads the Go engine (public/loadtest.wasm, built from ../cmd/loadtest) and
// talks to it. The engine prints to stdout exactly as the CLI does; Go's
// loader sends that through globalThis.fs.writeSync, which is caught here.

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

interface Api {
  start(yaml: string, server: ServerModel, files: Record<string, string>): string;
  stop(): void;
  gather(): string;
}

declare const __WASM_BYTES__: number;

declare global {
  // eslint-disable-next-line no-var
  var Go: new () => { importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> };
  // eslint-disable-next-line no-var
  var loadtest: Api | undefined;
  // eslint-disable-next-line no-var
  var loadtestReady: (() => void) | undefined;
  // eslint-disable-next-line no-var
  var loadtestDone: ((err: string) => void) | undefined;
}

let loading: Promise<Api> | null = null;
let onOutput: (text: string) => void = () => {};
let onDone: () => void = () => {};

function script(src: string) {
  return new Promise<void>((resolve, reject) => {
    const s = document.createElement('script');
    s.src = src;
    s.onload = () => resolve();
    s.onerror = () => reject(new Error(`Could not load ${src}`));
    document.head.appendChild(s);
  });
}

/** Loads the engine once; `progress` gets the fraction of the download so far. */
export function loadEngine(progress: (f: number) => void): Promise<Api> {
  loading ??= (async () => {
    const base = import.meta.env.BASE_URL;
    await script(`${base}wasm_exec.js`);
    const decoder = new TextDecoder();
    const fs = (globalThis as unknown as { fs: { writeSync(fd: number, buf: Uint8Array): number } }).fs;
    fs.writeSync = (_fd, buf) => { onOutput(decoder.decode(buf)); return buf.length; };

    const res = await fetch(`${base}loadtest.wasm`);
    if (!res.ok || !res.body) throw new Error(`Could not load the engine (${res.status})`);
    // Content-Length may be the compressed size, so use the size the build recorded.
    const total = __WASM_BYTES__;
    const reader = res.body.getReader();
    const chunks: Uint8Array[] = [];
    let got = 0;
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      chunks.push(value);
      got += value.length;
      progress(Math.min(0.99, got / Math.max(total, got)));
    }
    const bytes = new Uint8Array(got);
    let at = 0;
    for (const c of chunks) { bytes.set(c, at); at += c.length; }

    const go = new globalThis.Go();
    const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
    const ready = new Promise<void>((r) => { globalThis.loadtestReady = r; });
    globalThis.loadtestDone = () => onDone();
    void go.run(instance);
    await ready;
    progress(1);
    return globalThis.loadtest!;
  })();
  return loading;
}

/** Starts a run. Returns an error message, or "" once it is running. */
export function startRun(api: Api, yaml: string, server: ServerModel, files: Record<string, string>,
  out: (text: string) => void, done: () => void): string {
  onOutput = out;
  onDone = done;
  return api.start(yaml, server, files);
}

export const gather = (api: Api): Sample => JSON.parse(api.gather());
