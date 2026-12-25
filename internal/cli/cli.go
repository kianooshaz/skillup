// Package cli parses flags and launches the skillup TUI.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/tui"
)

// Version is set at build time via -ldflags.
var Version = "dev"

// Config holds parsed CLI flags.
type Config struct {
	Global   bool
	Dir      string
	Agents   []agent.AgentType
	NoCheck  bool
	ShowVer  bool
	ShowHelp bool
}

type stdinFile interface {
	Stat() (os.FileInfo, error)
}

type env struct {
	stdin  stdinFile
	stdout io.Writer
	stderr io.Writer
	getwd  func() (string, error)
	runTUI func(*tui.Model) error
}

func defaultEnv() env {
	return env{
		stdin:  os.Stdin,
		stdout: os.Stdout,
		stderr: os.Stderr,
		getwd:  os.Getwd,
		runTUI: func(m *tui.Model) error {
			p := tea.NewProgram(m, tea.WithAltScreen())
			_, err := p.Run()
			return err
		},
	}
}

// Run parses CLI flags and starts the TUI.
func Run(args []string) int {
	return run(args, defaultEnv())
}

func run(args []string, e env) int {
	cfg, err := parseFlags(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintf(e.stderr, "✗ %v\n", err)
		return 1
	}
	if cfg.ShowVer {
		fmt.Fprintf(e.stdout, "skillup %s\n", Version)
		return 0
	}

	workDir := cfg.Dir
	if workDir == "" {
		workDir, err = e.getwd()
		if err != nil {
			fmt.Fprintf(e.stderr, "✗ Unable to determine current directory: %v\n", err)
			return 1
		}
	}
	abs, err := filepath.Abs(workDir)
	if err == nil {
		workDir = abs
	}
	if st, err := os.Stat(workDir); err != nil || !st.IsDir() {
		fmt.Fprintf(e.stderr, "✗ Directory not found: %s\n", workDir)
		return 1
	}

	stat, err := e.stdin.Stat()
	if err != nil || stat == nil || (stat.Mode()&os.ModeCharDevice) == 0 {
		fmt.Fprintf(e.stderr, "✗ Interactive mode requires a terminal.\n\n")
		fmt.Fprintf(e.stderr, "  Run skillup in an interactive terminal session.\n")
		return 1
	}

	model := tui.NewModel(tui.Options{
		Cwd:         workDir,
		Global:      cfg.Global,
		NoCheck:     cfg.NoCheck,
		AgentFilter: cfg.Agents,
	})
	if err := e.runTUI(model); err != nil {
		fmt.Fprintf(e.stderr, "✗ TUI error: %v\n", err)
		return 1
	}
	return 0
}

type agentList []agent.AgentType

func (a *agentList) String() string { return strings.Join(toStrings(*a), ",") }

func (a *agentList) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		at := agent.AgentType(name)
		if _, ok := agent.Agents[at]; !ok {
			return fmt.Errorf("unknown agent %q", name)
		}
		*a = append(*a, at)
	}
	return nil
}

func toStrings(list []agent.AgentType) []string {
	out := make([]string, 0, len(list))
	for _, a := range list {
		out = append(out, string(a))
	}
	return out
}

func parseFlags(args []string) (*Config, error) {
	c := &Config{}
	var agents agentList
	fs := flag.NewFlagSet("skillup", flag.ContinueOnError)
	fs.BoolVar(&c.Global, "global", false, "Start in global scope")
	fs.BoolVar(&c.Global, "g", false, "Start in global scope (shorthand)")
	fs.StringVar(&c.Dir, "dir", "", "Project directory (default: current directory)")
	fs.Var(&agents, "agent", "Filter by agent key (repeatable or comma-separated)")
	fs.Var(&agents, "a", "Filter by agent key (shorthand)")
	fs.BoolVar(&c.NoCheck, "no-check", false, "Skip the update check on startup")
	fs.BoolVar(&c.ShowVer, "version", false, "Show version")
	fs.BoolVar(&c.ShowHelp, "help", false, "Show help")
	fs.BoolVar(&c.ShowHelp, "h", false, "Show help")

	fs.Usage = func() {
		fmt.Fprint(os.Stderr, `skillup — interactive Agent Skills manager

Usage:
  skillup [flags]

Flags:
  -g, --global      Start in global scope
  --dir string      Project directory (default: current directory)
  -a, --agent ...   Filter by agent key (repeatable or comma-separated)
  --no-check        Skip the update check on startup
  --version         Show version
  -h, --help        Show help
`)
	}

	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	if fs.NArg() > 0 {
		return nil, fmt.Errorf("unexpected argument %q (skillup is an interactive TUI; use flags only)", fs.Arg(0))
	}
	if c.ShowHelp {
		fs.Usage()
		return nil, flag.ErrHelp
	}
	c.Agents = agents
	return c, nil
}
