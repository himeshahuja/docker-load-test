package main

import (
	"context"
	"math/rand"
	"net/http"
	"sync"
	"time"
)

// think returns a random duration in [thinkMin, thinkMax]. If thinkMax <=
// thinkMin (including the common case of both zero), it returns thinkMin.
func (s flowStep) think() time.Duration {
	if s.thinkMax <= s.thinkMin {
		return s.thinkMin
	}
	delta := s.thinkMax - s.thinkMin
	return s.thinkMin + time.Duration(rand.Int63n(int64(delta)+1))
}

// runSimulation runs every target and every flow concurrently, each with
// its own client/worker pool, until ctx is done. It returns stats keyed by
// target name for targets, and "<flow>.<step>" for flow steps.
func runSimulation(ctx context.Context, cfg *simConfig, m *metrics) map[string]*stats {
	results := make(map[string]*stats)
	var wg sync.WaitGroup

	for _, t := range cfg.Targets {
		st := newStats()
		results[t.name] = st

		wg.Add(1)
		go func(t target, st *stats) {
			defer wg.Done()
			client := newClient(t.insecure, t.timeout, t.concurrency)
			p := newPacer(ctx, t.rate, t.jitter)
			runTarget(ctx, client, t, p, st, m)
		}(t, st)
	}

	for _, f := range cfg.Flows {
		for _, step := range f.steps {
			results[f.name+"."+step.name] = newStats()
		}

		wg.Add(1)
		go func(f flow) {
			defer wg.Done()
			client := newClient(f.insecure, f.timeout, f.concurrency)
			runFlow(ctx, client, f, results, m)
		}(f)
	}

	wg.Wait()
	return results
}

// runTarget runs t.concurrency workers against t's request spec, each
// gated by the shared pacer, until ctx is done.
func runTarget(ctx context.Context, client *http.Client, t target, p *pacer, st *stats, m *metrics) {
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
				if !p.wait(ctx) {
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

// runFlow starts new virtual users at f's pace (bounded by f.concurrency
// concurrently in flight), each running the flow's steps in order, until
// ctx is done.
func runFlow(ctx context.Context, client *http.Client, f flow, results map[string]*stats, m *metrics) {
	p := newPacer(ctx, f.rate, f.jitter)
	sem := make(chan struct{}, f.concurrency)
	var wg sync.WaitGroup

	for {
		if ctx.Err() != nil {
			break
		}
		if !p.wait(ctx) {
			break
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			if m != nil {
				m.flowActiveUsers.WithLabelValues(f.name).Inc()
				defer m.flowActiveUsers.WithLabelValues(f.name).Dec()
			}
			runVirtualUser(ctx, client, f, results, m)
		}()
	}
	wg.Wait()
}

// runVirtualUser executes one pass through f's steps in order, sleeping a
// randomized think-time before each, recording per-step results.
func runVirtualUser(ctx context.Context, client *http.Client, f flow, results map[string]*stats, m *metrics) {
	for _, step := range f.steps {
		if ctx.Err() != nil {
			return
		}
		if wait := step.think(); wait > 0 {
			t := time.NewTimer(wait)
			select {
			case <-t.C:
			case <-ctx.Done():
				t.Stop()
				return
			}
		}

		res := doRequest(ctx, client, step.spec)
		key := f.name + "." + step.name
		results[key].record(res)
		m.record(key, res)
	}
}
