package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
)

// errTUIQuit signals the user backed out of the TUI (quit / Ctrl+C) rather
// than an actual failure, so main can exit cleanly without an "error:" line.
var errTUIQuit = errors.New("tui: quit")

var (
	tuiTitleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	tuiHintStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Italic(true)
)

// runTUI drives an interactive wizard that produces a *simConfig, either by
// loading an existing YAML file or by building a simple targets-only config
// from scratch. It returns errTUIQuit if the user backs out.
func runTUI() (*simConfig, error) {
	fmt.Println(tuiTitleStyle.Render("loadtest"))
	fmt.Println(tuiHintStyle.Render("Build a traffic simulation, or load one from YAML."))
	fmt.Println()

	var choice string
	err := huh.NewSelect[string]().
		Title("How do you want to start?").
		Options(
			huh.NewOption("Load an existing YAML config", "load"),
			huh.NewOption("Build a new config interactively", "build"),
			huh.NewOption("Quit", "quit"),
		).
		Value(&choice).
		Run()
	if err := translateHuhErr(err); err != nil {
		return nil, err
	}

	switch choice {
	case "load":
		return tuiLoadFromYAML()
	case "build":
		return tuiBuildConfig()
	default:
		return nil, errTUIQuit
	}
}

// translateHuhErr maps huh's abort error (Ctrl+C / Esc) to errTUIQuit so
// callers can propagate a single sentinel up to main.
func translateHuhErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, huh.ErrUserAborted) {
		return errTUIQuit
	}
	return err
}

func tuiLoadFromYAML() (*simConfig, error) {
	var path string
	err := huh.NewInput().
		Title("Path to YAML config").
		Placeholder("configs/simulation.example.yaml").
		Validate(func(s string) error {
			if strings.TrimSpace(s) == "" {
				return fmt.Errorf("a path is required")
			}
			if _, err := loadConfig(s); err != nil {
				return err
			}
			return nil
		}).
		Value(&path).
		Run()
	if err := translateHuhErr(err); err != nil {
		return nil, err
	}

	cfg, err := loadConfig(path)
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}
	fmt.Printf("\nLoaded %s: %d target(s), %d flow(s)%s\n\n",
		path, len(cfg.Targets), len(cfg.Flows), monteCarloSuffix(cfg))
	return cfg, nil
}

func monteCarloSuffix(cfg *simConfig) string {
	if cfg.MonteCarlo != nil {
		return ", monte carlo mode"
	}
	return ""
}

// builtTarget holds raw string field values collected from the target form,
// before they're serialized to YAML and resolved by loadConfig.
type builtTarget struct {
	name        string
	url         string
	method      string
	rate        string
	concurrency string
	jitter      string
}

// tuiBuildConfig walks the user through building a simple targets-only
// config (one or more independent rate-based endpoints). Flows, weighted
// URLs, assertions, and Monte Carlo mode aren't offered interactively —
// those require hand-editing YAML (see README.md / the loadtest-config
// skill) — but the config this produces can be saved and extended by hand.
func tuiBuildConfig() (*simConfig, error) {
	var duration, metricsAddr string

	err := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Run duration").
				Description("e.g. 60s, 5m — leave blank to run until Ctrl+C").
				Placeholder("60s").
				Validate(validateOptionalDuration).
				Value(&duration),
			huh.NewInput().
				Title("Prometheus metrics address").
				Description("leave blank to disable the /metrics endpoint").
				Placeholder(":9090").
				Value(&metricsAddr),
		),
	).Run()
	if err := translateHuhErr(err); err != nil {
		return nil, err
	}

	var targets []builtTarget
	for {
		t, err := tuiAddTarget(len(targets))
		if err != nil {
			return nil, err
		}
		targets = append(targets, t)

		var again bool
		err = huh.NewConfirm().
			Title(fmt.Sprintf("Added %q. Add another target?", t.name)).
			Value(&again).
			Run()
		if err := translateHuhErr(err); err != nil {
			return nil, err
		}
		if !again {
			break
		}
	}

	yamlText := buildTargetsYAML(duration, metricsAddr, targets)

	tmp, err := os.CreateTemp("", "loadtest-tui-*.yaml")
	if err != nil {
		return nil, fmt.Errorf("creating temp config: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(yamlText); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("writing temp config: %w", err)
	}
	tmp.Close()

	cfg, err := loadConfig(tmp.Name())
	if err != nil {
		return nil, fmt.Errorf("building config: %w", err)
	}

	var save bool
	err = huh.NewConfirm().
		Title("Save this config to a YAML file for later / further editing?").
		Value(&save).
		Run()
	if err := translateHuhErr(err); err != nil {
		return nil, err
	}
	if save {
		var savePath string
		err = huh.NewInput().
			Title("Save as").
			Placeholder("configs/my-simulation.yaml").
			Validate(func(s string) error {
				if strings.TrimSpace(s) == "" {
					return fmt.Errorf("a path is required")
				}
				return nil
			}).
			Value(&savePath).
			Run()
		if err := translateHuhErr(err); err != nil {
			return nil, err
		}
		if err := os.WriteFile(savePath, []byte(yamlText), 0o644); err != nil {
			return nil, fmt.Errorf("saving config: %w", err)
		}
		fmt.Printf("\nSaved to %s — edit it by hand to add flows, weighted URLs,\nassertions, or Monte Carlo mode.\n\n", savePath)
	}

	return cfg, nil
}

func tuiAddTarget(index int) (builtTarget, error) {
	t := builtTarget{
		name:   fmt.Sprintf("target-%d", index),
		method: "GET",
	}

	err := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Target name").
				Placeholder(t.name).
				Value(&t.name),
			huh.NewInput().
				Title("URL").
				Placeholder("https://example.com/").
				Validate(func(s string) error {
					if strings.TrimSpace(s) == "" {
						return fmt.Errorf("a URL is required")
					}
					return nil
				}).
				Value(&t.url),
			huh.NewSelect[string]().
				Title("HTTP method").
				Options(
					huh.NewOption("GET", "GET"),
					huh.NewOption("POST", "POST"),
					huh.NewOption("PUT", "PUT"),
					huh.NewOption("PATCH", "PATCH"),
					huh.NewOption("DELETE", "DELETE"),
				).
				Value(&t.method),
			huh.NewInput().
				Title("Rate (requests/sec)").
				Placeholder("10").
				Validate(validatePositiveFloat).
				Value(&t.rate),
			huh.NewInput().
				Title("Concurrency").
				Description("worker pool size — leave blank for the default (10)").
				Placeholder("10").
				Validate(validateOptionalPositiveInt).
				Value(&t.concurrency),
			huh.NewInput().
				Title("Jitter").
				Description("0-1, timing randomness — leave blank for none").
				Placeholder("0.2").
				Validate(validateOptionalFraction).
				Value(&t.jitter),
		),
	).Run()
	if err := translateHuhErr(err); err != nil {
		return builtTarget{}, err
	}
	return t, nil
}

func validatePositiveFloat(s string) error {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return fmt.Errorf("must be a number")
	}
	if v <= 0 {
		return fmt.Errorf("must be greater than 0")
	}
	return nil
}

func validateOptionalPositiveInt(s string) error {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return fmt.Errorf("must be a whole number")
	}
	if v <= 0 {
		return fmt.Errorf("must be greater than 0")
	}
	return nil
}

func validateOptionalFraction(s string) error {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return fmt.Errorf("must be a number")
	}
	if v < 0 || v > 1 {
		return fmt.Errorf("must be between 0 and 1")
	}
	return nil
}

func validateOptionalDuration(s string) error {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	_, err := time.ParseDuration(strings.TrimSpace(s))
	return err
}

// buildTargetsYAML renders collected form values into the same YAML shape
// config.go parses, so the rest of the pipeline (loadConfig) does all the
// real validation and resolution — this function only formats text.
func buildTargetsYAML(duration, metricsAddr string, targets []builtTarget) string {
	var sb strings.Builder
	if duration != "" {
		fmt.Fprintf(&sb, "duration: %s\n", duration)
	}
	if metricsAddr != "" {
		fmt.Fprintf(&sb, "metrics_addr: %q\n", metricsAddr)
	}
	sb.WriteString("targets:\n")
	for _, t := range targets {
		fmt.Fprintf(&sb, "  - name: %q\n", t.name)
		fmt.Fprintf(&sb, "    url: %q\n", t.url)
		fmt.Fprintf(&sb, "    method: %s\n", t.method)
		fmt.Fprintf(&sb, "    rate: %s\n", t.rate)
		if t.concurrency != "" {
			fmt.Fprintf(&sb, "    concurrency: %s\n", t.concurrency)
		}
		if t.jitter != "" {
			fmt.Fprintf(&sb, "    jitter: %s\n", t.jitter)
		}
	}
	return sb.String()
}
