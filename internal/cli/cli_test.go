package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kianooshaz/skillup/internal/tui"
)

type fakeStdin struct {
	info os.FileInfo
	err  error
}

func (f fakeStdin) Stat() (os.FileInfo, error) { return f.info, f.err }

type fakeCharDeviceInfo struct{ os.FileInfo }

func (fakeCharDeviceInfo) Mode() os.FileMode { return os.ModeCharDevice | 0o600 }

func TestParseFlags(t *testing.T) {
	cfg, err := parseFlags([]string{"--global", "--dir", "/tmp", "--agent", "claude-code,cursor", "--no-check"})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Global || cfg.Dir != "/tmp" || !cfg.NoCheck || len(cfg.Agents) != 2 || cfg.Agents[0] != "claude-code" || cfg.Agents[1] != "cursor" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if _, err := parseFlags([]string{"--agent", "not-an-agent"}); err == nil {
		t.Fatalf("expected invalid agent error")
	}
	if _, err := parseFlags([]string{"list"}); err == nil {
		t.Fatalf("expected subcommand rejection")
	}
}

func TestVersionAndHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	e := env{stdin: os.Stdin, stdout: &out, stderr: &errOut}
	Version = "test-version"
	if code := run([]string{"--version"}, e); code != 0 || !strings.Contains(out.String(), "test-version") {
		t.Fatalf("version failed: code=%d out=%q", code, out.String())
	}
	if code := run([]string{"--help"}, e); code != 0 {
		t.Fatalf("help returned %d: %s", code, errOut.String())
	}
}

func TestRunRejectsMissingDir(t *testing.T) {
	var out, errOut bytes.Buffer
	e := env{stdin: fakeStdin{}, stdout: &out, stderr: &errOut}
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	if code := run([]string{"--dir", missing}, e); code != 1 {
		t.Fatalf("expected exit 1, got %d", code)
	}
	if !strings.Contains(errOut.String(), "Directory not found") {
		t.Fatalf("unexpected stderr: %s", errOut.String())
	}
}

func TestRunRequiresTerminal(t *testing.T) {
	dir := t.TempDir()
	f, err := os.CreateTemp(t.TempDir(), "regular-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	e := env{stdin: fakeStdin{info: info}, stdout: &out, stderr: &errOut}
	if code := run([]string{"--dir", dir}, e); code != 1 {
		t.Fatalf("expected exit 1, got %d", code)
	}
	if !strings.Contains(errOut.String(), "requires a terminal") {
		t.Fatalf("unexpected stderr: %s", errOut.String())
	}
}

func TestRunLaunchesTUI(t *testing.T) {
	dir := t.TempDir()
	f, err := os.CreateTemp(t.TempDir(), "tty-*")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	var gotOptions []string
	e := env{
		stdin:  fakeStdin{info: fakeCharDeviceInfo{FileInfo: info}},
		stdout: &bytes.Buffer{},
		stderr: &bytes.Buffer{},
		runTUI: func(m *tui.Model) error {
			gotOptions = append(gotOptions, "called")
			return nil
		},
	}
	if code := run([]string{"--dir", dir, "--no-check", "--global"}, e); code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}
	if len(gotOptions) != 1 {
		t.Fatalf("expected TUI to be launched")
	}
}
