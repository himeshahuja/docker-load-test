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

func TestStatsSnapshotRoundTrip(t *testing.T) {
	s := newStats()
	s.record(result{status: 200, latency: 10 * time.Millisecond, bytesLen: 5})
	s.record(result{status: 500, latency: 20 * time.Millisecond})

	snap := s.snapshot()
	if snap.Success != 1 || snap.Failed != 1 {
		t.Errorf("snapshot success/failed = %d/%d, want 1/1", snap.Success, snap.Failed)
	}
	if snap.BytesTotal != 5 {
		t.Errorf("snapshot bytesTotal = %d, want 5", snap.BytesTotal)
	}
	if len(snap.Latencies) != 2 {
		t.Errorf("snapshot latencies = %v, want 2 entries", snap.Latencies)
	}
	if snap.StatusCodes[200] != 1 || snap.StatusCodes[500] != 1 {
		t.Errorf("snapshot statusCodes = %v, want {200:1, 500:1}", snap.StatusCodes)
	}

	// Mutating the live stats afterward must not affect the already-taken
	// snapshot (snapshot must copy, not alias).
	s.record(result{status: 200, latency: 1 * time.Millisecond})
	if len(snap.Latencies) != 2 {
		t.Errorf("snapshot aliased live stats: latencies = %v", snap.Latencies)
	}
}

func TestMergeInto(t *testing.T) {
	dst := make(map[string]*stats)
	node1 := map[string]statsSnapshot{
		"homepage": {Success: 3, Failed: 1, BytesTotal: 100, Latencies: []time.Duration{1 * time.Millisecond}, StatusCodes: map[int]int{200: 3, 500: 1}, Errors: map[string]int{}},
	}
	node2 := map[string]statsSnapshot{
		"homepage": {Success: 5, Failed: 0, BytesTotal: 200, Latencies: []time.Duration{2 * time.Millisecond, 3 * time.Millisecond}, StatusCodes: map[int]int{200: 5}, Errors: map[string]int{}},
	}

	mergeInto(dst, node1)
	mergeInto(dst, node2)

	st := dst["homepage"]
	if st == nil {
		t.Fatal("merged map missing \"homepage\" key")
	}
	if st.success != 8 {
		t.Errorf("merged success = %d, want 8", st.success)
	}
	if st.failed != 1 {
		t.Errorf("merged failed = %d, want 1", st.failed)
	}
	if st.bytesTotal != 300 {
		t.Errorf("merged bytesTotal = %d, want 300", st.bytesTotal)
	}
	if len(st.latencies) != 3 {
		t.Errorf("merged latencies = %v, want 3 entries", st.latencies)
	}
	if st.statusCodes[200] != 8 || st.statusCodes[500] != 1 {
		t.Errorf("merged statusCodes = %v, want {200:8, 500:1}", st.statusCodes)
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
