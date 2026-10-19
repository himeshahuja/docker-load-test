# loadtest

A YAML-configurable HTTP traffic simulator written in Go, packaged as a
Docker image, with a Prometheus + Grafana (+ Alertmanager) monitoring stack.
Instead of hammering one URL, a single run drives any number of independent
**targets** (each at its own request rate) plus multi-step **flows**
(login → browse → checkout style user journeys), all concurrently —
modeling a realistic mix of real user traffic rather than one repeated
request.

See `CLAUDE.md` for an architecture/file-map overview if you're working on
the code itself, or `.claude/skills/loadtest-config/SKILL.md` for a
field-by-field config authoring reference.

## Usage

```
loadtest -config <path-to-yaml> [flags]   # scriptable: run a config directly
loadtest                                   # interactive: launch the TUI
```

| Flag              | Default | Description                                              |
|-------------------|---------|-----------------------------------------------------------|
| `-config`         | ``      | Path to the YAML simulation config. Omit to launch the interactive TUI instead |
| `-metrics-addr`   | ``      | Override the config's `metrics_addr`                       |
| `-nodes`          | ``      | Path to a `nodes.yaml` (see [Distributed mode](#distributed-mode)) — dispatches the config over SSH to these worker nodes instead of running locally |
| `-mode`           | ``      | Internal — set to `worker` by a coordinator; not a flag you pass yourself |

### Interactive TUI

Run `loadtest` with no `-config` flag to get an interactive wizard (built
with [`charmbracelet/huh`](https://github.com/charmbracelet/huh)) that lets
you either:

- **load an existing YAML config** by path, or
- **build a new config from scratch** — enter run duration/metrics address,
  then add one or more targets (name, URL, method, rate, concurrency,
  jitter) through a form, with the option to save the result to a YAML
  file for later editing.

The interactive builder only covers simple targets (the common case) —
flows, weighted URLs, response assertions, and Monte Carlo mode still
require hand-editing YAML (see below), but a TUI-built config can be saved
and extended by hand afterward. The YAML path remains the one to use for
scripting, CI, and anything using those advanced features.

## Config format

```yaml
duration: 0             # 0 or omit to run until Ctrl+C
metrics_addr: ":9090"   # omit to disable the Prometheus /metrics endpoint
timeout: 10s            # default per-request timeout, overridable per target/flow
insecure: false         # skip TLS certificate verification for everything

traffic_shaping:
  jitter: 0.15           # default +/-15% timing jitter so traffic isn't perfectly periodic

targets:
  - name: homepage
    url: https://example.com/
    method: GET
    rate: 20             # requests/sec
    concurrency: 10       # worker pool size for this target (default 10)
    expect_status: [200]   # non-2xx-or-listed response counts as a failure

  - name: search
    urls:                 # weighted URL rotation: one picked per request
      - {url: "https://example.com/search?q=go", weight: 3}
      - {url: "https://example.com/search?q=rust", weight: 1}
    rate: 50
    headers:
      Accept: "application/json"

  - name: upload
    url: https://example.com/upload
    method: POST
    rate: 1
    jitter: 0              # override the global default for this target
    body_file: payloads/upload.json

flows:
  - name: checkout-journey
    rate: 3                # new virtual users started per second
    concurrency: 20          # max concurrently in-flight users
    jitter: 0.3               # per-flow override of traffic_shaping.jitter
    steps:
      - name: login
        method: POST
        url: https://example.com/login
        body_file: payloads/login.json
        expect_status: [200]
        think_time: 100ms-400ms   # random pause before this request

      - name: browse
        urls:
          - {url: "https://example.com/search?q=go", weight: 3}
          - {url: "https://example.com/search?q=rust", weight: 1}
        think_time: 200ms-800ms

      - name: checkout
        method: POST
        url: https://example.com/checkout
        body_file: payloads/checkout.json
        think_time: 300ms-1s
```

Both `targets` and `flows` accept any number of entries — there's no
built-in limit, and they run fully concurrently with each other.

### Targets

Each target runs its own worker pool and pacer, hitting its request spec at
`rate` requests/sec (with `concurrency` workers). `name` defaults to
`target-<index>` and must be unique among targets; it's also the label used
in the final report and in Prometheus/Grafana.

### Flows

A flow is an ordered sequence of `steps`, run by virtual users: `rate` new
users are started per second (up to `concurrency` concurrently in flight),
and each user runs every step in order, sleeping a randomized `think_time`
before each one. Step results are reported and labeled as
`"<flow-name>.<step-name>"`. Flow steps don't currently thread response
data between each other — each step's request is static, defined entirely
in the config.

### Shared request fields (targets and flow steps)

| Field | Required | Notes |
|---|---|---|
| `url` | one of `url`/`urls` | single URL |
| `urls` | one of `url`/`urls` | `[{url, weight}]` — weighted random pick per request |
| `method` | no | defaults to `GET` |
| `headers` | no | map of header name → value |
| `body_file` | no | request body from a file — **no inline `body` string field**. A relative path resolves against the config file's own directory, so payloads live alongside their config (see `configs/payloads/`) |
| `expect_status` | no | list of acceptable status codes; anything else counts as a failure (`assertion_failed`), even a 2xx outside the list |

### Traffic shaping

`jitter` (0–1) randomizes the pacing interval by up to that fraction in
either direction, so requests/session-starts aren't perfectly periodic.
Set a default under top-level `traffic_shaping.jitter`; override per
target/flow with their own `jitter` field (`0` disables it for that one).

The main example config lives at `configs/simulation.example.yaml`; it's
used both as the documented reference and as what `docker-compose.yml`
runs for the monitoring demo below.

Only run this against systems you own or have explicit permission to test.

### Monte Carlo breaking-point estimation

A top-level `monte_carlo` section replaces the normal single steady run
with repeated-trial breaking-point estimation: the whole `targets`/`flows`
simulation is run repeatedly at each rate multiplier ("level"), and the
fraction of trials that breach a break threshold at each level is reported.

```yaml
monte_carlo:
  trials: 10                # runs per level
  trial_duration: 10s         # how long each individual trial runs
  levels: [1, 2, 4, 8, 16]      # rate/concurrency multipliers applied to every target/flow
  break_error_rate: 0.1          # a trial "breaks" if its combined error rate exceeds this
  break_p95_latency: 500ms        # ...or if its combined p95 latency exceeds this (optional)

targets:
  - name: homepage
    url: https://example.com/
    rate: 10           # at level=16, this becomes rate=160, concurrency=160
    concurrency: 10
```

Both `rate` and `concurrency` are scaled together by each level — scaling
rate alone would just plateau at however many workers/virtual users can be
in flight, rather than actually raising load. The final report shows, per
level, what fraction of trials broke, then brackets the estimated breaking
point between the highest level that passed every trial and the lowest
level that broke every trial. See `configs/monte-carlo.example.yaml` for a
runnable example (`loadtest -config configs/monte-carlo.example.yaml`).

## Build, run, test

```
go build -o loadtest ./cmd/loadtest
go vet ./...
gofmt -l .              # must print nothing
go test ./... -race
./loadtest -config configs/simulation.example.yaml
```

A GitHub Actions workflow (`.github/workflows/ci.yml`) runs the same
gofmt/vet/build/test steps on every push and PR to `main`.

## Docker

```
docker build -t loadtest .
docker run --rm -v $(pwd)/configs:/configs:ro loadtest -config /configs/simulation.example.yaml
```

## Metrics

Set `metrics_addr` in the config (or pass `-metrics-addr :9090` to override
it) to expose a Prometheus `/metrics` endpoint while the simulation runs.

| Metric                              | Type      | Description                                            |
|--------------------------------------|-----------|----------------------------------------------------------|
| `loadtest_requests_total`            | counter   | Labeled by `target` (or `"<flow>.<step>"`) and `outcome` (`success`, `error_status`, `error_transport`, `assertion_failed`) |
| `loadtest_request_duration_seconds`  | histogram | Per-request latency, labeled by `target`                |
| `loadtest_response_bytes_total`      | counter   | Total response bytes read, labeled by `target`           |
| `loadtest_concurrency`               | gauge     | Active worker count per target                            |
| `loadtest_flow_active_users`         | gauge     | Virtual users currently mid-flow, labeled by `flow`        |

## Distributed mode

A single machine's throughput ceiling is whatever one box's CPU/NIC can
push. Distributed mode spreads the same config across multiple worker
nodes over SSH, each generating its own share of the load, and merges
their results into one combined report — same output format as a
single-machine run.

```
loadtest -config configs/simulation.example.yaml -nodes nodes.yaml
```

`nodes.yaml`:

```yaml
nodes:
  - host: 10.0.0.5
    user: deploy
    key: ~/.ssh/id_ed25519      # unencrypted key file
  - host: 10.0.0.6
    user: deploy
    agent: true                  # or use ssh-agent instead (supports encrypted keys)
    remote_path: /usr/local/bin/loadtest   # default: "loadtest" (looked up on $PATH)
    known_hosts: ~/.ssh/known_hosts         # default: ~/.ssh/known_hosts
```

The coordinator splits the config's `rate`/`concurrency` evenly across the
listed nodes (an N-node run asks each node for 1/N of the load), SSHes into
each one, and runs it there as `<remote_path> -mode=worker`.

Prerequisites:
- **Host key trust**: nodes must already be in your `known_hosts` (run
  `ssh-keyscan -H <host> >> ~/.ssh/known_hosts` first) — there's no
  insecure "skip verification" option.
- **Auth**: `agent: true` uses `ssh-agent` (via `$SSH_AUTH_SOCK`) and
  supports passphrase-protected keys; a `key:` path must be an unencrypted
  private key.
- **Matching OS/arch**: the coordinator checks each node's `uname -sm`
  against its own `runtime.GOOS`/`GOARCH` before uploading anything, and
  refuses to proceed on a mismatch rather than uploading a binary that
  can't execute. If a node doesn't already have a matching `loadtest`
  binary at `remote_path`, the coordinator uploads its own binary (hashed
  with sha256 to skip re-uploading when it's already current).
- **Metrics**: each node's own `metrics_addr` binds locally on that node —
  add one Prometheus `static_configs` target per node's `host:port` to
  scrape all of them (see `monitoring/prometheus/prometheus.yml`).

Not supported yet: `monte_carlo` configs with `-nodes` (the two modes don't
compose yet — using both returns an error), and shutdown over SSH is
best-effort-graceful (a few seconds' grace period on Ctrl+C), not the fully
cooperative shutdown single-machine mode gets, since SSH-protocol signal
delivery isn't reliably honored by every `sshd`.

## Monitoring stack (Grafana + Prometheus + Alertmanager)

`docker-compose.yml` wires up the simulator, Prometheus (with alerting
rules), Alertmanager, and a provisioned Grafana dashboard so you can watch
a mixed-traffic run live, broken down per target and per flow:

```
docker-compose up --build
```

- Grafana: http://localhost:3000 (anonymous viewer access enabled; login `admin`/`admin` to edit)
- Prometheus: http://localhost:9091
- Alertmanager: http://localhost:9093
- Raw metrics: http://localhost:9090/metrics

By default the stack runs `configs/simulation.example.yaml` against a
bundled local `nginx` container, so `docker-compose up` works standalone as
a demo (expect some 404s/501s from targets like `/search`, `/login`,
`/checkout` that a bare nginx doesn't serve — that's just exercising the
error-outcome metrics and alert rules). Edit the target URLs inside
`configs/simulation.example.yaml` to point the stack at your own service
instead.

The provisioned dashboard (`monitoring/grafana/dashboards/loadtest.json`)
has three rows:
- **per-target**: requests/sec, error rate, p95 latency, active workers, response throughput, total requests
- **all traffic combined**: aggregate requests/sec, error rate, and p95 latency across everything
- **flows**: active virtual users per flow, and per-step error rate/latency

### Alerting

`monitoring/prometheus/alerts.yml` defines two rules, evaluated per target
(which covers flow steps too, via their `"<flow>.<step>"` label):
`LoadtestHighErrorRate` (>10% for 30s) and `LoadtestHighP95Latency` (>1s for
30s). They fire into the bundled Alertmanager
(`monitoring/alertmanager/alertmanager.yml`), which currently routes
everything to a no-op `null` receiver — swap that for a real receiver
(Slack/email/PagerDuty/webhook) to actually get notified.
