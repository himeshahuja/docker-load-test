# loadtest

A YAML-configurable HTTP traffic simulator written in Go, packaged as a
Docker image. Instead of hammering one URL, a single run drives any number
of independent target endpoints concurrently, each at its own request
rate — modeling a realistic mix of real user traffic (a hot homepage GET, a
lighter search endpoint, a rare login POST, ...) rather than a single
repeated request.

## Usage

```
loadtest -config <path-to-yaml> [flags]
```

| Flag              | Default | Description                                              |
|-------------------|---------|-----------------------------------------------------------|
| `-config`         | (required) | Path to the YAML simulation config                    |
| `-metrics-addr`   | ``      | Override the config's `metrics_addr`                       |

## Config format

```yaml
duration: 0             # 0 or omit to run until Ctrl+C
metrics_addr: ":9090"   # omit to disable the Prometheus /metrics endpoint
timeout: 10s            # default per-request timeout, overridable per target
insecure: false         # skip TLS certificate verification for all targets

targets:
  - name: homepage
    url: https://example.com/
    method: GET
    rate: 20            # requests/sec
    concurrency: 10      # worker pool size for this target (default 10)

  - name: search
    url: https://example.com/search?q=go
    method: GET
    rate: 50
    headers:
      Accept: "application/json"

  - name: login
    url: https://example.com/login
    method: POST
    rate: 2
    timeout: 5s
    headers:
      Content-Type: "application/json"
    body_file: payloads/login.json

  - name: upload
    url: https://example.com/upload
    method: POST
    rate: 1
    body_file: payloads/upload.json
```

`targets` accepts any number of entries — there's no built-in limit. Each
target runs its own rate limiter and worker pool, all in parallel, for the
duration of the run. `name` is optional (defaults to `target-<index>`) but
required to be unique if set; it's also the label used to break results
down in the final report and in Prometheus/Grafana.

Request bodies must come from a file via `body_file` — there's no inline
`body` string field. A relative `body_file` path resolves against the
config file's own directory, so payloads live alongside their config (see
`configs/payloads/`).

The one example config lives at `configs/simulation.example.yaml`; it's
used both as the documented reference and as what `docker-compose.yml`
runs for the monitoring demo below.

Only run this against systems you own or have explicit permission to test.

## Build & run locally

```
go build -o loadtest ./cmd/loadtest
./loadtest -config configs/simulation.example.yaml
```

## Docker

```
docker build -t loadtest .
docker run --rm -v $(pwd)/configs:/configs:ro loadtest -config /configs/simulation.example.yaml
```

## Metrics

Set `metrics_addr` in the config (or pass `-metrics-addr :9090` to override
it) to expose a Prometheus `/metrics` endpoint while the simulation runs.

Exposed metrics, all labeled by `target`:

| Metric                              | Type      | Description                                            |
|--------------------------------------|-----------|----------------------------------------------------------|
| `loadtest_requests_total`            | counter   | Labeled by `target` and `outcome` (`success`, `error_status`, `error_transport`) |
| `loadtest_request_duration_seconds`  | histogram | Per-request latency, labeled by `target`                |
| `loadtest_response_bytes_total`      | counter   | Total response bytes read, labeled by `target`           |
| `loadtest_concurrency`               | gauge     | Active worker count per target                            |

## Monitoring stack (Grafana + Prometheus)

`docker-compose.yml` wires up the simulator, Prometheus, and a provisioned
Grafana dashboard so you can watch a mixed-traffic run live, broken down
per target:

```
docker-compose up --build
```

- Grafana: http://localhost:3000 (anonymous viewer access enabled; login `admin`/`admin` to edit)
- Prometheus: http://localhost:9091
- Raw metrics: http://localhost:9090/metrics

By default the stack runs `configs/simulation.example.yaml` against a
bundled local `nginx` container, so `docker-compose up` works standalone as
a demo (expect some 404s from targets like `/search` or `/login` that a
bare nginx doesn't serve — that's just exercising the error-outcome metric).
Edit the target URLs inside `configs/simulation.example.yaml` to point the
stack at your own service instead.

The provisioned dashboard (`monitoring/grafana/dashboards/loadtest.json`)
shows, per target: requests/sec, error rate, p95 latency, active workers,
and response throughput.
