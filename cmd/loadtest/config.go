package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// rawConfig and rawTarget mirror the YAML file's shape exactly, using string
// durations so they parse with plain yaml.Unmarshal. loadConfig converts
// them into simConfig/target, resolving defaults and durations.
type rawConfig struct {
	Duration    string      `yaml:"duration"`
	MetricsAddr string      `yaml:"metrics_addr"`
	Insecure    bool        `yaml:"insecure"`
	Timeout     string      `yaml:"timeout"`
	Targets     []rawTarget `yaml:"targets"`
}

type rawTarget struct {
	Name        string            `yaml:"name"`
	URL         string            `yaml:"url"`
	Method      string            `yaml:"method"`
	Headers     map[string]string `yaml:"headers"`
	BodyFile    string            `yaml:"body_file"`
	Rate        float64           `yaml:"rate"`
	Concurrency int               `yaml:"concurrency"`
	Timeout     string            `yaml:"timeout"`
}

// simConfig is a fully resolved simulation: zero or more targets, each
// hit independently and concurrently at its own request rate to mimic a
// realistic mix of real user traffic.
type simConfig struct {
	Duration    time.Duration
	MetricsAddr string
	Targets     []target
}

// target is one simulated API call pattern: a request spec plus how hard
// and how wide to hammer it.
type target struct {
	name        string
	spec        requestSpec
	rate        float64
	concurrency int
	insecure    bool
	timeout     time.Duration
}

const (
	defaultTimeout     = 10 * time.Second
	defaultConcurrency = 10
)

func loadConfig(path string) (*simConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var raw rawConfig
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing yaml: %w", err)
	}

	configDir := filepath.Dir(path)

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

	if len(raw.Targets) == 0 {
		return nil, fmt.Errorf("config must define at least one target")
	}

	seenNames := make(map[string]bool, len(raw.Targets))
	for i, rt := range raw.Targets {
		t, err := resolveTarget(rt, i, defaultTO, raw.Insecure, configDir)
		if err != nil {
			return nil, fmt.Errorf("target %d (%s): %w", i, rt.Name, err)
		}
		if seenNames[t.name] {
			return nil, fmt.Errorf("duplicate target name %q", t.name)
		}
		seenNames[t.name] = true
		cfg.Targets = append(cfg.Targets, t)
	}

	return cfg, nil
}

func resolveTarget(rt rawTarget, index int, defaultTO time.Duration, defaultInsecure bool, configDir string) (target, error) {
	if rt.URL == "" {
		return target{}, fmt.Errorf("url is required")
	}
	if rt.Rate <= 0 {
		return target{}, fmt.Errorf("rate must be greater than 0")
	}

	name := rt.Name
	if name == "" {
		name = fmt.Sprintf("target-%d", index)
	}

	method := rt.Method
	if method == "" {
		method = "GET"
	}

	var body []byte
	if rt.BodyFile != "" {
		bodyPath := rt.BodyFile
		if !filepath.IsAbs(bodyPath) {
			bodyPath = filepath.Join(configDir, bodyPath)
		}
		data, err := os.ReadFile(bodyPath)
		if err != nil {
			return target{}, fmt.Errorf("reading body_file: %w", err)
		}
		body = data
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

	return target{
		name: name,
		spec: requestSpec{
			method:  method,
			url:     rt.URL,
			headers: rt.Headers,
			body:    body,
		},
		rate:        rt.Rate,
		concurrency: concurrency,
		insecure:    defaultInsecure,
		timeout:     timeout,
	}, nil
}
