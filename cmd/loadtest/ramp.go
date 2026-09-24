package main

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// runRamp steps concurrency up over time, running each step for
// cfg.rampInterval, until the observed error rate or p95 latency crosses the
// configured break thresholds or cfg.rampMaxC is reached.
func runRamp(client *http.Client, cfg config, body []byte, m *metrics) error {
	limiter := newRateLimiter(cfg.rate)
	if m != nil {
		defer m.rampLevel.Set(0)
	}

	fmt.Printf("Target:         %s %s\n", cfg.method, cfg.url)
	fmt.Printf("Ramp:           %d -> %d, step %d, %s per step\n", cfg.rampStart, cfg.rampMaxC, cfg.rampStep, cfg.rampInterval)
	fmt.Printf("Break on:       error rate > %.1f%%", cfg.breakErrorRate*100)
	if cfg.breakLatency > 0 {
		fmt.Printf(", p95 latency > %s", cfg.breakLatency)
	}
	fmt.Println()
	fmt.Println()

	var broke bool
	var lastGood int
	var breakLevel int
	var breakErrorRate float64
	var breakP95 time.Duration

	for level := cfg.rampStart; level <= cfg.rampMaxC; level += cfg.rampStep {
		if m != nil {
			m.rampLevel.Set(float64(level))
		}
		ctx, cancel := context.WithTimeout(context.Background(), cfg.rampInterval)
		start := time.Now()
		st := executeLoad(ctx, client, cfg, body, level, limiter, 0, m)
		elapsed := time.Since(start)
		cancel()

		total, errorRate, p95 := st.summary()
		rps := float64(0)
		if elapsed > 0 {
			rps = float64(total) / elapsed.Seconds()
		}

		fmt.Printf("[c=%-5d] requests=%-6d rps=%-8.1f error_rate=%-6.1f%% p95=%s\n",
			level, total, rps, errorRate*100, p95.Round(time.Millisecond))

		if errorRate > cfg.breakErrorRate || (cfg.breakLatency > 0 && p95 > cfg.breakLatency) {
			broke = true
			breakLevel = level
			breakErrorRate = errorRate
			breakP95 = p95
			break
		}
		lastGood = level
	}

	fmt.Println()
	if broke {
		fmt.Println("=== Breaking Point Found ===")
		fmt.Printf("Broke at concurrency: %d\n", breakLevel)
		fmt.Printf("Error rate:           %.1f%%\n", breakErrorRate*100)
		fmt.Printf("p95 latency:          %s\n", breakP95.Round(time.Millisecond))
		fmt.Printf("Last healthy level:   %d\n", lastGood)
	} else {
		fmt.Println("=== Ramp Complete ===")
		fmt.Printf("Reached max concurrency (%d) without crossing break thresholds.\n", cfg.rampMaxC)
	}
	return nil
}
