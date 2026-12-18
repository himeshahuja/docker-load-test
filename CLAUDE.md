# loadtest (repo: docker-load-test)

A YAML-configurable HTTP traffic simulator (Go), packaged as a Docker image,
with a Prometheus + Grafana monitoring stack via docker-compose.

## What it does

Drives any number of independent `targets` (each hit at its own request
rate) plus multi-step `flows` (login → browse → checkout style user
journeys run by virtual users), all concurrently, to model a realistic mix
of real traffic rather than one repeated request. A top-level
`monte_carlo` config section switches to a different mode entirely:
repeated-trial breaking-point estimation, re-running the same
targets/flows at increasing rate/concurrency multipliers to bracket where
the target starts breaking. Everything is YAML-configured — see
`README.md` for the full schema, `configs/simulation.example.yaml` for a
worked targets/flows example, and `configs/monte-carlo.example.yaml` for
the breaking-point mode. A separate `-nodes=nodes.yaml` flag switches to
distributed mode: a coordinator SSHes a slice of the same config out to
each listed worker node and merges their results into one report — see
`README.md`'s "Distributed mode" section. Not combinable with
`monte_carlo` yet.

## Architecture (`cmd/loadtest/`)

Single Go binary, one file per concern — `main.go` is only the entry point
(flag parsing + orchestration), everything else does the work:

| File | Responsibility |
|---|---|
| `main.go` | Entry point: flag parsing, wiring config (YAML or TUI) → metrics → simulation-or-monte-carlo → report |
| `config.go` | YAML parsing/validation (`rawConfig` → `simConfig`/`target`/`flow`/`monteCarloConfig`) |
| `tui.go` | Interactive config wizard (`charmbracelet/huh`): load YAML by path, or build a simple targets-only config and optionally save it — only reached when `-config` is omitted |
| `request.go` | `requestSpec` (method/weighted URLs/headers/body/expect_status), `doRequest`, `newClient` |
| `pacer.go` | Rate limiting with optional jitter — see note below |
| `simulation.go` | Runtime: `runSimulation`, `runTarget` (worker pool), `runFlow`/`runVirtualUser` (session-based) |
| `montecarlo.go` | Repeated-trial breaking-point estimation: `runMonteCarlo` re-runs `runSimulation` per level via `scaleConfig`, aggregates via `aggregateStats`, brackets the result via `breakingPointEstimate` |
| `stats.go` | Per-target/per-flow-step result aggregation and the end-of-run report |
| `metrics.go` | Prometheus collectors, labeled by target (flow steps use `"<flow>.<step>"`) |
| `report.go` | Console output formatting (start-of-run plan, end-of-run report) |
| `nodes.go` | Distributed mode: `nodeConfig`, `loadNodes` parses a standalone `nodes.yaml` (SSH host/user/key-or-agent/remote path) |
| `wire.go` | JSON-serializable mirror of a *resolved* `simConfig` (`wireConfig`/`toWire`/`fromWire`) for shipping a config to a worker over SSH stdin — needed because `resolveSpec` already inlined `body_file` bytes, so there's no YAML path left to resolve remotely |
| `wasm.go` | `js && wasm` only: the browser entry point for the demo page. Swaps `newTransport` for an in-page simulated server and `readFile` for in-memory payloads, exposes `loadtest.start/stop/gather` to JS, and runs the normal `printPlan`/`runSimulation`/`printReport` or `runMonteCarlo` paths |
| `distributed.go` | Coordinator/worker orchestration over SSH (`golang.org/x/crypto/ssh`): `splitConfig` (reuses `scaleConfig`), `dialSSH`/`ensureBinary`/`runWorker`, `runCoordinator` |

Every non-trivial file above has a matching `_test.go` (`config_test.go`,
`request_test.go`, `pacer_test.go`, `stats_test.go`, `metrics_test.go`,
`montecarlo_test.go`, `nodes_test.go`, `wire_test.go`, `distributed_test.go`)
— extend the matching test file when you change a file's behavior, don't
just add ad hoc manual verification.

`main.go` and `tui.go` are `//go:build !js` (bubbletea can't build for the browser); everything else builds for both. Two package-level hooks exist only so the WebAssembly build can swap them: `newTransport` in `request.go` and `readFile` in `config.go` (`loadConfig` is `os.ReadFile` + `parseConfig(data, dir)`). Keep both as plain defaults for the CLI.

**Important gotchas:**
- `pacer` gates a *shared* budget across a target's whole worker pool — it
  dispatches ticks onto one channel that all workers read from, so
  `concurrency` workers collectively hit `rate`, not `rate * concurrency`
  each. Don't give each worker its own independent timer; that was a real
  bug once (each worker paced itself independently, so a
  `concurrency: 10, rate: 10` target actually fired at ~100 req/s). Any
  change to pacing must keep the single-dispatcher-channel design.
- In `-mode=worker` (`main.go`'s `runWorkerMode`), **stdout is the JSON-RPC
  response channel back to the coordinator** — never call `printPlan`/
  `printReport`/`runTUI` or otherwise write human-readable text to stdout
  in that code path, or it corrupts the coordinator's JSON decode. All
  worker-side diagnostics go to stderr only.
- `scaleConfig` (used by both `montecarlo.go` and `distributed.go`'s
  `splitConfig`) does not copy `cfg.MonteCarlo` — this is why distributed
  mode explicitly rejects configs that also set `monte_carlo`, instead of
  silently dropping it.

## Build / run / test

```
go build -o loadtest ./cmd/loadtest
go vet ./...
gofmt -l .            # must be empty
go test ./... -race
./loadtest -config configs/simulation.example.yaml
```

## Demo page (`web/`)

React + TypeScript + Vite, Cardstock & Forest (`DESIGN.md`). `npm run build` first runs
`scripts/build-wasm.sh` (`GOOS=js GOARCH=wasm go build ../cmd/loadtest` into
`web/public/loadtest.wasm`, plus Go's `wasm_exec.js`; both gitignored).
`src/engine.ts` loads it and captures stdout, `src/metrics.ts` reproduces the
Grafana panels' PromQL (rate, histogram_quantile) from registry samples,
`src/presets.ts` holds the scenarios. `npm test` covers `metrics.ts`.
`.github/workflows/deploy.yml` publishes `web/dist/` to GitHub Pages. If you
change what the engine prints (e.g. the Monte Carlo level line), update
`parseLevels` in `web/src/metrics.ts` and its test.

## Docker / monitoring stack

```
docker compose up --build
```
Runs the loadtest binary against a bundled local `nginx` (`configs/simulation.example.yaml`),
plus Prometheus and Grafana (provisioned dashboard) so you can watch a run live.
See `monitoring/` for Prometheus/Grafana/Alertmanager config and
`docker-compose.yml` for wiring.

## Conventions

- Minimal dependencies: stdlib + `github.com/prometheus/client_golang` +
  `gopkg.in/yaml.v3` + `github.com/charmbracelet/huh` (interactive TUI only,
  `tui.go`) + `golang.org/x/crypto/ssh` (distributed mode only,
  `distributed.go`/`nodes.go` — no stdlib SSH client exists, the one
  justified exception so far). Don't reach for a new dependency without a
  strong reason.
- No inline request bodies in config — `body_file` only, resolved relative
  to the config file's own directory (see `resolveSpec` in `config.go`).
- Keep `gofmt`-clean and `go vet`-clean; there's a GitHub Actions CI
  workflow (`.github/workflows/ci.yml`) enforcing both plus `go test -race`.

## Maintenance

**Update this file and `.claude/skills/loadtest-config/SKILL.md` whenever a
large change lands** (new config fields, new files under `cmd/loadtest/`,
new monitoring components, schema changes) — both should stay accurate
descriptions of the current codebase, not a snapshot of when they were
written.
