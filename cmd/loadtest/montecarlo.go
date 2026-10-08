package main

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// levelResult is one load level's outcome across all of its trials.
type levelResult struct {
	level     float64
	broke     int
	breakFrac float64
	sampleErr float64
	sampleP95 time.Duration
}

// runMonteCarlo runs cfg's whole simulation repeatedly at each configured
// rate multiplier ("level"), mc.trials times per level, and reports what
// fraction of trials breach the break thresholds at each level. Each trial
// runs for mc.trialDuration. Metrics (if configured) accumulate across all
// trials, since Prometheus counters are cumulative by design.
func runMonteCarlo(cfg *simConfig, m *metrics) {
	mc := cfg.MonteCarlo

	fmt.Printf("Monte Carlo:  %d trial(s) x %s per level, levels=%v\n", mc.trials, mc.trialDuration, mc.levels)
	fmt.Printf("Break on:     error rate > %.1f%%", mc.breakErrorRate*100)
	if mc.breakP95Latency > 0 {
		fmt.Printf(", p95 latency > %s", mc.breakP95Latency)
	}
	fmt.Println()
	fmt.Println()

	var results []levelResult

	for _, level := range mc.levels {
		scaled := scaleConfig(cfg, level)

		var broke int
		var lastErrRate float64
		var lastP95 time.Duration
		for trial := 0; trial < mc.trials; trial++ {
			ctx, cancel := context.WithTimeout(context.Background(), mc.trialDuration)
			trialResults := runSimulation(ctx, scaled, m)
			cancel()

			errRate, p95 := aggregateStats(trialResults)
			lastErrRate, lastP95 = errRate, p95
			if errRate > mc.breakErrorRate || (mc.breakP95Latency > 0 && p95 > mc.breakP95Latency) {
				broke++
			}
		}

		lr := levelResult{
			level:     level,
			broke:     broke,
			breakFrac: float64(broke) / float64(mc.trials),
			sampleErr: lastErrRate,
			sampleP95: lastP95,
		}
		results = append(results, lr)
		fmt.Printf("[level=%.2fx] broke %d/%d trials (%.0f%%) — last trial: error_rate=%.1f%% p95=%s\n",
			lr.level, lr.broke, mc.trials, lr.breakFrac*100, lr.sampleErr*100, lr.sampleP95.Round(time.Millisecond))
	}

	fmt.Println()
	fmt.Println("=== Monte Carlo Breaking Point Estimate ===")
	fmt.Println(breakingPointEstimate(results))
}

// scaleConfig returns a copy of cfg with every target's and flow's rate
// AND concurrency multiplied by factor. Both must scale together: rate
// alone is capped by however many workers/virtual users can be in flight,
// so scaling only rate would plateau at the worker pool's ceiling instead
// of actually raising load. Targets/flows are value types, so copying the
// slices and adjusting these two fields is enough.
func scaleConfig(cfg *simConfig, factor float64) *simConfig {
	scaled := &simConfig{
		Duration:    cfg.Duration,
		MetricsAddr: cfg.MetricsAddr,
	}
	for _, t := range cfg.Targets {
		t.rate *= factor
		t.concurrency = scaleCount(t.concurrency, factor)
		scaled.Targets = append(scaled.Targets, t)
	}
	for _, f := range cfg.Flows {
		f.rate *= factor
		f.concurrency = scaleCount(f.concurrency, factor)
		scaled.Flows = append(scaled.Flows, f)
	}
	return scaled
}

// scaleCount multiplies a worker/concurrency count by factor, rounding to
// the nearest int and never going below 1.
func scaleCount(n int, factor float64) int {
	scaled := int(float64(n)*factor + 0.5)
	if scaled < 1 {
		scaled = 1
	}
	return scaled
}

// aggregateStats combines every target's/flow step's stats from one trial
// into a single error rate and p95 latency across all traffic.
func aggregateStats(results map[string]*stats) (errorRate float64, p95 time.Duration) {
	var totalSuccess, totalFailed int64
	var allLatencies []time.Duration

	for _, st := range results {
		st.mu.Lock()
		totalSuccess += st.success
		totalFailed += st.failed
		allLatencies = append(allLatencies, st.latencies...)
		st.mu.Unlock()
	}

	total := totalSuccess + totalFailed
	if total > 0 {
		errorRate = float64(totalFailed) / float64(total)
	}

	sort.Slice(allLatencies, func(i, j int) bool { return allLatencies[i] < allLatencies[j] })
	p95 = percentile(allLatencies, 95)
	return
}

// breakingPointEstimate summarizes results into a human-readable estimate:
// the highest level that passed every trial and the lowest level that broke
// every trial bracket the true breaking point. results must be in
// ascending level order (as produced by runMonteCarlo, iterating mc.levels
// in the order given).
func breakingPointEstimate(results []levelResult) string {
	var lastAllPass, firstAllBreak float64
	haveLastAllPass, haveFirstAllBreak := false, false

	for _, r := range results {
		if r.breakFrac == 0 {
			lastAllPass = r.level
			haveLastAllPass = true
		}
		if r.breakFrac == 1 && !haveFirstAllBreak {
			firstAllBreak = r.level
			haveFirstAllBreak = true
		}
	}

	switch {
	case !haveFirstAllBreak && !haveLastAllPass:
		return "No level passed every trial or broke every trial — results were mixed at every level tested."
	case !haveFirstAllBreak:
		return fmt.Sprintf("No level broke in every trial — the configured levels didn't reach a reliable breaking point.\nEvery trial passed through at least %.2fx configured load.", lastAllPass)
	case !haveLastAllPass:
		return fmt.Sprintf("Every level broke in at least one trial; %.2fx configured load broke every trial.", firstAllBreak)
	default:
		return fmt.Sprintf("Breaking point estimate: between %.2fx and %.2fx configured load\n(%.2fx passed every trial; %.2fx broke every trial)",
			lastAllPass, firstAllBreak, lastAllPass, firstAllBreak)
	}
}
