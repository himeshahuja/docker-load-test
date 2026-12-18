//go:build !js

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
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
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
	nodesPath := fs.String("nodes", "", "path to a nodes.yaml for distributed mode: dispatches the config over SSH to these worker nodes instead of running locally")
	mode := fs.String("mode", "", "internal: set to \"worker\" by a coordinator to run as a distributed worker, reading its job config as JSON from stdin")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *mode == "worker" {
		return runWorkerMode()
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

	if cfg.MonteCarlo != nil && *nodesPath != "" {
		return errors.New("distributed mode (-nodes) and monte_carlo are not supported together yet")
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

	if *nodesPath != "" {
		nodes, err := loadNodes(*nodesPath)
		if err != nil {
			return fmt.Errorf("loading nodes: %w", err)
		}
		printPlan(cfg)
		fmt.Printf("Nodes:        %d (distributed via SSH)\n\n", len(nodes))

		start := time.Now()
		results, err := runCoordinator(ctx, cfg, nodes, m)
		elapsed := time.Since(start)
		if err != nil {
			return err
		}

		printReport(cfg, results, elapsed)
		return nil
	}

	printPlan(cfg)

	start := time.Now()
	results := runSimulation(ctx, cfg, m)
	elapsed := time.Since(start)

	printReport(cfg, results, elapsed)
	return nil
}

// runWorkerMode is the distributed-worker entry point: a coordinator SSHes
// in and runs "loadtest -mode=worker", piping a JSON wireConfig job as
// stdin. Stdout carries exactly one JSON response (the final results) back
// to the coordinator, so nothing else may write to it — all diagnostics go
// to stderr only.
func runWorkerMode() error {
	payload, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("reading job from stdin: %w", err)
	}
	var wireCfg wireConfig
	if err := json.Unmarshal(payload, &wireCfg); err != nil {
		return fmt.Errorf("decoding job: %w", err)
	}
	cfg := fromWire(wireCfg)

	var m *metrics
	if cfg.MetricsAddr != "" {
		reg := prometheus.NewRegistry()
		m = newMetrics(reg)
		serveMetrics(cfg.MetricsAddr, reg)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if cfg.Duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.Duration)
		defer cancel()
	}

	results := runSimulation(ctx, cfg, m)

	snapshots := make(map[string]statsSnapshot, len(results))
	for key, st := range results {
		snapshots[key] = st.snapshot()
	}
	out, err := json.Marshal(snapshots)
	if err != nil {
		return fmt.Errorf("encoding results: %w", err)
	}
	if _, err := os.Stdout.Write(out); err != nil {
		return fmt.Errorf("writing results: %w", err)
	}
	return nil
}
