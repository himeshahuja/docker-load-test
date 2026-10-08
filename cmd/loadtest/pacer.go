package main

import (
	"context"
	"math/rand"
	"time"
)

// pacer emits ticks at ~rps per second on a single shared channel, so a
// pool of concurrent workers reading from it collectively stay at rps
// rather than each pacing itself independently. With jitter == 0 it ticks
// at a fixed interval (1/rps); otherwise each interval is randomized
// within +/- jitter of the ideal interval, so traffic isn't perfectly
// periodic like a real request stream rarely is. A nil *pacer never waits
// (unlimited rate). The dispatcher goroutine stops when ctx is done.
type pacer struct {
	ch     chan struct{}
	jitter float64
}

func newPacer(ctx context.Context, rps, jitter float64) *pacer {
	if rps <= 0 {
		return nil
	}
	interval := time.Duration(float64(time.Second) / rps)
	if interval <= 0 {
		interval = time.Nanosecond
	}
	if jitter < 0 {
		jitter = 0
	}
	if jitter > 1 {
		jitter = 1
	}

	p := &pacer{ch: make(chan struct{}), jitter: jitter}
	go p.run(ctx, interval)
	return p
}

// next returns interval, randomized within +/- p.jitter when jitter > 0.
func (p *pacer) next(interval time.Duration) time.Duration {
	if p.jitter == 0 {
		return interval
	}
	delta := (rand.Float64()*2 - 1) * p.jitter
	d := time.Duration(float64(interval) * (1 + delta))
	if d < 0 {
		d = 0
	}
	return d
}

func (p *pacer) run(ctx context.Context, interval time.Duration) {
	for {
		t := time.NewTimer(p.next(interval))
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return
		}

		select {
		case p.ch <- struct{}{}:
		case <-ctx.Done():
			return
		}
	}
}

// wait blocks until the pacer emits a tick or ctx is done. ctx should be
// the same context (or a child of it) passed to newPacer: once the
// dispatcher goroutine stops, nothing ever writes to p.ch again, so
// waiting on an unrelated, still-live context would block forever.
func (p *pacer) wait(ctx context.Context) bool {
	if p == nil {
		return true
	}
	select {
	case <-p.ch:
		return true
	case <-ctx.Done():
		return false
	}
}
