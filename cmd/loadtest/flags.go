package main

import (
	"flag"
	"time"
)

func newFlagSet(cfg *config) *flag.FlagSet {
	fs := flag.NewFlagSet("loadtest", flag.ExitOnError)

	fs.StringVar(&cfg.url, "url", "", "target URL (required)")
	fs.StringVar(&cfg.method, "method", "GET", "HTTP method")
	fs.StringVar(&cfg.body, "body", "", "request body as a string")
	fs.StringVar(&cfg.bodyFile, "body-file", "", "path to a file containing the request body")
	fs.Var(cfg.headers, "H", "request header, format \"Key: Value\" (repeatable)")
	fs.IntVar(&cfg.concurrency, "c", 10, "number of concurrent workers")
	fs.IntVar(&cfg.requests, "n", 0, "total number of requests to send (0 = unlimited, use -duration)")
	fs.DurationVar(&cfg.duration, "duration", 0, "duration to run the test for, e.g. 30s, 1m (0 = unlimited, use -n)")
	fs.Float64Var(&cfg.rate, "rate", 0, "max requests per second across all workers (0 = unlimited)")
	fs.DurationVar(&cfg.timeout, "timeout", 10*time.Second, "per-request timeout")
	fs.BoolVar(&cfg.insecure, "insecure", false, "skip TLS certificate verification")
	fs.StringVar(&cfg.metricsAddr, "metrics-addr", "", "if set, expose Prometheus metrics at http://<addr>/metrics (e.g. \":9090\")")

	fs.BoolVar(&cfg.ramp, "ramp", false, "ramp concurrency up over time until the target breaks, instead of a fixed-load run")
	fs.IntVar(&cfg.rampStart, "ramp-start", 5, "starting concurrency for -ramp")
	fs.IntVar(&cfg.rampStep, "ramp-step", 5, "concurrency increase per ramp step")
	fs.IntVar(&cfg.rampMaxC, "ramp-max", 500, "max concurrency to ramp up to (safety cap)")
	fs.DurationVar(&cfg.rampInterval, "ramp-interval", 10*time.Second, "how long to hold each ramp step before increasing")
	fs.Float64Var(&cfg.breakErrorRate, "break-error-rate", 0.1, "ramp stops when the error rate for a step exceeds this fraction (0-1)")
	fs.DurationVar(&cfg.breakLatency, "break-latency", 0, "ramp stops when p95 latency for a step exceeds this duration (0 = ignore latency)")

	return fs
}
