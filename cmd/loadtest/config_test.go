package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeConfig(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing config: %v", err)
	}
	return path
}

func TestLoadConfigValid(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "payload.json"), []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}

	path := writeConfig(t, dir, `
duration: 30s
metrics_addr: ":9090"
timeout: 5s
traffic_shaping:
  jitter: 0.2
targets:
  - name: homepage
    url: http://example.com/
    rate: 10
  - name: weighted
    urls:
      - {url: http://example.com/a, weight: 3}
      - {url: http://example.com/b, weight: 1}
    rate: 5
    jitter: 0.5
    expect_status: [200, 301]
flows:
  - name: journey
    rate: 2
    concurrency: 20
    steps:
      - name: login
        method: POST
        url: http://example.com/login
        body_file: payload.json
        think_time: 100ms-200ms
      - name: browse
        url: http://example.com/search
        think_time: 50ms
`)

	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}

	if cfg.Duration != 30*time.Second {
		t.Errorf("duration = %v, want 30s", cfg.Duration)
	}
	if cfg.MetricsAddr != ":9090" {
		t.Errorf("metrics addr = %q", cfg.MetricsAddr)
	}
	if len(cfg.Targets) != 2 {
		t.Fatalf("got %d targets, want 2", len(cfg.Targets))
	}

	homepage := cfg.Targets[0]
	if homepage.jitter != 0.2 {
		t.Errorf("homepage jitter = %v, want default 0.2", homepage.jitter)
	}
	if homepage.timeout != 5*time.Second {
		t.Errorf("homepage timeout = %v, want default 5s", homepage.timeout)
	}
	if homepage.concurrency != defaultConcurrency {
		t.Errorf("homepage concurrency = %d, want default %d", homepage.concurrency, defaultConcurrency)
	}

	weighted := cfg.Targets[1]
	if weighted.jitter != 0.5 {
		t.Errorf("weighted jitter = %v, want overridden 0.5", weighted.jitter)
	}
	if len(weighted.spec.urls) != 2 {
		t.Fatalf("weighted urls = %d, want 2", len(weighted.spec.urls))
	}
	if len(weighted.spec.expectStatus) != 2 {
		t.Errorf("weighted expect_status = %v", weighted.spec.expectStatus)
	}

	if len(cfg.Flows) != 1 {
		t.Fatalf("got %d flows, want 1", len(cfg.Flows))
	}
	flow := cfg.Flows[0]
	if flow.concurrency != 20 {
		t.Errorf("flow concurrency = %d, want 20", flow.concurrency)
	}
	if len(flow.steps) != 2 {
		t.Fatalf("got %d steps, want 2", len(flow.steps))
	}
	login := flow.steps[0]
	if login.thinkMin != 100*time.Millisecond || login.thinkMax != 200*time.Millisecond {
		t.Errorf("login think time = [%v,%v], want [100ms,200ms]", login.thinkMin, login.thinkMax)
	}
	if string(login.spec.body) != `{"a":1}` {
		t.Errorf("login body = %q, want payload.json contents", login.spec.body)
	}
	browse := flow.steps[1]
	if browse.thinkMin != 50*time.Millisecond || browse.thinkMax != 50*time.Millisecond {
		t.Errorf("browse think time = [%v,%v], want fixed 50ms", browse.thinkMin, browse.thinkMax)
	}
}

func TestLoadConfigErrors(t *testing.T) {
	cases := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name:    "no targets or flows",
			yaml:    ``,
			wantErr: "at least one target or flow",
		},
		{
			name: "target rate zero",
			yaml: `
targets:
  - name: a
    url: http://x/
    rate: 0
`,
			wantErr: "rate must be greater than 0",
		},
		{
			name: "target missing url",
			yaml: `
targets:
  - name: a
    rate: 1
`,
			wantErr: "url or urls is required",
		},
		{
			name: "target both url and urls",
			yaml: `
targets:
  - name: a
    url: http://x/
    urls:
      - {url: http://y/}
    rate: 1
`,
			wantErr: "specify only one of url or urls",
		},
		{
			name: "duplicate target name",
			yaml: `
targets:
  - name: a
    url: http://x/
    rate: 1
  - name: a
    url: http://y/
    rate: 1
`,
			wantErr: `duplicate target name "a"`,
		},
		{
			name: "flow with no steps",
			yaml: `
flows:
  - name: f
    rate: 1
`,
			wantErr: "at least one step",
		},
		{
			name: "duplicate flow name",
			yaml: `
flows:
  - name: f
    rate: 1
    steps: [{url: http://x/}]
  - name: f
    rate: 1
    steps: [{url: http://x/}]
`,
			wantErr: `duplicate flow name "f"`,
		},
		{
			name: "duplicate step name",
			yaml: `
flows:
  - name: f
    rate: 1
    steps:
      - {name: s, url: http://x/}
      - {name: s, url: http://y/}
`,
			wantErr: `duplicate step name "s"`,
		},
		{
			name: "bad think_time range",
			yaml: `
flows:
  - name: f
    rate: 1
    steps:
      - {url: http://x/, think_time: 2s-1s}
`,
			wantErr: "max must be >= min",
		},
		{
			name: "missing body_file",
			yaml: `
targets:
  - name: a
    url: http://x/
    rate: 1
    body_file: does-not-exist.json
`,
			wantErr: "reading body_file",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeConfig(t, dir, tc.yaml)
			_, err := loadConfig(path)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want to contain %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestParseThinkTime(t *testing.T) {
	cases := []struct {
		in       string
		min, max time.Duration
		wantErr  bool
	}{
		{in: "", min: 0, max: 0},
		{in: "500ms", min: 500 * time.Millisecond, max: 500 * time.Millisecond},
		{in: "100ms-1s", min: 100 * time.Millisecond, max: time.Second},
		{in: "2s-1s", wantErr: true},
		{in: "bogus", wantErr: true},
	}
	for _, tc := range cases {
		min, max, err := parseThinkTime(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseThinkTime(%q): expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseThinkTime(%q): unexpected error: %v", tc.in, err)
			continue
		}
		if min != tc.min || max != tc.max {
			t.Errorf("parseThinkTime(%q) = [%v,%v], want [%v,%v]", tc.in, min, max, tc.min, tc.max)
		}
	}
}

func TestLoadConfigMonteCarlo(t *testing.T) {
	dir := t.TempDir()
	path := writeConfig(t, dir, `
targets:
  - name: a
    url: http://x/
    rate: 10
monte_carlo:
  trials: 5
  trial_duration: 2s
  levels: [1, 2, 4]
  break_error_rate: 0.2
  break_p95_latency: 500ms
`)

	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.MonteCarlo == nil {
		t.Fatal("MonteCarlo = nil, want resolved config")
	}
	mc := cfg.MonteCarlo
	if mc.trials != 5 {
		t.Errorf("trials = %d, want 5", mc.trials)
	}
	if mc.trialDuration != 2*time.Second {
		t.Errorf("trialDuration = %v, want 2s", mc.trialDuration)
	}
	if len(mc.levels) != 3 {
		t.Errorf("levels = %v, want 3 entries", mc.levels)
	}
	if mc.breakErrorRate != 0.2 {
		t.Errorf("breakErrorRate = %v, want 0.2", mc.breakErrorRate)
	}
	if mc.breakP95Latency != 500*time.Millisecond {
		t.Errorf("breakP95Latency = %v, want 500ms", mc.breakP95Latency)
	}
}

func TestLoadConfigMonteCarloDefaults(t *testing.T) {
	dir := t.TempDir()
	path := writeConfig(t, dir, `
targets:
  - name: a
    url: http://x/
    rate: 10
monte_carlo:
  levels: [1, 2]
`)

	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.MonteCarlo.trials != 10 {
		t.Errorf("default trials = %d, want 10", cfg.MonteCarlo.trials)
	}
	if cfg.MonteCarlo.trialDuration != 10*time.Second {
		t.Errorf("default trialDuration = %v, want 10s", cfg.MonteCarlo.trialDuration)
	}
	if cfg.MonteCarlo.breakErrorRate != 0.1 {
		t.Errorf("default breakErrorRate = %v, want 0.1", cfg.MonteCarlo.breakErrorRate)
	}
}

func TestLoadConfigMonteCarloEmptyLevels(t *testing.T) {
	dir := t.TempDir()
	path := writeConfig(t, dir, `
targets:
  - name: a
    url: http://x/
    rate: 10
monte_carlo:
  levels: []
`)

	_, err := loadConfig(path)
	if err == nil || !strings.Contains(err.Error(), "at least one entry") {
		t.Fatalf("err = %v, want an 'at least one entry' error", err)
	}
}

func TestBodyFileRelativeToConfigDir(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "payloads")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "p.json"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	path := writeConfig(t, dir, `
targets:
  - name: a
    url: http://x/
    rate: 1
    body_file: payloads/p.json
`)

	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if string(cfg.Targets[0].spec.body) != "hello" {
		t.Errorf("body = %q, want %q", cfg.Targets[0].spec.body, "hello")
	}
}
