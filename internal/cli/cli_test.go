package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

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
	out.Reset()
	oldStderr := os.Stderr
	_ = oldStderr
	if code := run([]string{"--help"}, e); code != 0 {
		t.Fatalf("help returned %d: %s", code, errOut.String())
	}
}
