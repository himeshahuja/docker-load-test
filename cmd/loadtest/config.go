package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// raw* types mirror the YAML file's shape exactly, using string durations
// so they parse with plain yaml.Unmarshal. loadConfig converts them into
// simConfig/target/flow, resolving defaults and durations.
type rawConfig struct {
	Duration       string             `yaml:"duration"`
	MetricsAddr    string             `yaml:"metrics_addr"`
	Insecure       bool               `yaml:"insecure"`
	Timeout        string             `yaml:"timeout"`
	TrafficShaping *rawTrafficShaping `yaml:"traffic_shaping"`
	Targets        []rawTarget        `yaml:"targets"`
	Flows          []rawFlow          `yaml:"flows"`
	MonteCarlo     *rawMonteCarlo     `yaml:"monte_carlo"`
}

// rawMonteCarlo configures repeated-trial breaking-point estimation: the
// whole config's targets/flows are run repeatedly at increasing rate
// multipliers ("levels"), and the fraction of trials that breach the break
// thresholds at each level is reported. When set, this replaces the normal
// single-run simulation.
type rawMonteCarlo struct {
	Trials          int       `yaml:"trials"`
	TrialDuration   string    `yaml:"trial_duration"`
	Levels          []float64 `yaml:"levels"`
	BreakErrorRate  float64   `yaml:"break_error_rate"`
	BreakP95Latency string    `yaml:"break_p95_latency"`
}

type rawTrafficShaping struct {
	Jitter float64 `yaml:"jitter"`
}

type rawWeightedURL struct {
	URL    string  `yaml:"url"`
	Weight float64 `yaml:"weight"`
}

type rawTarget struct {
	Name         string            `yaml:"name"`
	URL          string            `yaml:"url"`
	URLs         []rawWeightedURL  `yaml:"urls"`
	Method       string            `yaml:"method"`
	Headers      map[string]string `yaml:"headers"`
	BodyFile     string            `yaml:"body_file"`
	ExpectStatus []int             `yaml:"expect_status"`
	Rate         float64           `yaml:"rate"`
	Concurrency  int               `yaml:"concurrency"`
	Jitter       *float64          `yaml:"jitter"`
	Timeout      string            `yaml:"timeout"`
}

type rawFlow struct {
	Name        string        `yaml:"name"`
	Rate        float64       `yaml:"rate"`
	Concurrency int           `yaml:"concurrency"`
	Jitter      *float64      `yaml:"jitter"`
	Steps       []rawFlowStep `yaml:"steps"`
}

type rawFlowStep struct {
	Name         string            `yaml:"name"`
	URL          string            `yaml:"url"`
	URLs         []rawWeightedURL  `yaml:"urls"`
	Method       string            `yaml:"method"`
	Headers      map[string]string `yaml:"headers"`
	BodyFile     string            `yaml:"body_file"`
	ExpectStatus []int             `yaml:"expect_status"`
	ThinkTime    string            `yaml:"think_time"`
}

// simConfig is a fully resolved simulation: any number of targets (each hit
// independently at its own rate) and flows (multi-step user journeys run by
// virtual users), all running concurrently to mimic a realistic mix of real
// user traffic.
type simConfig struct {
	Duration    time.Duration
	MetricsAddr string
	Targets     []target
	Flows       []flow
	MonteCarlo  *monteCarloConfig
}

// monteCarloConfig drives repeated-trial breaking-point estimation: run the
// whole simulation repeatedly at each rate multiplier in Levels, and report
// what fraction of Trials breach the break thresholds at each level.
type monteCarloConfig struct {
	trials          int
	trialDuration   time.Duration
	levels          []float64
	breakErrorRate  float64
	breakP95Latency time.Duration
}

// target is one simulated API call pattern: a request spec plus how hard,
// how wide, and how bursty to hammer it.
type target struct {
	name        string
	spec        requestSpec
	rate        float64
	jitter      float64
	concurrency int
	insecure    bool
	timeout     time.Duration
}

// flow is a multi-step user journey (e.g. login -> browse -> checkout) run
// by virtual users started at rate, with up to concurrency in flight at
// once.
type flow struct {
	name        string
	rate        float64
	jitter      float64
	concurrency int
	insecure    bool
	timeout     time.Duration
	steps       []flowStep
}

// flowStep is one request in a flow, plus a randomized think-time to wait
// before sending it.
type flowStep struct {
	name     string
	spec     requestSpec
	thinkMin time.Duration
	thinkMax time.Duration
}

const (
	defaultTimeout     = 10 * time.Second
	defaultConcurrency = 10
)

// readFile reads body_file payloads. The WebAssembly build swaps it for an
// in-memory lookup, since a browser has no file system.
var readFile = os.ReadFile

func loadConfig(path string) (*simConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseConfig(data, filepath.Dir(path))
}

// parseConfig parses and validates a YAML config. Relative body_file paths
// resolve against configDir.
func parseConfig(data []byte, configDir string) (*simConfig, error) {
	var raw rawConfig
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing yaml: %w", err)
	}

	cfg := &simConfig{MetricsAddr: raw.MetricsAddr}

	if raw.Duration != "" {
		d, err := time.ParseDuration(raw.Duration)
		if err != nil {
			return nil, fmt.Errorf("duration: %w", err)
		}
		cfg.Duration = d
	}

	defaultTO := defaultTimeout
	if raw.Timeout != "" {
		d, err := time.ParseDuration(raw.Timeout)
		if err != nil {
			return nil, fmt.Errorf("timeout: %w", err)
		}
		defaultTO = d
	}

	var defaultJitter float64
	if raw.TrafficShaping != nil {
		defaultJitter = raw.TrafficShaping.Jitter
	}

	if len(raw.Targets) == 0 && len(raw.Flows) == 0 {
		return nil, fmt.Errorf("config must define at least one target or flow")
	}

	seenTargets := make(map[string]bool, len(raw.Targets))
	for i, rt := range raw.Targets {
		t, err := resolveTarget(rt, i, defaultTO, raw.Insecure, defaultJitter, configDir)
		if err != nil {
			return nil, fmt.Errorf("target %d (%s): %w", i, rt.Name, err)
		}
		if seenTargets[t.name] {
			return nil, fmt.Errorf("duplicate target name %q", t.name)
		}
		seenTargets[t.name] = true
		cfg.Targets = append(cfg.Targets, t)
	}

	seenFlows := make(map[string]bool, len(raw.Flows))
	for i, rf := range raw.Flows {
		f, err := resolveFlow(rf, i, defaultTO, raw.Insecure, defaultJitter, configDir)
		if err != nil {
			return nil, fmt.Errorf("flow %d (%s): %w", i, rf.Name, err)
		}
		if seenFlows[f.name] {
			return nil, fmt.Errorf("duplicate flow name %q", f.name)
		}
		seenFlows[f.name] = true
		cfg.Flows = append(cfg.Flows, f)
	}

	if raw.MonteCarlo != nil {
		mc, err := resolveMonteCarlo(raw.MonteCarlo)
		if err != nil {
			return nil, fmt.Errorf("monte_carlo: %w", err)
		}
		cfg.MonteCarlo = mc
	}

	return cfg, nil
}

func resolveMonteCarlo(raw *rawMonteCarlo) (*monteCarloConfig, error) {
	if len(raw.Levels) == 0 {
		return nil, fmt.Errorf("levels must have at least one entry")
	}
	for _, l := range raw.Levels {
		if l <= 0 {
			return nil, fmt.Errorf("levels must all be greater than 0, got %v", l)
		}
	}

	trials := raw.Trials
	if trials <= 0 {
		trials = 10
	}

	trialDuration := 10 * time.Second
	if raw.TrialDuration != "" {
		d, err := time.ParseDuration(raw.TrialDuration)
		if err != nil {
			return nil, fmt.Errorf("trial_duration: %w", err)
		}
		trialDuration = d
	}

	breakErrorRate := raw.BreakErrorRate
	if breakErrorRate <= 0 {
		breakErrorRate = 0.1
	}

	var breakP95 time.Duration
	if raw.BreakP95Latency != "" {
		d, err := time.ParseDuration(raw.BreakP95Latency)
		if err != nil {
			return nil, fmt.Errorf("break_p95_latency: %w", err)
		}
		breakP95 = d
	}

	return &monteCarloConfig{
		trials:          trials,
		trialDuration:   trialDuration,
		levels:          raw.Levels,
		breakErrorRate:  breakErrorRate,
		breakP95Latency: breakP95,
	}, nil
}

func resolveTarget(rt rawTarget, index int, defaultTO time.Duration, defaultInsecure bool, defaultJitter float64, configDir string) (target, error) {
	if rt.Rate <= 0 {
		return target{}, fmt.Errorf("rate must be greater than 0")
	}

	spec, err := resolveSpec(rt.URL, rt.URLs, rt.Method, rt.Headers, rt.BodyFile, rt.ExpectStatus, configDir)
	if err != nil {
		return target{}, err
	}

	name := rt.Name
	if name == "" {
		name = fmt.Sprintf("target-%d", index)
	}

	timeout := defaultTO
	if rt.Timeout != "" {
		d, err := time.ParseDuration(rt.Timeout)
		if err != nil {
			return target{}, fmt.Errorf("timeout: %w", err)
		}
		timeout = d
	}

	concurrency := rt.Concurrency
	if concurrency <= 0 {
		concurrency = defaultConcurrency
	}

	jitter := defaultJitter
	if rt.Jitter != nil {
		jitter = *rt.Jitter
	}

	return target{
		name:        name,
		spec:        spec,
		rate:        rt.Rate,
		jitter:      jitter,
		concurrency: concurrency,
		insecure:    defaultInsecure,
		timeout:     timeout,
	}, nil
}

func resolveFlow(rf rawFlow, index int, defaultTO time.Duration, defaultInsecure bool, defaultJitter float64, configDir string) (flow, error) {
	if rf.Rate <= 0 {
		return flow{}, fmt.Errorf("rate must be greater than 0")
	}
	if len(rf.Steps) == 0 {
		return flow{}, fmt.Errorf("flow must define at least one step")
	}

	name := rf.Name
	if name == "" {
		name = fmt.Sprintf("flow-%d", index)
	}

	concurrency := rf.Concurrency
	if concurrency <= 0 {
		concurrency = defaultConcurrency
	}

	jitter := defaultJitter
	if rf.Jitter != nil {
		jitter = *rf.Jitter
	}

	seenSteps := make(map[string]bool, len(rf.Steps))
	steps := make([]flowStep, 0, len(rf.Steps))
	for i, rs := range rf.Steps {
		step, err := resolveFlowStep(rs, i, configDir)
		if err != nil {
			return flow{}, fmt.Errorf("step %d (%s): %w", i, rs.Name, err)
		}
		if seenSteps[step.name] {
			return flow{}, fmt.Errorf("duplicate step name %q", step.name)
		}
		seenSteps[step.name] = true
		steps = append(steps, step)
	}

	return flow{
		name:        name,
		rate:        rf.Rate,
		jitter:      jitter,
		concurrency: concurrency,
		insecure:    defaultInsecure,
		timeout:     defaultTO,
		steps:       steps,
	}, nil
}

func resolveFlowStep(rs rawFlowStep, index int, configDir string) (flowStep, error) {
	spec, err := resolveSpec(rs.URL, rs.URLs, rs.Method, rs.Headers, rs.BodyFile, rs.ExpectStatus, configDir)
	if err != nil {
		return flowStep{}, err
	}

	name := rs.Name
	if name == "" {
		name = fmt.Sprintf("step-%d", index)
	}

	thinkMin, thinkMax, err := parseThinkTime(rs.ThinkTime)
	if err != nil {
		return flowStep{}, fmt.Errorf("think_time: %w", err)
	}

	return flowStep{
		name:     name,
		spec:     spec,
		thinkMin: thinkMin,
		thinkMax: thinkMax,
	}, nil
}

// resolveSpec builds a requestSpec shared by both targets and flow steps.
// Exactly one of url/urls must be set.
func resolveSpec(rawURL string, rawURLs []rawWeightedURL, method string, headers map[string]string, bodyFile string, expectStatus []int, configDir string) (requestSpec, error) {
	if rawURL == "" && len(rawURLs) == 0 {
		return requestSpec{}, fmt.Errorf("url or urls is required")
	}
	if rawURL != "" && len(rawURLs) > 0 {
		return requestSpec{}, fmt.Errorf("specify only one of url or urls")
	}

	var urls []weightedURL
	if rawURL != "" {
		urls = []weightedURL{{url: rawURL, weight: 1}}
	} else {
		for i, u := range rawURLs {
			if u.URL == "" {
				return requestSpec{}, fmt.Errorf("urls[%d]: url is required", i)
			}
			weight := u.Weight
			if weight <= 0 {
				weight = 1
			}
			urls = append(urls, weightedURL{url: u.URL, weight: weight})
		}
	}

	var totalWeight float64
	for _, u := range urls {
		totalWeight += u.weight
	}

	m := method
	if m == "" {
		m = "GET"
	}

	var body []byte
	if bodyFile != "" {
		p := bodyFile
		if !filepath.IsAbs(p) {
			p = filepath.Join(configDir, p)
		}
		data, err := readFile(p)
		if err != nil {
			return requestSpec{}, fmt.Errorf("reading body_file: %w", err)
		}
		body = data
	}

	return requestSpec{
		method:       m,
		urls:         urls,
		totalWeight:  totalWeight,
		headers:      headers,
		body:         body,
		expectStatus: expectStatus,
	}, nil
}

// parseThinkTime parses either a fixed duration ("500ms") or a uniform
// random range ("500ms-2s"). An empty string means no think-time.
func parseThinkTime(s string) (min, max time.Duration, err error) {
	if s == "" {
		return 0, 0, nil
	}

	parts := strings.SplitN(s, "-", 2)
	if len(parts) == 1 {
		d, err := time.ParseDuration(parts[0])
		if err != nil {
			return 0, 0, err
		}
		return d, d, nil
	}

	minD, err := time.ParseDuration(parts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("min: %w", err)
	}
	maxD, err := time.ParseDuration(parts[1])
	if err != nil {
		return 0, 0, fmt.Errorf("max: %w", err)
	}
	if maxD < minD {
		return 0, 0, fmt.Errorf("max must be >= min")
	}
	return minD, maxD, nil
}
