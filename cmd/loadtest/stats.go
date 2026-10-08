package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// stats accumulates results for one target or flow step. Safe for
// concurrent use.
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
	if r.assertFailed {
		s.failed++
		s.errors[fmt.Sprintf("unexpected status %d", r.status)]++
		return
	}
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

	fmt.Printf("    Total requests:   %d\n", total)
	fmt.Printf("    Successful:       %d\n", s.success)
	fmt.Printf("    Failed:           %d\n", s.failed)
	if elapsed > 0 {
		fmt.Printf("    Requests/sec:     %.2f\n", float64(total)/elapsed.Seconds())
	}
	fmt.Printf("    Total bytes read: %d\n", s.bytesTotal)
	if len(sorted) > 0 {
		fmt.Printf("    Latency min/avg/p50/p90/p95/p99/max: %s / %s / %s / %s / %s / %s / %s\n",
			sorted[0].Round(time.Microsecond),
			avg.Round(time.Microsecond),
			percentile(sorted, 50).Round(time.Microsecond),
			percentile(sorted, 90).Round(time.Microsecond),
			percentile(sorted, 95).Round(time.Microsecond),
			percentile(sorted, 99).Round(time.Microsecond),
			sorted[len(sorted)-1].Round(time.Microsecond))
	} else {
		fmt.Println("    no successful requests")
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
		fmt.Printf("    Status codes:     %s\n", strings.Join(parts, ", "))
	}

	if len(s.errors) > 0 {
		fmt.Println("    Errors:")
		for msg, count := range s.errors {
			fmt.Printf("      %s: %d\n", msg, count)
		}
	}
}
