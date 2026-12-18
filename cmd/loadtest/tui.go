//go:build !js

package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
)

// errTUIQuit signals the user backed out of the TUI (quit / Ctrl+C / Esc)
// rather than an actual failure, so main can exit cleanly without an
// "error:" line.
var errTUIQuit = errors.New("tui: quit")

// accent is loadtest's brand color for the TUI: a warm rust/orange, in the
// same family as the Claude Code CLI's own accent.
const accent = lipgloss.Color("#D97757")

var (
	tuiBannerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFDF5")).
			Background(accent).
			Padding(0, 2)
	tuiHintStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Italic(true)
	tuiStepStyle = lipgloss.NewStyle().Bold(true).Foreground(accent)
	tuiFootStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	tuiOkStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#02BA84")).Bold(true)
)

// tuiProgramOpts forces huh's underlying bubbletea program into the
// terminal's alt-screen buffer, so the wizard takes over the full screen
// (and cleanly restores the prior screen contents on exit) instead of
// scrolling inline.
func tuiProgramOpts() []tea.ProgramOption {
	return []tea.ProgramOption{tea.WithAltScreen()}
}

// runField runs a single standalone huh field (Select/Input/Confirm, etc.)
// full-screen. huh.Field.Run() wraps the field in a bare form internally
// with no way to pass program options, so we do that wrapping ourselves to
// get access to WithProgramOptions.
func runField(f huh.Field) error {
	return huh.NewForm(huh.NewGroup(f)).
		WithShowHelp(false).
		WithProgramOptions(tuiProgramOpts()...).
		Run()
}

// tuiKeyMap is huh's default keymap with Esc added as a second way to quit
// (alongside Ctrl+C), so users have an obvious, conventional "back out" key.
func tuiKeyMap() *huh.KeyMap {
	km := huh.NewDefaultKeyMap()
	km.Quit = key.NewBinding(key.WithKeys("ctrl+c", "esc"), key.WithHelp("esc", "quit"))
	return km
}

// tuiTheme is a huh theme styled after loadtest's rust/orange accent color,
// echoing the look of Anthropic's own Claude Code CLI: a bold accent title,
// a rounded card around the focused field, and a clear selected/selector
// color so it's always obvious what's focused and what's chosen.
func tuiTheme() *huh.Theme {
	t := huh.ThemeBase()

	normalFg := lipgloss.AdaptiveColor{Light: "235", Dark: "252"}
	dim := lipgloss.AdaptiveColor{Light: "250", Dark: "243"}
	green := lipgloss.AdaptiveColor{Light: "#02BA84", Dark: "#02BF87"}
	red := lipgloss.AdaptiveColor{Light: "#FF4672", Dark: "#ED567A"}
	cream := lipgloss.Color("#FFFDF5")

	t.Focused.Base = t.Focused.Base.
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(accent).
		Padding(0, 1)
	t.Focused.Card = t.Focused.Base
	t.Focused.Title = t.Focused.Title.Foreground(accent).Bold(true)
	t.Focused.NoteTitle = t.Focused.NoteTitle.Foreground(accent).Bold(true).MarginBottom(1)
	t.Focused.Description = t.Focused.Description.Foreground(dim)
	t.Focused.ErrorIndicator = t.Focused.ErrorIndicator.Foreground(red)
	t.Focused.ErrorMessage = t.Focused.ErrorMessage.Foreground(red)
	t.Focused.SelectSelector = t.Focused.SelectSelector.Foreground(accent).SetString("❯ ")
	t.Focused.NextIndicator = t.Focused.NextIndicator.Foreground(accent)
	t.Focused.PrevIndicator = t.Focused.PrevIndicator.Foreground(accent)
	t.Focused.Option = t.Focused.Option.Foreground(normalFg)
	t.Focused.MultiSelectSelector = t.Focused.MultiSelectSelector.Foreground(accent)
	t.Focused.SelectedOption = t.Focused.SelectedOption.Foreground(green).Bold(true)
	t.Focused.SelectedPrefix = lipgloss.NewStyle().Foreground(green).SetString("✓ ")
	t.Focused.UnselectedPrefix = lipgloss.NewStyle().Foreground(dim).SetString("• ")
	t.Focused.UnselectedOption = t.Focused.UnselectedOption.Foreground(normalFg)
	t.Focused.FocusedButton = t.Focused.FocusedButton.Foreground(cream).Background(accent).Bold(true)
	t.Focused.Next = t.Focused.FocusedButton
	t.Focused.BlurredButton = t.Focused.BlurredButton.Foreground(normalFg).Background(lipgloss.AdaptiveColor{Light: "252", Dark: "237"})

	t.Focused.TextInput.Cursor = t.Focused.TextInput.Cursor.Foreground(accent)
	t.Focused.TextInput.Placeholder = t.Focused.TextInput.Placeholder.Foreground(dim)
	t.Focused.TextInput.Prompt = t.Focused.TextInput.Prompt.Foreground(accent)

	t.Blurred = t.Focused
	t.Blurred.Base = t.Focused.Base.BorderStyle(lipgloss.HiddenBorder())
	t.Blurred.Card = t.Blurred.Base
	t.Blurred.NextIndicator = lipgloss.NewStyle()
	t.Blurred.PrevIndicator = lipgloss.NewStyle()

	t.Group.Title = t.Focused.Title
	t.Group.Description = t.Focused.Description
	t.Help.ShortKey = t.Help.ShortKey.Foreground(dim)
	t.Help.ShortDesc = t.Help.ShortDesc.Foreground(dim)
	return t
}

// tuiBanner prints loadtest's TUI splash: a filled accent-color banner plus
// a one-line reminder of the keys that work everywhere in the wizard.
func tuiBanner() {
	fmt.Println(tuiBannerStyle.Render("loadtest — traffic simulation wizard"))
	fmt.Println(tuiFootStyle.Render("↑/↓ or j/k move · tab/shift+tab switch fields · enter confirm · esc or ctrl+c quit"))
	fmt.Println()
}

// runTUI drives an interactive wizard that produces a *simConfig, either by
// loading an existing YAML file or by building a simple targets-only config
// from scratch. It returns errTUIQuit if the user backs out.
func runTUI() (*simConfig, error) {
	tuiBanner()

	var choice string
	err := runField(huh.NewSelect[string]().
		Title("How do you want to start?").
		Description("Pick a path below, then press enter.").
		Options(
			huh.NewOption("Load an existing YAML config", "load"),
			huh.NewOption("Build a new config interactively", "build"),
			huh.NewOption("Quit", "quit"),
		).
		Value(&choice).
		WithTheme(tuiTheme()).
		WithKeyMap(tuiKeyMap()))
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
	err := runField(huh.NewInput().
		Title("Path to YAML config").
		Description("Relative or absolute path. Validated as you type.").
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
		WithTheme(tuiTheme()).
		WithKeyMap(tuiKeyMap()))
	if err := translateHuhErr(err); err != nil {
		return nil, err
	}

	cfg, err := loadConfig(path)
	if err != nil {
		return nil, fmt.Errorf("loading config: %w", err)
	}
	fmt.Printf("\n%s Loaded %s: %d target(s), %d flow(s)%s\n\n",
		tuiOkStyle.Render("✓"), path, len(cfg.Targets), len(cfg.Flows), monteCarloSuffix(cfg))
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
	fmt.Println(tuiStepStyle.Render("Step 1 · Run settings"))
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
	).
		WithTheme(tuiTheme()).
		WithKeyMap(tuiKeyMap()).
		WithProgramOptions(tuiProgramOpts()...).
		Run()
	if err := translateHuhErr(err); err != nil {
		return nil, err
	}

	fmt.Println()
	fmt.Println(tuiStepStyle.Render("Step 2 · Targets"))
	fmt.Println(tuiHintStyle.Render("Add one or more endpoints to hit. You'll be asked after each one if you want another."))
	var targets []builtTarget
	for {
		t, err := tuiAddTarget(len(targets))
		if err != nil {
			return nil, err
		}
		targets = append(targets, t)

		var again bool
		err = runField(huh.NewConfirm().
			Title(fmt.Sprintf("Added %q. Add another target?", t.name)).
			Affirmative("Yes").
			Negative("No, continue").
			Value(&again).
			WithTheme(tuiTheme()).
			WithKeyMap(tuiKeyMap()))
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

	fmt.Println()
	fmt.Println(tuiStepStyle.Render("Step 3 · Save (optional)"))
	var save bool
	err = runField(huh.NewConfirm().
		Title("Save this config to a YAML file for later / further editing?").
		Affirmative("Yes").
		Negative("No, just run it").
		Value(&save).
		WithTheme(tuiTheme()).
		WithKeyMap(tuiKeyMap()))
	if err := translateHuhErr(err); err != nil {
		return nil, err
	}
	if save {
		var savePath string
		err = runField(huh.NewInput().
			Title("Save as").
			Description("Where to write the YAML file.").
			Placeholder("configs/my-simulation.yaml").
			Validate(func(s string) error {
				if strings.TrimSpace(s) == "" {
					return fmt.Errorf("a path is required")
				}
				return nil
			}).
			Value(&savePath).
			WithTheme(tuiTheme()).
			WithKeyMap(tuiKeyMap()))
		if err := translateHuhErr(err); err != nil {
			return nil, err
		}
		if err := os.WriteFile(savePath, []byte(yamlText), 0o644); err != nil {
			return nil, fmt.Errorf("saving config: %w", err)
		}
		fmt.Printf("\n%s Saved to %s — edit it by hand to add flows, weighted URLs,\n  assertions, or Monte Carlo mode.\n\n", tuiOkStyle.Render("✓"), savePath)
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
	).
		WithTheme(tuiTheme()).
		WithKeyMap(tuiKeyMap()).
		WithProgramOptions(tuiProgramOpts()...).
		Run()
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
