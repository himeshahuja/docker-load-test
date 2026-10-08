package main

import (
	"errors"
	"testing"
	"time"
)

func TestStatsRecordSuccessAndFailure(t *testing.T) {
	s := newStats()

	s.record(result{status: 200, latency: 10 * time.Millisecond})
	s.record(result{status: 201, latency: 20 * time.Millisecond})
	s.record(result{status: 500, latency: 5 * time.Millisecond})
	s.record(result{err: errors.New("boom"), latency: 1 * time.Millisecond})
	s.record(result{status: 200, assertFailed: true, latency: 2 * time.Millisecond})

	if s.success != 2 {
		t.Errorf("success = %d, want 2", s.success)
	}
	if s.failed != 3 {
		t.Errorf("failed = %d, want 3", s.failed)
	}
	if s.statusCodes[200] != 2 {
		t.Errorf("statusCodes[200] = %d, want 2 (one success, one assertion failure)", s.statusCodes[200])
	}
	if s.errors["boom"] != 1 {
		t.Errorf("errors[boom] = %d, want 1", s.errors["boom"])
	}
	if s.errors["unexpected status 200"] != 1 {
		t.Errorf("errors[unexpected status 200] = %d, want 1", s.errors["unexpected status 200"])
	}
}

func TestPercentile(t *testing.T) {
	sorted := []time.Duration{
		1 * time.Millisecond,
		2 * time.Millisecond,
		3 * time.Millisecond,
		4 * time.Millisecond,
		5 * time.Millisecond,
	}
	if got := percentile(sorted, 0); got != 1*time.Millisecond {
		t.Errorf("p0 = %v, want 1ms", got)
	}
	if got := percentile(sorted, 100); got != 5*time.Millisecond {
		t.Errorf("p100 = %v, want 5ms", got)
	}
	if got := percentile(nil, 95); got != 0 {
		t.Errorf("percentile of empty slice = %v, want 0", got)
	}
}
