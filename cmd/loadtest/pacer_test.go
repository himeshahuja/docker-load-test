package main

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPacerNilIsUnlimited(t *testing.T) {
	var p *pacer
	if !p.wait(context.Background()) {
		t.Error("nil pacer should never block")
	}
}

func TestPacerRespectsContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	p := newPacer(ctx, 1, 0) // 1 req/sec => next tick ~1s away
	cancel()
	// wait must be called with the same (cancelled) ctx: once the pacer's
	// dispatcher goroutine has stopped, nothing will ever write to its
	// channel again, so waiting on an unrelated, live context would hang.
	if p.wait(ctx) {
		t.Error("expected wait to return false once the pacer's context is cancelled")
	}
}

// TestPacerSharesRateAcrossWorkers guards against the bug where each worker
// got its own independent timer instead of reading from one shared budget,
// which silently multiplied the effective rate by the worker count.
func TestPacerSharesRateAcrossWorkers(t *testing.T) {
	const rps = 50.0
	const workers = 10
	const runFor = 300 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), runFor)
	defer cancel()

	p := newPacer(ctx, rps, 0)

	var count int64
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p.wait(ctx) {
				atomic.AddInt64(&count, 1)
			}
		}()
	}
	wg.Wait()

	want := rps * runFor.Seconds()
	got := float64(count)
	// Generous tolerance for scheduling jitter in CI, but tight enough to
	// catch an N-times-too-fast regression (10 workers would give ~10x).
	if got < want*0.5 || got > want*2 {
		t.Errorf("got %v requests across %d workers in %v, want ~%v (rate should not scale with worker count)", got, workers, runFor, want)
	}
}

func TestPacerJitterStaysWithinBounds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := newPacer(ctx, 100, 0.5) // 10ms interval, +/-50%
	for i := 0; i < 100; i++ {
		d := p.next(10 * time.Millisecond)
		if d < 5*time.Millisecond || d > 15*time.Millisecond {
			t.Fatalf("jittered interval %v out of [5ms,15ms] bounds", d)
		}
	}
}
