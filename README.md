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
