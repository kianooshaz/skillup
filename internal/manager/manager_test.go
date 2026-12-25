package manager

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/lock"
	"github.com/kianooshaz/skillup/internal/skill"
)

func setupHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	agent.RefreshAgents()
	t.Cleanup(func() {
		agent.RefreshAgents()
	})
	return home
}

func makeSkill(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: " + name + "\ndescription: " + name + " skill\n---\n\n" + body
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAddCheckUpdateRemoveProjectFlow(t *testing.T) {
	setupHome(t)
	cwd := t.TempDir()
	srcRoot := t.TempDir()
	skillDir := filepath.Join(srcRoot, "demo")
	makeSkill(t, skillDir, "demo", "v1\n")
	if err := os.WriteFile(filepath.Join(skillDir, "extra.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}

	fetched, err := FetchSource(context.Background(), srcRoot, cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	defer fetched.Cleanup()
	if len(fetched.Skills) != 1 || fetched.Skills[0].Name != "demo" {
		t.Fatalf("unexpected fetched skills: %+v", fetched.Skills)
	}

	results := InstallFetched(context.Background(), fetched, InstallOptions{
		Global: false,
		Cwd:    cwd,
		Agents: []agent.AgentType{agent.AgentUniversal, "claude-code"},
		Copy:   false,
	})
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("install failed: %+v", results)
	}
	canonical := filepath.Join(cwd, ".agents", "skills", "demo")
	if _, err := os.Stat(filepath.Join(canonical, "SKILL.md")); err != nil {
		t.Fatalf("canonical skill missing: %v", err)
	}
	linkPath := filepath.Join(cwd, ".claude", "skills", "demo")
	info, err := os.Lstat(linkPath)
	if err != nil {
		t.Fatalf("agent link missing: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected symlink at %s", linkPath)
	}

	lockFile, err := lock.ReadLocalLock(cwd)
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := lockFile.Skills["demo"]
	if !ok {
		t.Fatalf("lock entry missing: %+v", lockFile)
	}
	h, _ := lock.ComputeSkillFolderHash(canonical)
	if entry.ComputedHash != h {
		t.Fatalf("lock hash %q != canonical hash %q", entry.ComputedHash, h)
	}
	if entry.SourceType != "local" {
		t.Fatalf("expected local source type, got %q", entry.SourceType)
	}

	items, err := skill.ListInstalled(skill.ListOptions{Cwd: cwd})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != "demo" || items[0].Status() != "tracked" {
		t.Fatalf("unexpected list: %+v", items)
	}
	if len(items[0].Agents) != 1 || items[0].Agents[0] != "claude-code" {
		t.Fatalf("unexpected agents: %+v", items[0].Agents)
	}

	// Change source and verify check/update detect and apply the change.
	if err := os.WriteFile(filepath.Join(skillDir, "extra.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	checked, err := CheckUpdates(context.Background(), CheckOptions{Cwd: cwd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(checked) != 1 || !checked[0].UpdateAvailable {
		t.Fatalf("expected available update, got %+v", checked)
	}
	updated := Update(context.Background(), []string{"demo"}, UpdateOptions{Cwd: cwd}, nil)
	if len(updated) != 1 || updated[0].Err != nil {
		t.Fatalf("update failed: %+v", updated)
	}
	data, err := os.ReadFile(filepath.Join(canonical, "extra.txt"))
	if err != nil || string(data) != "two" {
		t.Fatalf("update not applied: %q %v", data, err)
	}

	// Remove cleans both canonical and agent link.
	removed := Remove([]string{"demo"}, RemoveOptions{Cwd: cwd})
	if len(removed) != 1 || removed[0].Err != nil {
		t.Fatalf("remove failed: %+v", removed)
	}
	if _, err := os.Stat(canonical); !os.IsNotExist(err) {
		t.Fatalf("canonical still exists: %v", err)
	}
	if _, err := os.Lstat(linkPath); !os.IsNotExist(err) {
		t.Fatalf("link still exists: %v", err)
	}
	lockFile, _ = lock.ReadLocalLock(cwd)
	if len(lockFile.Skills) != 0 {
		t.Fatalf("lock not cleaned: %+v", lockFile)
	}
}

func TestGlobalInstallAndRestore(t *testing.T) {
	home := setupHome(t)
	cwd := t.TempDir()
	srcRoot := t.TempDir()
	makeSkill(t, filepath.Join(srcRoot, "alpha"), "alpha", "hello\n")

	fetched, err := FetchSource(context.Background(), srcRoot, cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	defer fetched.Cleanup()
	results := InstallFetched(context.Background(), fetched, InstallOptions{
		Global: true, Cwd: cwd, Agents: []agent.AgentType{"claude-code"}, Copy: true,
	})
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("global install failed: %+v", results)
	}
	canonical := filepath.Join(home, ".agents", "skills", "alpha")
	if _, err := os.Stat(filepath.Join(canonical, "SKILL.md")); err != nil {
		t.Fatalf("global canonical missing: %v", err)
	}
	globalLink := filepath.Join(home, ".claude", "skills", "alpha")
	if _, err := os.Stat(filepath.Join(globalLink, "SKILL.md")); err != nil {
		t.Fatalf("global copy missing: %v", err)
	}
	items, err := skill.ListInstalled(skill.ListOptions{Global: true, Cwd: cwd})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Scope != "global" || items[0].Status() != "tracked" {
		t.Fatalf("unexpected global list: %+v", items)
	}

	// Delete installed copy then restore from global lock.
	if err := os.RemoveAll(canonical); err != nil {
		t.Fatal(err)
	}
	restored := Restore(context.Background(), UpdateOptions{Global: true, Cwd: cwd}, nil)
	if len(restored) != 1 || restored[0].Err != nil {
		t.Fatalf("restore failed: %+v", restored)
	}
	if _, err := os.Stat(filepath.Join(canonical, "SKILL.md")); err != nil {
		t.Fatalf("restore did not recreate skill: %v", err)
	}
}

func TestInitSkillAndFind(t *testing.T) {
	setupHome(t)
	cwd := t.TempDir()
	path, err := InitSkill("my-skill", cwd)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if _, err := InitSkill("my-skill", cwd); err == nil {
		t.Fatalf("expected error on existing skill")
	}
}
