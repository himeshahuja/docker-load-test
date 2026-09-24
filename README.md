# loadtest

A small concurrent HTTP load testing tool written in Go, packaged as a Docker image.

## Usage

```
loadtest -url <target> [flags]
```

| Flag         | Default | Description                                              |
|--------------|---------|------------------------------------------------------------|
| `-url`       | (required) | Target URL                                              |
| `-method`    | `GET`   | HTTP method                                                |
| `-body`      | ``      | Request body string                                        |
| `-body-file` | ``      | Path to a file to use as the request body                  |
| `-H`         | ``      | Request header `"Key: Value"` (repeatable)                 |
| `-c`         | `10`    | Number of concurrent workers                                |
| `-n`         | `0`     | Total number of requests (0 = unlimited, use `-duration`)  |
| `-duration`  | `0`     | Run for a duration, e.g. `30s`, `1m` (0 = unlimited, use `-n`) |
| `-rate`      | `0`     | Max requests/sec across all workers (0 = unlimited)         |
| `-timeout`   | `10s`   | Per-request timeout                                          |
| `-insecure`  | `false` | Skip TLS certificate verification                             |
| `-metrics-addr` | `` | If set, expose Prometheus metrics at `http://<addr>/metrics`, e.g. `:9090` |

Either `-n` or `-duration` (or both) must be set, unless `-ramp` is used.

## Ramp mode: find the breaking point

Instead of a fixed load, `-ramp` steps concurrency up over time until the
target's error rate (or optionally p95 latency) crosses a threshold, then
reports the breaking point.

| Flag                | Default | Description                                                        |
|----------------------|---------|----------------------------------------------------------------------|
| `-ramp`              | `false` | Enable ramp mode instead of a fixed-load run                         |
| `-ramp-start`        | `5`     | Starting concurrency                                                  |
| `-ramp-step`         | `5`     | Concurrency increase per step                                         |
| `-ramp-max`          | `500`   | Max concurrency to ramp up to (safety cap)                            |
| `-ramp-interval`     | `10s`   | How long to hold each step before increasing                          |
| `-break-error-rate`  | `0.1`   | Stop when a step's error rate exceeds this fraction (0-1). Non-2xx/3xx responses and transport errors both count as errors. |
| `-break-latency`     | `0`     | Stop when a step's p95 latency exceeds this duration (0 = ignore)     |

```
loadtest -url https://example.com -ramp -ramp-start 10 -ramp-step 10 -ramp-interval 15s -break-error-rate 0.05
```

Only run this against systems you own or have explicit permission to test —
it is designed to push a target until it fails.

## Build & run locally

```
go build -o loadtest ./cmd/loadtest
./loadtest -url https://example.com -c 20 -n 500
```

## Docker

```
docker build -t loadtest .
docker run --rm loadtest -url https://example.com -c 50 -duration 30s -rate 200
```

## Metrics

Pass `-metrics-addr :9090` to expose a Prometheus `/metrics` endpoint while
the test runs:

```
loadtest -url https://example.com -ramp -metrics-addr :9090
```

Exposed metrics:

| Metric                              | Type      | Description                                            |
|--------------------------------------|-----------|----------------------------------------------------------|
| `loadtest_requests_total`            | counter   | Labeled by `outcome` (`success`, `error_status`, `error_transport`) |
| `loadtest_request_duration_seconds`  | histogram | Per-request latency                                     |
| `loadtest_response_bytes_total`      | counter   | Total response bytes read                                |
| `loadtest_concurrency`               | gauge     | Active worker count for the current run/step             |
| `loadtest_ramp_level`                | gauge     | Current ramp step (0 outside `-ramp` mode)                |

## Monitoring stack (Grafana + Prometheus)

`docker-compose.yml` wires up the load tester, Prometheus, and a
provisioned Grafana dashboard so you can watch a ramp run live:

```
TARGET_URL=https://your-service.example.com docker-compose up --build
```

- Grafana: http://localhost:3000 (anonymous viewer access enabled; login `admin`/`admin` to edit)
- Prometheus: http://localhost:9091
- Raw metrics: http://localhost:9090/metrics

If `TARGET_URL` is left unset, it defaults to a local `nginx` container
bundled in the compose file, so `docker-compose up` works standalone as a
demo of the dashboard. Other ramp parameters (`RAMP_START`, `RAMP_STEP`,
`RAMP_MAX`, `RAMP_INTERVAL`, `BREAK_ERROR_RATE`) are also overridable via
environment variables — see `docker-compose.yml`.

The provisioned dashboard (`monitoring/grafana/dashboards/loadtest.json`)
shows requests/sec by outcome, error rate, latency percentiles (p50/p90/p95/p99),
concurrency/ramp level, and response throughput.
