package main

import (
	"strings"
	"testing"
	"time"
)

func TestScaleConfig(t *testing.T) {
	cfg := &simConfig{
		Targets: []target{
			{name: "a", rate: 10, concurrency: 4},
		},
		Flows: []flow{
			{name: "f", rate: 2, concurrency: 5, steps: []flowStep{{name: "s"}}},
		},
	}

	scaled := scaleConfig(cfg, 2.5)

	if scaled.Targets[0].rate != 25 {
		t.Errorf("target rate = %v, want 25", scaled.Targets[0].rate)
	}
	if scaled.Targets[0].concurrency != 10 {
		t.Errorf("target concurrency = %d, want 10", scaled.Targets[0].concurrency)
	}
	if scaled.Flows[0].rate != 5 {
		t.Errorf("flow rate = %v, want 5", scaled.Flows[0].rate)
	}
	if scaled.Flows[0].concurrency != 13 {
		t.Errorf("flow concurrency = %d, want 13 (round(5*2.5))", scaled.Flows[0].concurrency)
	}
	if len(scaled.Flows[0].steps) != 1 || scaled.Flows[0].steps[0].name != "s" {
		t.Errorf("flow steps not carried over: %+v", scaled.Flows[0].steps)
	}

	// The original config must be untouched.
	if cfg.Targets[0].rate != 10 || cfg.Targets[0].concurrency != 4 {
		t.Errorf("scaleConfig mutated the original config: %+v", cfg.Targets[0])
	}
}

func TestScaleCountNeverGoesBelowOne(t *testing.T) {
	if got := scaleCount(10, 0.01); got != 1 {
		t.Errorf("scaleCount(10, 0.01) = %d, want 1", got)
	}
	if got := scaleCount(4, 2); got != 8 {
		t.Errorf("scaleCount(4, 2) = %d, want 8", got)
	}
}

func TestAggregateStats(t *testing.T) {
	a := newStats()
	a.record(result{status: 200, latency: 10 * time.Millisecond})
	a.record(result{status: 500, latency: 20 * time.Millisecond})

	b := newStats()
	b.record(result{status: 200, latency: 30 * time.Millisecond})

	errRate, p95 := aggregateStats(map[string]*stats{"a": a, "b": b})

	if errRate != 1.0/3.0 {
		t.Errorf("errRate = %v, want 1/3", errRate)
	}
	if p95 != 30*time.Millisecond {
		t.Errorf("p95 = %v, want 30ms (highest of 3 latencies)", p95)
	}
}

func TestBreakingPointEstimateBracketed(t *testing.T) {
	results := []levelResult{
		{level: 1, breakFrac: 0},
		{level: 2, breakFrac: 0.4},
		{level: 4, breakFrac: 1},
		{level: 8, breakFrac: 1},
	}
	got := breakingPointEstimate(results)
	if !strings.Contains(got, "between 1.00x and 4.00x") {
		t.Errorf("estimate = %q, want it to bracket [1.00x, 4.00x]", got)
	}
}

func TestBreakingPointEstimateNeverBreaks(t *testing.T) {
	results := []levelResult{
		{level: 1, breakFrac: 0},
		{level: 2, breakFrac: 0},
	}
	got := breakingPointEstimate(results)
	if !strings.Contains(got, "didn't reach a reliable breaking point") {
		t.Errorf("estimate = %q, want a never-broke message", got)
	}
}

func TestBreakingPointEstimateAlwaysBreaks(t *testing.T) {
	results := []levelResult{
		{level: 1, breakFrac: 1},
		{level: 2, breakFrac: 1},
	}
	got := breakingPointEstimate(results)
	if !strings.Contains(got, "broke every trial") {
		t.Errorf("estimate = %q, want an always-broke message", got)
	}
}
