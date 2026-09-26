// Command loadtest simulates realistic mixed API traffic from a YAML config:
// any number of target endpoints, each hit concurrently at its own
// request rate, so a single run can model a real user's mix of calls
// (e.g. a hot GET, an occasional POST, a rare admin endpoint).
package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// requestSpec describes the HTTP request a target sends on every hit.
type requestSpec struct {
	method  string
	url     string
	headers map[string]string
	body    []byte
}

type result struct {
	status   int
	latency  time.Duration
	err      error
	bytesLen int64
}

type stats struct {
	mu          sync.Mutex
	latencies   []time.Duration
	statusCodes map[int]int
	errors      map[string]int
	bytesTotal  int64
	success     int64
	failed      int64
}

func newStats() *stats {
	return &stats{
		statusCodes: make(map[int]int),
		errors:      make(map[string]int),
	}
}

func (s *stats) record(r result) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.latencies = append(s.latencies, r.latency)
	s.bytesTotal += r.bytesLen
	if r.err != nil {
		s.failed++
		s.errors[r.err.Error()]++
		return
	}
	s.statusCodes[r.status]++
	if r.status >= 400 {
		s.failed++
		return
	}
	s.success++
}

func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(p / 100 * float64(len(sorted)))
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

func (s *stats) report(elapsed time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	total := s.success + s.failed
	sorted := make([]time.Duration, len(s.latencies))
	copy(sorted, s.latencies)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	var sum time.Duration
	for _, l := range sorted {
		sum += l
	}
	var avg time.Duration
	if len(sorted) > 0 {
		avg = sum / time.Duration(len(sorted))
	}

	fmt.Printf("  Total requests:   %d\n", total)
	fmt.Printf("  Successful:       %d\n", s.success)
	fmt.Printf("  Failed:           %d\n", s.failed)
	if elapsed > 0 {
		fmt.Printf("  Requests/sec:     %.2f\n", float64(total)/elapsed.Seconds())
	}
	fmt.Printf("  Total bytes read: %d\n", s.bytesTotal)
	if len(sorted) > 0 {
		fmt.Printf("  Latency min/avg/p50/p90/p95/p99/max: %s / %s / %s / %s / %s / %s / %s\n",
			sorted[0].Round(time.Microsecond),
			avg.Round(time.Microsecond),
			percentile(sorted, 50).Round(time.Microsecond),
			percentile(sorted, 90).Round(time.Microsecond),
			percentile(sorted, 95).Round(time.Microsecond),
			percentile(sorted, 99).Round(time.Microsecond),
			sorted[len(sorted)-1].Round(time.Microsecond))
	} else {
		fmt.Println("  no successful requests")
	}

	if len(s.statusCodes) > 0 {
		codes := make([]int, 0, len(s.statusCodes))
		for c := range s.statusCodes {
			codes = append(codes, c)
		}
		sort.Ints(codes)
		parts := make([]string, 0, len(codes))
		for _, c := range codes {
			parts = append(parts, fmt.Sprintf("%d=%d", c, s.statusCodes[c]))
		}
		fmt.Printf("  Status codes:     %s\n", strings.Join(parts, ", "))
	}

	if len(s.errors) > 0 {
		fmt.Println("  Errors:")
		for msg, count := range s.errors {
			fmt.Printf("    %s: %d\n", msg, count)
		}
	}
}

// rateLimiter is a simple token-bucket limiter with no external dependencies.
type rateLimiter struct {
	ticker *time.Ticker
}

func newRateLimiter(rps float64) *rateLimiter {
	if rps <= 0 {
		return nil
	}
	interval := time.Duration(float64(time.Second) / rps)
	if interval <= 0 {
		interval = time.Nanosecond
	}
	return &rateLimiter{ticker: time.NewTicker(interval)}
}

func (r *rateLimiter) wait(ctx context.Context) bool {
	if r == nil {
		return true
	}
	select {
	case <-r.ticker.C:
		return true
	case <-ctx.Done():
		return false
	}
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("loadtest", flag.ExitOnError)
	configPath := fs.String("config", "", "path to YAML simulation config (required)")
	metricsAddrFlag := fs.String("metrics-addr", "", "override metrics_addr from the config file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *configPath == "" {
		fs.Usage()
		return fmt.Errorf("-config is required")
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	if *metricsAddrFlag != "" {
		cfg.MetricsAddr = *metricsAddrFlag
	}

	var m *metrics
	if cfg.MetricsAddr != "" {
		reg := prometheus.NewRegistry()
		m = newMetrics(reg)
		serveMetrics(cfg.MetricsAddr, reg)
		fmt.Printf("Metrics:      http://%s/metrics\n", cfg.MetricsAddr)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if cfg.Duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.Duration)
		defer cancel()
	}

	fmt.Printf("Targets:      %d\n", len(cfg.Targets))
	for _, t := range cfg.Targets {
		fmt.Printf("  - %-20s %-6s %-40s %.1f req/s (c=%d)\n", t.name, t.spec.method, t.spec.url, t.rate, t.concurrency)
	}
	if cfg.Duration > 0 {
		fmt.Printf("Duration:     %s\n", cfg.Duration)
	} else {
		fmt.Println("Duration:     until interrupted (Ctrl+C)")
	}
	fmt.Println()

	start := time.Now()
	results := runSimulation(ctx, cfg, m)
	elapsed := time.Since(start)

	fmt.Println()
	fmt.Println("=== Load Test Results ===")
	for _, t := range cfg.Targets {
		fmt.Printf("\n--- %s (%s %s) ---\n", t.name, t.spec.method, t.spec.url)
		results[t.name].report(elapsed)
	}
	return nil
}

// runSimulation runs every target concurrently, each with its own worker
// pool and rate limiter, until ctx is done. It returns each target's stats
// keyed by name.
func runSimulation(ctx context.Context, cfg *simConfig, m *metrics) map[string]*stats {
	results := make(map[string]*stats, len(cfg.Targets))
	var wg sync.WaitGroup

	for _, t := range cfg.Targets {
		st := newStats()
		results[t.name] = st

		wg.Add(1)
		go func(t target, st *stats) {
			defer wg.Done()
			client := newClient(t.insecure, t.timeout, t.concurrency)
			limiter := newRateLimiter(t.rate)
			runTarget(ctx, client, t, limiter, st, m)
		}(t, st)
	}

	wg.Wait()
	return results
}

// runTarget runs t.concurrency workers against t's request spec, each
// gated by the shared rate limiter, until ctx is done.
func runTarget(ctx context.Context, client *http.Client, t target, limiter *rateLimiter, st *stats, m *metrics) {
	if m != nil {
		m.concurrency.WithLabelValues(t.name).Set(float64(t.concurrency))
		defer m.concurrency.WithLabelValues(t.name).Set(0)
	}

	var wg sync.WaitGroup
	for i := 0; i < t.concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				if !limiter.wait(ctx) {
					return
				}
				res := doRequest(ctx, client, t.spec)
				st.record(res)
				m.record(t.name, res)
			}
		}()
	}
	wg.Wait()
}

func newClient(insecure bool, timeout time.Duration, concurrency int) *http.Client {
	transport := &http.Transport{
		MaxIdleConns:        concurrency * 2,
		MaxIdleConnsPerHost: concurrency * 2,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: insecure},
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}
}

func doRequest(ctx context.Context, client *http.Client, spec requestSpec) result {
	var bodyReader io.Reader
	if len(spec.body) > 0 {
		bodyReader = strings.NewReader(string(spec.body))
	}

	req, err := http.NewRequestWithContext(ctx, spec.method, spec.url, bodyReader)
	if err != nil {
		return result{err: err}
	}
	for k, v := range spec.headers {
		req.Header.Set(k, v)
	}

	reqStart := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return result{latency: time.Since(reqStart), err: err}
	}
	defer resp.Body.Close()

	n, _ := io.Copy(io.Discard, resp.Body)
	latency := time.Since(reqStart)

	return result{status: resp.StatusCode, latency: latency, bytesLen: n}
}
