package main

import (
	"encoding/json"
	"testing"
	"time"
)

func TestWireConfigRoundTrip(t *testing.T) {
	cfg := &simConfig{
		Duration:    30 * time.Second,
		MetricsAddr: ":9090",
		Targets: []target{
			{
				name: "homepage",
				spec: requestSpec{
					method:       "POST",
					urls:         []weightedURL{{url: "http://a", weight: 3}, {url: "http://b", weight: 1}},
					totalWeight:  4,
					headers:      map[string]string{"Accept": "application/json"},
					body:         []byte(`{"ping":true}`),
					expectStatus: []int{200, 201},
				},
				rate:        20,
				jitter:      0.15,
				concurrency: 10,
				insecure:    true,
				timeout:     5 * time.Second,
			},
		},
		Flows: []flow{
			{
				name:        "checkout",
				rate:        3,
				jitter:      0.3,
				concurrency: 20,
				timeout:     10 * time.Second,
				steps: []flowStep{
					{
						name:     "login",
						spec:     requestSpec{method: "POST", urls: []weightedURL{{url: "http://a/login", weight: 1}}, totalWeight: 1, body: []byte("creds")},
						thinkMin: 100 * time.Millisecond,
						thinkMax: 500 * time.Millisecond,
					},
				},
			},
		},
	}

	data, err := json.Marshal(toWire(cfg))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var w wireConfig
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	got := fromWire(w)

	if got.Duration != cfg.Duration || got.MetricsAddr != cfg.MetricsAddr {
		t.Errorf("top-level fields = %+v, want %+v", got, cfg)
	}

	gt, wt := got.Targets[0], cfg.Targets[0]
	if gt.name != wt.name || gt.rate != wt.rate || gt.jitter != wt.jitter ||
		gt.concurrency != wt.concurrency || gt.insecure != wt.insecure || gt.timeout != wt.timeout {
		t.Errorf("target fields = %+v, want %+v", gt, wt)
	}
	if string(gt.spec.body) != string(wt.spec.body) {
		t.Errorf("target body = %q, want %q", gt.spec.body, wt.spec.body)
	}
	if gt.spec.method != wt.spec.method || gt.spec.totalWeight != wt.spec.totalWeight {
		t.Errorf("target spec = %+v, want %+v", gt.spec, wt.spec)
	}
	if len(gt.spec.urls) != 2 || gt.spec.urls[0].url != "http://a" || gt.spec.urls[1].weight != 1 {
		t.Errorf("target urls = %+v, want weighted urls preserved", gt.spec.urls)
	}
	if gt.spec.headers["Accept"] != "application/json" {
		t.Errorf("target headers = %+v, want Accept header preserved", gt.spec.headers)
	}
	if len(gt.spec.expectStatus) != 2 || gt.spec.expectStatus[0] != 200 {
		t.Errorf("target expectStatus = %v, want [200 201]", gt.spec.expectStatus)
	}

	gf, wf := got.Flows[0], cfg.Flows[0]
	if gf.name != wf.name || len(gf.steps) != 1 {
		t.Fatalf("flow = %+v, want %+v", gf, wf)
	}
	if gf.steps[0].thinkMin != wf.steps[0].thinkMin || gf.steps[0].thinkMax != wf.steps[0].thinkMax {
		t.Errorf("flow step think times = %+v, want %+v", gf.steps[0], wf.steps[0])
	}
	if string(gf.steps[0].spec.body) != "creds" {
		t.Errorf("flow step body = %q, want %q", gf.steps[0].spec.body, "creds")
	}
}

func TestToWireDropsMonteCarlo(t *testing.T) {
	cfg := &simConfig{
		Targets:    []target{{name: "a", rate: 1, concurrency: 1}},
		MonteCarlo: &monteCarloConfig{trials: 5},
	}
	got := fromWire(toWire(cfg))
	if got.MonteCarlo != nil {
		t.Errorf("fromWire(toWire(cfg)).MonteCarlo = %+v, want nil", got.MonteCarlo)
	}
}
