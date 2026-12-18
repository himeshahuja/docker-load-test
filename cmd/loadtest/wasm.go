//go:build js && wasm

// The WebAssembly entry point behind the demo page (web/). It runs the same
// config parser, pacer, worker pools, flows, Prometheus metrics, Monte Carlo
// search and report printer as the CLI. Only two things differ: requests go
// to a simulated server inside the page instead of the network, and
// body_file payloads come from memory. The page reads the program's stdout
// and gathers its Prometheus registry, as the Grafana dashboard would.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"syscall/js"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// The longest run the page allows, so a typo can't keep a tab busy for an hour.
const (
	maxDuration      = 60 * time.Second
	maxMonteCarloRun = 120 * time.Second
)

// simServer is a small model of a web server: a fixed pool of workers, a
// bounded queue in front of them, and a service time per request that
// depends on the endpoint. A request that finds the queue full is refused
// with 503 at once; one that waits past the client's timeout is cancelled.
type simServer struct {
	workers chan struct{}
	queue   chan struct{}
	service time.Duration
	failure float64
}

// Relative cost of each path, so writes and checkouts are slower than reads.
var pathCost = []struct {
	prefix string
	cost   float64
}{
	{"/upload", 4}, {"/checkout", 3}, {"/login", 2}, {"/search", 1.5},
}

func newSimServer(workers, queue int, service time.Duration, failure float64) *simServer {
	return &simServer{
		workers: make(chan struct{}, max(workers, 1)),
		queue:   make(chan struct{}, max(queue, 0)+max(workers, 1)),
		service: service,
		failure: failure,
	}
}

func (s *simServer) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	if req.Body != nil {
		_, _ = io.Copy(io.Discard, req.Body)
		req.Body.Close()
	}
	select {
	case s.queue <- struct{}{}:
	default:
		return respond(req, http.StatusServiceUnavailable, "queue full\n"), nil
	}
	select {
	case s.workers <- struct{}{}:
	case <-ctx.Done():
		<-s.queue
		return nil, ctx.Err()
	}
	defer func() { <-s.workers; <-s.queue }()

	cost := 1.0
	for _, p := range pathCost {
		if strings.HasPrefix(req.URL.Path, p.prefix) {
			cost = p.cost
			break
		}
	}
	// Log-normal service time around the mean, as real request latencies tend to be.
	d := time.Duration(float64(s.service) * cost * math.Exp(rand.NormFloat64()*0.35-0.06))
	t := time.NewTimer(d)
	select {
	case <-t.C:
	case <-ctx.Done():
		t.Stop()
		return nil, ctx.Err()
	}
	if rand.Float64() < s.failure {
		return respond(req, http.StatusInternalServerError, "internal error\n"), nil
	}
	return respond(req, http.StatusOK, `{"ok":true}`+"\n"), nil
}

func respond(req *http.Request, status int, body string) *http.Response {
	return &http.Response{
		StatusCode:    status,
		Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        http.Header{"Content-Type": {"application/json"}},
		Body:          io.NopCloser(strings.NewReader(body)),
		ContentLength: int64(len(body)),
		Request:       req,
	}
}

// One labelled series of the registry, flattened for the page.
type series struct {
	Name    string            `json:"name"`
	Labels  map[string]string `json:"labels"`
	Value   float64           `json:"value"`
	Count   uint64            `json:"count,omitempty"`
	Sum     float64           `json:"sum,omitempty"`
	Buckets [][2]float64      `json:"buckets,omitempty"`
}

var (
	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc = func() {}
	reg     *prometheus.Registry
	started time.Time
)

func gather() string {
	mu.Lock()
	r, t0 := reg, started
	mu.Unlock()
	out := struct {
		T      float64  `json:"t"`
		Series []series `json:"series"`
	}{T: time.Since(t0).Seconds()}
	if r != nil {
		fams, _ := r.Gather()
		for _, f := range fams {
			for _, m := range f.GetMetric() {
				s := series{Name: f.GetName(), Labels: map[string]string{}}
				for _, l := range m.GetLabel() {
					s.Labels[l.GetName()] = l.GetValue()
				}
				switch {
				case m.Counter != nil:
					s.Value = m.Counter.GetValue()
				case m.Gauge != nil:
					s.Value = m.Gauge.GetValue()
				case m.Histogram != nil:
					s.Count, s.Sum = m.Histogram.GetSampleCount(), m.Histogram.GetSampleSum()
					for _, b := range m.Histogram.GetBucket() {
						s.Buckets = append(s.Buckets, [2]float64{b.GetUpperBound(), float64(b.GetCumulativeCount())})
					}
				}
				out.Series = append(out.Series, s)
			}
		}
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// start parses the config and runs it in the background. It returns an
// error message, or "" once the run has started; stdout carries the
// program's own output, and loadtestDone(error) is called at the end.
func start(yamlText string, server map[string]float64, files map[string]string) string {
	mu.Lock()
	defer mu.Unlock()
	if running {
		return "a run is already in progress"
	}
	readFile = func(p string) ([]byte, error) {
		if b, ok := files[filepath.Clean(p)]; ok {
			return []byte(b), nil
		}
		return nil, fmt.Errorf("open %s: no such file (the demo has payloads/login.json, payloads/checkout.json and payloads/upload.json)", p)
	}
	cfg, err := parseConfig([]byte(yamlText), ".")
	if err != nil {
		return "loading config: " + err.Error()
	}

	srv := newSimServer(int(server["workers"]), int(server["queue"]),
		time.Duration(server["serviceMs"]*float64(time.Millisecond)), server["failure"])
	newTransport = func(bool, int) http.RoundTripper { return srv }

	if cfg.MetricsAddr != "" {
		fmt.Printf("Metrics:      gathered in the page (metrics_addr %s is not served in the browser)\n", cfg.MetricsAddr)
	}
	reg = prometheus.NewRegistry()
	m := newMetrics(reg)
	started = time.Now()
	running = true

	if mc := cfg.MonteCarlo; mc != nil {
		total := time.Duration(mc.trials*len(mc.levels)) * mc.trialDuration
		if total > maxMonteCarloRun {
			running = false
			return fmt.Sprintf("monte_carlo would run for %s (trials x levels x trial_duration); the page allows up to %s", total, maxMonteCarloRun)
		}
		cancel = func() {}
		go func() {
			runMonteCarlo(cfg, m)
			finish("")
		}()
		return ""
	}

	if cfg.Duration <= 0 || cfg.Duration > maxDuration {
		fmt.Printf("Duration:     capped at %s in the browser\n", maxDuration)
		cfg.Duration = maxDuration
	}
	ctx, c := context.WithTimeout(context.Background(), cfg.Duration)
	cancel = c
	go func() {
		printPlan(cfg)
		t0 := time.Now()
		results := runSimulation(ctx, cfg, m)
		printReport(cfg, results, time.Since(t0))
		c()
		finish("")
	}()
	return ""
}

func finish(errText string) {
	mu.Lock()
	running = false
	mu.Unlock()
	if done := js.Global().Get("loadtestDone"); done.Type() == js.TypeFunction {
		done.Invoke(errText)
	}
}

func main() {
	api := js.Global().Get("Object").New()
	api.Set("start", js.FuncOf(func(_ js.Value, args []js.Value) any {
		server := map[string]float64{}
		for _, k := range []string{"workers", "queue", "serviceMs", "failure"} {
			server[k] = args[1].Get(k).Float()
		}
		files := map[string]string{}
		keys := js.Global().Get("Object").Call("keys", args[2])
		for i := 0; i < keys.Length(); i++ {
			k := keys.Index(i).String()
			files[filepath.Clean(k)] = args[2].Get(k).String()
		}
		return start(args[0].String(), server, files)
	}))
	api.Set("stop", js.FuncOf(func(js.Value, []js.Value) any {
		mu.Lock()
		c := cancel
		mu.Unlock()
		c()
		return nil
	}))
	api.Set("gather", js.FuncOf(func(js.Value, []js.Value) any { return gather() }))
	js.Global().Set("loadtest", api)
	if ready := js.Global().Get("loadtestReady"); ready.Type() == js.TypeFunction {
		ready.Invoke()
	}
	select {}
}
