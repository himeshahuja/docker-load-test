// Command loadtest simulates realistic mixed API traffic from a YAML config:
// any number of independent target endpoints (each at its own request
// rate) plus multi-step user flows (login -> browse -> checkout style
// journeys), all running concurrently so a single run can model a
// realistic mix of real user behavior rather than one repeated request.
// Run with -config for a scriptable, CI-friendly invocation, or with no
// flags at all to build or load a config interactively via a TUI.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, errTUIQuit) {
			return
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("loadtest", flag.ExitOnError)
	configPath := fs.String("config", "", "path to YAML simulation config (omit to launch the interactive TUI)")
	metricsAddrFlag := fs.String("metrics-addr", "", "override metrics_addr from the config file")
	if err := fs.Parse(args); err != nil {
		return err
	}

	var cfg *simConfig
	if *configPath != "" {
		loaded, err := loadConfig(*configPath)
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}
		cfg = loaded
	} else {
		built, err := runTUI()
		if err != nil {
			return err
		}
		cfg = built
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

	if cfg.MonteCarlo != nil {
		runMonteCarlo(cfg, m)
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if cfg.Duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.Duration)
		defer cancel()
	}

	printPlan(cfg)

	start := time.Now()
	results := runSimulation(ctx, cfg, m)
	elapsed := time.Since(start)

	printReport(cfg, results, elapsed)
	return nil
}
