package main

import "time"

// wire* types are a JSON-serializable mirror of the resolved simConfig tree
// (simConfig/target/flow/flowStep/requestSpec), used only to ship a config
// that has already been through loadConfig/resolveSpec to a distributed
// worker over an SSH session's stdin. Because resolveSpec inlines body_file
// content into requestSpec.body ([]byte) at load time, a resolved config is
// fully self-contained — the wire form needs no filesystem access on the
// worker side. Durations are carried as time.Duration (JSON number,
// nanoseconds) since both ends are the same Go binary.
type wireConfig struct {
	Duration    time.Duration
	MetricsAddr string
	Targets     []wireTarget
	Flows       []wireFlow
}

type wireTarget struct {
	Name        string
	Spec        wireRequestSpec
	Rate        float64
	Jitter      float64
	Concurrency int
	Insecure    bool
	Timeout     time.Duration
}

type wireFlow struct {
	Name        string
	Rate        float64
	Jitter      float64
	Concurrency int
	Insecure    bool
	Timeout     time.Duration
	Steps       []wireFlowStep
}

type wireFlowStep struct {
	Name     string
	Spec     wireRequestSpec
	ThinkMin time.Duration
	ThinkMax time.Duration
}

type wireRequestSpec struct {
	Method       string
	URLs         []wireWeightedURL
	TotalWeight  float64
	Headers      map[string]string
	Body         []byte
	ExpectStatus []int
}

type wireWeightedURL struct {
	URL    string
	Weight float64
}

func toWireSpec(s requestSpec) wireRequestSpec {
	urls := make([]wireWeightedURL, len(s.urls))
	for i, u := range s.urls {
		urls[i] = wireWeightedURL{URL: u.url, Weight: u.weight}
	}
	return wireRequestSpec{
		Method:       s.method,
		URLs:         urls,
		TotalWeight:  s.totalWeight,
		Headers:      s.headers,
		Body:         s.body,
		ExpectStatus: s.expectStatus,
	}
}

func fromWireSpec(w wireRequestSpec) requestSpec {
	urls := make([]weightedURL, len(w.URLs))
	for i, u := range w.URLs {
		urls[i] = weightedURL{url: u.URL, weight: u.Weight}
	}
	return requestSpec{
		method:       w.Method,
		urls:         urls,
		totalWeight:  w.TotalWeight,
		headers:      w.Headers,
		body:         w.Body,
		expectStatus: w.ExpectStatus,
	}
}

// toWire converts a fully resolved simConfig into its JSON-serializable
// wire form. cfg.MonteCarlo is intentionally dropped — distributed mode and
// Monte Carlo mode are mutually exclusive; callers must reject that
// combination before calling toWire.
func toWire(cfg *simConfig) wireConfig {
	w := wireConfig{Duration: cfg.Duration, MetricsAddr: cfg.MetricsAddr}
	for _, t := range cfg.Targets {
		w.Targets = append(w.Targets, wireTarget{
			Name:        t.name,
			Spec:        toWireSpec(t.spec),
			Rate:        t.rate,
			Jitter:      t.jitter,
			Concurrency: t.concurrency,
			Insecure:    t.insecure,
			Timeout:     t.timeout,
		})
	}
	for _, f := range cfg.Flows {
		wf := wireFlow{
			Name:        f.name,
			Rate:        f.rate,
			Jitter:      f.jitter,
			Concurrency: f.concurrency,
			Insecure:    f.insecure,
			Timeout:     f.timeout,
		}
		for _, s := range f.steps {
			wf.Steps = append(wf.Steps, wireFlowStep{
				Name:     s.name,
				Spec:     toWireSpec(s.spec),
				ThinkMin: s.thinkMin,
				ThinkMax: s.thinkMax,
			})
		}
		w.Flows = append(w.Flows, wf)
	}
	return w
}

// fromWire reconstructs a simConfig from its wire form. The result has
// MonteCarlo == nil, matching toWire's intentional omission.
func fromWire(w wireConfig) *simConfig {
	cfg := &simConfig{Duration: w.Duration, MetricsAddr: w.MetricsAddr}
	for _, t := range w.Targets {
		cfg.Targets = append(cfg.Targets, target{
			name:        t.Name,
			spec:        fromWireSpec(t.Spec),
			rate:        t.Rate,
			jitter:      t.Jitter,
			concurrency: t.Concurrency,
			insecure:    t.Insecure,
			timeout:     t.Timeout,
		})
	}
	for _, f := range w.Flows {
		fl := flow{
			name:        f.Name,
			rate:        f.Rate,
			jitter:      f.Jitter,
			concurrency: f.Concurrency,
			insecure:    f.Insecure,
			timeout:     f.Timeout,
		}
		for _, s := range f.Steps {
			fl.steps = append(fl.steps, flowStep{
				name:     s.Name,
				spec:     fromWireSpec(s.Spec),
				thinkMin: s.ThinkMin,
				thinkMax: s.ThinkMax,
			})
		}
		cfg.Flows = append(cfg.Flows, fl)
	}
	return cfg
}
