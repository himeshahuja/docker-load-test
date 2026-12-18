import type { ServerModel } from './engine';
import login from '../../configs/payloads/login.json?raw';
import checkout from '../../configs/payloads/checkout.json?raw';
import upload from '../../configs/payloads/upload.json?raw';

// The page's starting configs. They are the repo's own examples
// (configs/simulation.example.yaml and configs/monte-carlo.example.yaml),
// shortened to fit a browser tab, pointed at the simulated server, and
// without metrics_addr (the page gathers the registry itself).

/** The payload files the configs can name in body_file, from configs/payloads/. */
export const FILES: Record<string, string> = {
  'payloads/login.json': login,
  'payloads/checkout.json': checkout,
  'payloads/upload.json': upload,
};

export interface Preset {
  id: string;
  name: string;
  blurb: string;
  yaml: string;
  server: ServerModel;
}

export const PRESETS: Preset[] = [
  {
    id: 'mix',
    name: 'Traffic mix',
    blurb: 'Three targets and a login → browse → checkout flow, all at once, for 20 s.',
    server: { workers: 12, queue: 48, serviceMs: 25, failure: 0.005 },
    yaml: `duration: 20s
timeout: 2s

traffic_shaping:
  jitter: 0.15

targets:
  - name: homepage
    url: http://shop.test/
    rate: 20
    concurrency: 10
    expect_status: [200]

  - name: search
    urls:
      - {url: "http://shop.test/search?q=go", weight: 3}
      - {url: "http://shop.test/search?q=rust", weight: 1}
    rate: 30

  - name: upload
    url: http://shop.test/upload
    method: POST
    rate: 1
    jitter: 0
    body_file: payloads/upload.json

flows:
  - name: checkout
    rate: 3
    concurrency: 20
    jitter: 0.3
    steps:
      - name: login
        method: POST
        url: http://shop.test/login
        body_file: payloads/login.json
        expect_status: [200]
        think_time: 100ms-400ms
      - name: browse
        url: http://shop.test/search?q=go
        think_time: 200ms-800ms
      - name: pay
        method: POST
        url: http://shop.test/checkout
        body_file: payloads/checkout.json
        think_time: 300ms-1s
`,
  },
  {
    id: 'break',
    name: 'Breaking point',
    blurb: 'Monte Carlo: 3 trials at each of 1×, 2×, 4×, 8× and 16× the load, about 45 s.',
    server: { workers: 6, queue: 24, serviceMs: 40, failure: 0.002 },
    yaml: `timeout: 2s

monte_carlo:
  trials: 3
  trial_duration: 3s
  levels: [1, 2, 4, 8, 16]
  break_error_rate: 0.05
  break_p95_latency: 250ms

targets:
  - name: homepage
    url: http://shop.test/
    rate: 8
    concurrency: 4
  - name: search
    url: http://shop.test/search?q=go
    rate: 4
    concurrency: 2
`,
  },
  {
    id: 'overload',
    name: 'Overload',
    blurb: 'More traffic than the server can serve: watch the queue fill, latency climb, then 503s.',
    server: { workers: 4, queue: 16, serviceMs: 30, failure: 0 },
    yaml: `duration: 20s
timeout: 1s

targets:
  - name: homepage
    url: http://shop.test/
    rate: 90
    concurrency: 40
    expect_status: [200]
  - name: search
    url: http://shop.test/search?q=go
    rate: 40
    concurrency: 20
`,
  },
];
