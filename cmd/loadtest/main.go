// Command loadtest is a simple concurrent HTTP load testing tool.
package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

type headerFlags map[string]string

func (h headerFlags) String() string {
	var parts []string
	for k, v := range h {
		parts = append(parts, k+": "+v)
	}
	return strings.Join(parts, ", ")
}

func (h headerFlags) Set(value string) error {
	parts := strings.SplitN(value, ":", 2)
	if len(parts) != 2 {
		return fmt.Errorf("invalid header %q, expected \"Key: Value\"", value)
	}
	h[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
	return nil
}

type config struct {
	url         string
	method      string
	body        string
	bodyFile    string
	headers     headerFlags
	concurrency int
	requests    int
	duration    time.Duration
	rate        float64
	timeout     time.Duration
	insecure    bool
	metricsAddr string

	ramp           bool
	rampStart      int
	rampStep       int
	rampMaxC       int
	rampInterval   time.Duration
	breakErrorRate float64
	breakLatency   time.Duration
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

// summary returns the total request count, error rate (0-1), and p95 latency
// observed so far. It's used by ramp mode to decide whether a step broke.
func (s *stats) summary() (total int64, errorRate float64, p95 time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	total = s.success + s.failed
	if total > 0 {
		errorRate = float64(s.failed) / float64(total)
	}

	sorted := make([]time.Duration, len(s.latencies))
	copy(sorted, s.latencies)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	p95 = percentile(sorted, 95)
	return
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

	fmt.Println()
	fmt.Println("=== Load Test Results ===")
	fmt.Printf("Total requests:   %d\n", total)
	fmt.Printf("Successful:       %d\n", s.success)
	fmt.Printf("Failed:           %d\n", s.failed)
	fmt.Printf("Total time:       %s\n", elapsed.Round(time.Millisecond))
	if elapsed > 0 {
		fmt.Printf("Requests/sec:     %.2f\n", float64(total)/elapsed.Seconds())
	}
	fmt.Printf("Total bytes read: %d\n", s.bytesTotal)
	fmt.Println()
	fmt.Println("Latency:")
	if len(sorted) > 0 {
		fmt.Printf("  min:  %s\n", sorted[0].Round(time.Microsecond))
		fmt.Printf("  avg:  %s\n", avg.Round(time.Microsecond))
		fmt.Printf("  p50:  %s\n", percentile(sorted, 50).Round(time.Microsecond))
		fmt.Printf("  p90:  %s\n", percentile(sorted, 90).Round(time.Microsecond))
		fmt.Printf("  p95:  %s\n", percentile(sorted, 95).Round(time.Microsecond))
		fmt.Printf("  p99:  %s\n", percentile(sorted, 99).Round(time.Microsecond))
		fmt.Printf("  max:  %s\n", sorted[len(sorted)-1].Round(time.Microsecond))
	} else {
		fmt.Println("  no successful requests")
	}

	if len(s.statusCodes) > 0 {
		fmt.Println()
		fmt.Println("Status codes:")
		codes := make([]int, 0, len(s.statusCodes))
		for c := range s.statusCodes {
			codes = append(codes, c)
		}
		sort.Ints(codes)
		for _, c := range codes {
			fmt.Printf("  %d: %d\n", c, s.statusCodes[c])
		}
	}

	if len(s.errors) > 0 {
		fmt.Println()
		fmt.Println("Errors:")
		for msg, count := range s.errors {
			fmt.Printf("  %s: %d\n", msg, count)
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
	cfg := config{headers: headerFlags{}}
	fs := newFlagSet(&cfg)
	if err := fs.Parse(args); err != nil {
		return err
	}

	if cfg.url == "" {
		fs.Usage()
		return fmt.Errorf("-url is required")
	}
	if cfg.concurrency <= 0 {
		return fmt.Errorf("-c must be greater than 0")
	}

	body := []byte(cfg.body)
	if cfg.bodyFile != "" {
		data, err := os.ReadFile(cfg.bodyFile)
		if err != nil {
			return fmt.Errorf("reading body file: %w", err)
		}
		body = data
	}

	client := newClient(cfg)

	var m *metrics
	if cfg.metricsAddr != "" {
		reg := prometheus.NewRegistry()
		m = newMetrics(reg)
		serveMetrics(cfg.metricsAddr, reg)
		fmt.Printf("Metrics:      http://%s/metrics\n", cfg.metricsAddr)
	}

	if cfg.ramp {
		return runRamp(client, cfg, body, m)
	}

	if cfg.requests <= 0 && cfg.duration <= 0 {
		return fmt.Errorf("either -n (requests) or -duration must be set")
	}

	limiter := newRateLimiter(cfg.rate)

	var ctx context.Context
	var cancel context.CancelFunc
	if cfg.duration > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), cfg.duration)
	} else {
		ctx, cancel = context.WithCancel(context.Background())
	}
	defer cancel()

	fmt.Printf("Target:       %s %s\n", cfg.method, cfg.url)
	fmt.Printf("Concurrency:  %d\n", cfg.concurrency)
	if cfg.requests > 0 {
		fmt.Printf("Requests:     %d\n", cfg.requests)
	}
	if cfg.duration > 0 {
		fmt.Printf("Duration:     %s\n", cfg.duration)
	}
	if cfg.rate > 0 {
		fmt.Printf("Rate limit:   %.2f req/s\n", cfg.rate)
	}
	fmt.Println()

	start := time.Now()
	st := executeLoad(ctx, client, cfg, body, cfg.concurrency, limiter, int64(cfg.requests), m)
	elapsed := time.Since(start)

	st.report(elapsed)
	return nil
}

func newClient(cfg config) *http.Client {
	transport := &http.Transport{
		MaxIdleConns:        cfg.concurrency * 2,
		MaxIdleConnsPerHost: cfg.concurrency * 2,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: cfg.insecure},
	}
	return &http.Client{
		Transport: transport,
		Timeout:   cfg.timeout,
	}
}

// executeLoad runs concurrency workers against cfg.url until ctx is done or,
// if maxRequests > 0, that many requests have been sent. Results are recorded
// into the returned stats.
func executeLoad(ctx context.Context, client *http.Client, cfg config, body []byte, concurrency int, limiter *rateLimiter, maxRequests int64, m *metrics) *stats {
	st := newStats()
	unlimited := maxRequests <= 0
	remaining := maxRequests

	if m != nil {
		m.concurrency.Set(float64(concurrency))
		defer m.concurrency.Set(0)
	}

	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if ctx.Err() != nil {
					return
				}
				if !unlimited {
					if atomic.AddInt64(&remaining, -1) < 0 {
						return
					}
				}
				if !limiter.wait(ctx) {
					return
				}
				res := doRequest(ctx, client, cfg, body)
				st.record(res)
				m.record(res)
			}
		}()
	}
	wg.Wait()
	return st
}

func doRequest(ctx context.Context, client *http.Client, cfg config, body []byte) result {
	var bodyReader io.Reader
	if len(body) > 0 {
		bodyReader = strings.NewReader(string(body))
	}

	req, err := http.NewRequestWithContext(ctx, cfg.method, cfg.url, bodyReader)
	if err != nil {
		return result{err: err}
	}
	for k, v := range cfg.headers {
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
