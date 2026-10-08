package main

import (
	"fmt"
	"time"
)

func printPlan(cfg *simConfig) {
	fmt.Printf("Targets:      %d\n", len(cfg.Targets))
	for _, t := range cfg.Targets {
		fmt.Printf("  - %-20s %-6s %-30s %.1f req/s (c=%d, jitter=%.2f)\n",
			t.name, t.spec.method, t.spec.describeURLs(), t.rate, t.concurrency, t.jitter)
	}
	fmt.Printf("Flows:        %d\n", len(cfg.Flows))
	for _, f := range cfg.Flows {
		fmt.Printf("  - %-20s %d step(s), %.1f sessions/s (c=%d, jitter=%.2f)\n",
			f.name, len(f.steps), f.rate, f.concurrency, f.jitter)
	}
	if cfg.Duration > 0 {
		fmt.Printf("Duration:     %s\n", cfg.Duration)
	} else {
		fmt.Println("Duration:     until interrupted (Ctrl+C)")
	}
	fmt.Println()
}

func printReport(cfg *simConfig, results map[string]*stats, elapsed time.Duration) {
	fmt.Println()
	fmt.Println("=== Load Test Results ===")
	if len(cfg.Targets) > 0 {
		fmt.Println("\n--- Targets ---")
		for _, t := range cfg.Targets {
			fmt.Printf("\n  %s (%s %s)\n", t.name, t.spec.method, t.spec.describeURLs())
			results[t.name].report(elapsed)
		}
	}
	if len(cfg.Flows) > 0 {
		fmt.Println("\n--- Flows ---")
		for _, f := range cfg.Flows {
			fmt.Printf("\n  flow: %s (%.1f sessions/sec, concurrency=%d)\n", f.name, f.rate, f.concurrency)
			for _, step := range f.steps {
				key := f.name + "." + step.name
				fmt.Printf("    step: %s (%s %s)\n", step.name, step.spec.method, step.spec.describeURLs())
				results[key].report(elapsed)
			}
		}
	}
}
