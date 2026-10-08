package main

import (
	"errors"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestMetricsRecordOutcomes(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := newMetrics(reg)

	m.record("homepage", result{status: 200, latency: time.Millisecond})
	m.record("homepage", result{status: 500, latency: time.Millisecond})
	m.record("homepage", result{err: errors.New("boom"), latency: time.Millisecond})
	m.record("journey.login", result{status: 200, assertFailed: true, latency: time.Millisecond})

	cases := []struct {
		target, outcome string
		want            float64
	}{
		{"homepage", "success", 1},
		{"homepage", "error_status", 1},
		{"homepage", "error_transport", 1},
		{"journey.login", "assertion_failed", 1},
	}
	for _, tc := range cases {
		got := testutil.ToFloat64(m.requestsTotal.WithLabelValues(tc.target, tc.outcome))
		if got != tc.want {
			t.Errorf("requests_total{target=%q,outcome=%q} = %v, want %v", tc.target, tc.outcome, got, tc.want)
		}
	}
}

func TestMetricsNilIsNoOp(t *testing.T) {
	var m *metrics
	// Must not panic.
	m.record("x", result{status: 200})
}

func TestMetricsFlowActiveUsers(t *testing.T) {
	reg := prometheus.NewRegistry()
	m := newMetrics(reg)

	m.flowActiveUsers.WithLabelValues("journey").Inc()
	m.flowActiveUsers.WithLabelValues("journey").Inc()
	m.flowActiveUsers.WithLabelValues("journey").Dec()

	got := testutil.ToFloat64(m.flowActiveUsers.WithLabelValues("journey"))
	if got != 1 {
		t.Errorf("flow_active_users = %v, want 1", got)
	}
}
