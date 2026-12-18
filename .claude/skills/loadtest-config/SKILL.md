---
name: loadtest-config
description: Author or edit a YAML simulation config for this repo's loadtest tool (targets, flows/steps, traffic shaping, assertions, Monte Carlo breaking-point estimation). Use whenever the user asks to add/change a target, a user-flow, jitter, weighted URLs, response assertions, a Monte Carlo/breaking-point run, or otherwise wants a new or modified simulation.yaml for cmd/loadtest.
---

# Authoring loadtest simulation configs

This repo's `loadtest` binary (`cmd/loadtest/`) is entirely driven by one
YAML file passed via `-config`. Running `loadtest` with no `-config` flag
launches an interactive TUI (`tui.go`) instead, which can load a YAML file
by path or build a simple targets-only config through a form — but that
builder only covers the common case (plain targets), not flows, weighted
URLs, assertions, or Monte Carlo mode. This skill is about the YAML schema
itself, which is what both paths ultimately produce/consume. There are two
kinds of traffic units, and they can be freely mixed in the same file:

- **`targets`** — independent endpoints, each hit by its own worker pool at
  its own rate. Use for steady, standalone request patterns (a hot GET, a
  background health check, etc).
- **`flows`** — ordered multi-step sequences run by virtual users (e.g.
  login → browse → checkout), started at a given rate with a cap on how many
  can be in flight at once. Use to model a real user journey where later
  requests depend on earlier ones happening first (even though this tool
  doesn't thread state between steps — see Limitations below).

Read `cmd/loadtest/config.go` for the authoritative parsing/validation
logic (`resolveTarget`, `resolveFlow`, `resolveSpec`, `parseThinkTime`) if a
field's exact behavior is unclear — this skill summarizes it but the code is
the source of truth.

## Top-level fields

```yaml
duration: 60s            # 0 or omit = run until Ctrl+C / SIGTERM
metrics_addr: ":9090"    # omit to disable the Prometheus /metrics endpoint
timeout: 10s             # default per-request timeout, overridable per target/flow
insecure: false          # skip TLS verification, applies to everything
traffic_shaping:
  jitter: 0.1             # default jitter (0-1) for targets/flows that don't set their own
targets: [...]
flows: [...]
```

## `targets[]`

| Field | Required | Notes |
|---|---|---|
| `name` | no | defaults to `target-<index>`; must be unique among targets |
| `url` | one of `url`/`urls` | single URL |
| `urls` | one of `url`/`urls` | `[{url, weight}]` — one picked per request, weighted (weight defaults to 1 if omitted/≤0) |
| `method` | no | defaults to `GET` |
| `headers` | no | map of header name → value |
| `body_file` | no | path to a file used as the request body; **relative paths resolve against the config file's own directory**, not the CWD. There is no inline `body` string field — bodies must come from a file. |
| `expect_status` | no | list of acceptable status codes; a response outside this list counts as a failure (`assertion_failed`) even if it's a 2xx |
| `rate` | **yes** | requests/sec, must be > 0 |
| `concurrency` | no | worker pool size, defaults to 10 |
| `jitter` | no | 0-1, overrides `traffic_shaping.jitter` for this target |
| `timeout` | no | overrides the top-level default |

## `flows[]`

```yaml
flows:
  - name: checkout-journey
    rate: 5           # new virtual users started per second
    concurrency: 50    # max concurrently in-flight users
    jitter: 0.1         # optional, applied to session-start spacing
    steps:
      - name: login
        method: POST
        url: http://target/login
        body_file: payloads/login.json
        expect_status: [200]
        think_time: 200ms-800ms   # random range; a bare "500ms" is fixed; omit for no wait
      - name: browse
        urls:
          - {url: http://target/search?q=go, weight: 3}
          - {url: http://target/search?q=rust, weight: 1}
        think_time: 500ms-2s
```

Each step accepts the same `url`/`urls`/`method`/`headers`/`body_file`/
`expect_status` fields as a target (no `rate`/`concurrency`/`jitter` —
those live on the flow itself, not per step). `name` defaults to
`step-<index>` and must be unique **within its flow**. `think_time` is
parsed by `parseThinkTime` in `config.go`.

## `monte_carlo` (repeated-trial breaking-point estimation)

Presence of a top-level `monte_carlo` section replaces the normal
single-run simulation entirely (`duration` is ignored):

```yaml
monte_carlo:
  trials: 10                # runs per level, default 10
  trial_duration: 10s         # per-trial run length, default 10s
  levels: [1, 2, 4, 8, 16]      # required, each > 0; rate/concurrency multipliers
  break_error_rate: 0.1          # default 0.1; a trial "breaks" above this combined error rate
  break_p95_latency: 500ms        # optional; ignored if unset (0)

targets: [...]   # same targets/flows as always — this is what gets scaled per level
flows: [...]
```

For each `level`, the whole config is run `trials` times for
`trial_duration` each, with every target's/flow's `rate` **and**
`concurrency` multiplied by `level` (see `scaleConfig` in
`montecarlo.go` — both must scale together, or rate alone plateaus at
whatever the unscaled worker pool can sustain). A trial "breaks" if its
combined (all targets+flows) error rate or p95 latency crosses the
configured threshold. The report brackets the breaking point between the
highest level that passed every trial and the lowest level that broke
every trial. `levels` must be non-empty and strictly positive.

## Distributed mode (`nodes.yaml`) is out of scope here

`-nodes=nodes.yaml` (SSH-orchestrated multi-node load generation, see
`README.md`'s "Distributed mode" section) uses a separate `nodes.yaml` file
listing worker nodes — not the simulation config this skill authors. The
simulation config passed via `-config` is unchanged in distributed mode
(same schema as everywhere else); only note that it currently can't also
set `monte_carlo` when run with `-nodes`.

## Configs for the demo page (`web/src/presets.ts`)

The demo page's scenarios use this same schema, parsed by the real
`parseConfig` in the browser. Extra limits there: `body_file` can only name
`payloads/login.json`, `payloads/checkout.json` or `payloads/upload.json`
(read from `configs/payloads/`); `duration` is capped at 60s (0 means 60s);
a `monte_carlo` run may take at most 120s in total (trials × levels ×
trial_duration); `metrics_addr` is ignored (the page reads the registry
directly). URL hosts don't matter: every request goes to the in-page
simulated server, whose cost depends on the path (`/search` 1.5×, `/login`
2×, `/checkout` 3×, `/upload` 4×, anything else 1×).

## Naming and reporting

Every target's stats are keyed by its `name`. Every flow step's stats are
keyed by `"<flow-name>.<step-name>"` — this is also the Prometheus `target`
label for that step's requests (`loadtest_requests_total{target="checkout-journey.login", ...}`).
Flows additionally emit `loadtest_flow_active_users{flow="checkout-journey"}`.

## Validation checklist when writing a config

- At least one `target` or `flow` is required (both can be empty lists, but
  not both).
- Every target/flow `rate` must be > 0.
- Exactly one of `url`/`urls` per target/step — not both, not neither.
- Target names unique across `targets`; flow names unique across `flows`;
  step names unique within their own flow (steps in different flows may
  reuse names freely).
- `body_file` paths are relative to the config file, so keep payload JSON
  files near it — this repo keeps them under `configs/payloads/`.
- `think_time` ranges need `max >= min`.

## Testing a config

```
go build -o loadtest ./cmd/loadtest
./loadtest -config path/to/your.yaml
```
Console output prints the plan (targets/flows, resolved rates/jitter) before
running, then a per-target/per-flow-step report after. Use a short
`duration` (e.g. `5s`) while iterating on a config.

## Limitations to be upfront about

- Flow steps don't thread response data between each other (no "grab the
  token from step 1's response and use it in step 2") — each step's request
  is fully static from the config. If asked for that, it's a real gap to
  flag, not something to fake.
- `expect_status` only checks the HTTP status code, not response body
  content.
