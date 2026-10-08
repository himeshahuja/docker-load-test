package main

import (
	"fmt"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// metrics holds the Prometheus collectors updated by a simulation run,
// labeled by target so a mixed-traffic run can be broken down per API (or
// per flow step, as "<flow>.<step>") in Grafana. Safe for concurrent use by
// worker goroutines.
type metrics struct {
	requestsTotal   *prometheus.CounterVec
	requestDuration *prometheus.HistogramVec
	bytesTotal      *prometheus.CounterVec
	concurrency     *prometheus.GaugeVec
	flowActiveUsers *prometheus.GaugeVec
}

func newMetrics(reg *prometheus.Registry) *metrics {
	m := &metrics{
		requestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "loadtest",
			Name:      "requests_total",
			Help:      "Total number of requests, labeled by target and outcome.",
		}, []string{"target", "outcome"}),
		requestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "loadtest",
			Name:      "request_duration_seconds",
			Help:      "Request latency in seconds, labeled by target.",
			Buckets:   prometheus.DefBuckets,
		}, []string{"target"}),
		bytesTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "loadtest",
			Name:      "response_bytes_total",
			Help:      "Total bytes read from responses, labeled by target.",
		}, []string{"target"}),
		concurrency: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "loadtest",
			Name:      "concurrency",
			Help:      "Number of concurrent workers currently running per target.",
		}, []string{"target"}),
		flowActiveUsers: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "loadtest",
			Name:      "flow_active_users",
			Help:      "Number of virtual users currently mid-flow, per flow.",
		}, []string{"flow"}),
	}
	reg.MustRegister(m.requestsTotal, m.requestDuration, m.bytesTotal, m.concurrency, m.flowActiveUsers)
	return m
}

// record updates the collectors for a single completed request against the
// named target (or "<flow>.<step>"). outcome is "success",
// "error_status" (non-2xx/3xx), "error_transport", or "assertion_failed"
// (an expect_status mismatch on an otherwise-successful response).
func (m *metrics) record(targetName string, r result) {
	if m == nil {
		return
	}
	m.requestDuration.WithLabelValues(targetName).Observe(r.latency.Seconds())
	m.bytesTotal.WithLabelValues(targetName).Add(float64(r.bytesLen))

	switch {
	case r.err != nil:
		m.requestsTotal.WithLabelValues(targetName, "error_transport").Inc()
	case r.assertFailed:
		m.requestsTotal.WithLabelValues(targetName, "assertion_failed").Inc()
	case r.status >= 400:
		m.requestsTotal.WithLabelValues(targetName, "error_status").Inc()
	default:
		m.requestsTotal.WithLabelValues(targetName, "success").Inc()
	}
}

// serveMetrics starts a background HTTP server exposing the registry on
// /metrics at addr. It returns immediately; serve errors other than the
// server being shut down are printed to stderr.
func serveMetrics(addr string, reg *prometheus.Registry) {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	srv := &http.Server{Addr: addr, Handler: mux}
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Println("metrics server error:", err)
		}
	}()
}
