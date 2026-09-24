package main

import (
	"fmt"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// metrics holds the Prometheus collectors updated by a load test run. It is
// safe for concurrent use by worker goroutines.
type metrics struct {
	requestsTotal   *prometheus.CounterVec
	requestDuration prometheus.Histogram
	bytesTotal      prometheus.Counter
	concurrency     prometheus.Gauge
	rampLevel       prometheus.Gauge
}

// newMetrics creates and registers the collectors on a fresh registry so
// that repeated calls (e.g. in tests) don't panic on duplicate registration.
func newMetrics(reg *prometheus.Registry) *metrics {
	m := &metrics{
		requestsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "loadtest",
			Name:      "requests_total",
			Help:      "Total number of requests, labeled by outcome.",
		}, []string{"outcome"}),
		requestDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Namespace: "loadtest",
			Name:      "request_duration_seconds",
			Help:      "Request latency in seconds.",
			Buckets:   prometheus.DefBuckets,
		}),
		bytesTotal: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "loadtest",
			Name:      "response_bytes_total",
			Help:      "Total bytes read from responses.",
		}),
		concurrency: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "loadtest",
			Name:      "concurrency",
			Help:      "Number of concurrent workers currently running.",
		}),
		rampLevel: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "loadtest",
			Name:      "ramp_level",
			Help:      "Current concurrency step in ramp mode (0 outside ramp mode).",
		}),
	}
	reg.MustRegister(m.requestsTotal, m.requestDuration, m.bytesTotal, m.concurrency, m.rampLevel)
	return m
}

// record updates the collectors for a single completed request. outcome is
// "success", "error_status" (non-2xx/3xx), or "error_transport".
func (m *metrics) record(r result) {
	if m == nil {
		return
	}
	m.requestDuration.Observe(r.latency.Seconds())
	m.bytesTotal.Add(float64(r.bytesLen))

	switch {
	case r.err != nil:
		m.requestsTotal.WithLabelValues("error_transport").Inc()
	case r.status >= 400:
		m.requestsTotal.WithLabelValues("error_status").Inc()
	default:
		m.requestsTotal.WithLabelValues("success").Inc()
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
