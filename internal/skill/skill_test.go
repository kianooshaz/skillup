package skill

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/lock"
)

func TestParseSkillDir(t *testing.T) {
	dir := t.TempDir()
	content := "---\nname: My Skill\ndescription: Does useful things\n---\n\n# My Skill\n\nBody text.\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := ParseSkillDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "My Skill" || s.Description != "Does useful things" {
		t.Fatalf("unexpected parsed skill: %+v", s)
	}
	if s.RawContent == "" {
		t.Fatalf("expected raw content")
	}
}

func TestListInstalledStatuses(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	agent.RefreshAgents()
	t.Cleanup(func() { agent.RefreshAgents() })

	cwd := t.TempDir()
	base := filepath.Join(cwd, ".agents", "skills")
	write := func(name string) {
		dir := filepath.Join(base, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: d\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tracked")
	write("modified")
	write("untracked")
	trackedHash, _ := lock.ComputeSkillFolderHash(filepath.Join(base, "tracked"))
	if err := lock.AddSkillToLocalLock("tracked", lock.LocalSkillLockEntry{Source: "o/r", SourceType: "github", ComputedHash: trackedHash}, cwd); err != nil {
		t.Fatal(err)
	}
	if err := lock.AddSkillToLocalLock("modified", lock.LocalSkillLockEntry{Source: "o/r", SourceType: "github", ComputedHash: "stale"}, cwd); err != nil {
		t.Fatal(err)
	}
	if err := lock.AddSkillToLocalLock("missing", lock.LocalSkillLockEntry{Source: "o/r", SourceType: "github", ComputedHash: "abc"}, cwd); err != nil {
		t.Fatal(err)
	}
	items, err := ListInstalled(ListOptions{Cwd: cwd})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, it := range items {
		got[it.Name] = it.Status()
	}
	want := map[string]string{
		"tracked":   "tracked",
		"modified":  "modified",
		"untracked": "untracked",
		"missing":   "missing",
	}
	for name, status := range want {
		if got[name] != status {
			t.Errorf("%s: got status %q, want %q", name, got[name], status)
		}
	}
}
