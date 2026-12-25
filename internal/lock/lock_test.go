package lock

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: " + name + "\ndescription: test skill\n---\n\n# " + name + "\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSkillFolderHashDeterministicAndExcludes(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "demo")
	if err := os.WriteFile(filepath.Join(dir, "extra.txt"), []byte("hello\r\nworld\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "metadata.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	h1, err := ComputeSkillFolderHash(dir)
	if err != nil {
		t.Fatal(err)
	}
	h2, err := ComputeSkillFolderHash(dir)
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 || len(h1) != 64 {
		t.Fatalf("unexpected hashes: %q %q", h1, h2)
	}
	// metadata.json is excluded, so adding/changing it must not change the hash.
	if err := os.WriteFile(filepath.Join(dir, "metadata.json"), []byte(`{"x":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	h3, _ := ComputeSkillFolderHash(dir)
	if h1 != h3 {
		t.Fatalf("metadata.json affected hash: %s vs %s", h1, h3)
	}
	// CRLF and LF normalize to the same text hash.
	lfDir := t.TempDir()
	writeSkill(t, lfDir, "demo")
	if err := os.WriteFile(filepath.Join(lfDir, "extra.txt"), []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hLF, _ := ComputeSkillFolderHash(lfDir)
	if h1 != hLF {
		t.Fatalf("CRLF normalization mismatch: %s vs %s", h1, hLF)
	}
}

func TestLocalLockRoundTripMatchesSklShape(t *testing.T) {
	cwd := t.TempDir()
	localSrc := filepath.Join(cwd, "src", "demo")
	writeSkill(t, localSrc, "demo")
	entry := LocalSkillLockEntry{
		Source:       localSrc,
		SourceType:   "local",
		SkillPath:    "",
		ComputedHash: "abc",
		SkillName:    "demo",
		InstallMode:  "symlink",
	}
	if err := AddSkillToLocalLock("demo", entry, cwd); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(cwd, LocalLockFile))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, `"version": 2`) {
		t.Fatalf("expected version 2:\n%s", text)
	}
	if !strings.Contains(text, `"source": "./src/demo"`) {
		t.Fatalf("expected portable local source:\n%s", text)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, text)
	}
	lock, err := ReadLocalLock(cwd)
	if err != nil {
		t.Fatal(err)
	}
	got := lock.Skills["demo"]
	if got.Source != localSrc {
		t.Fatalf("local source not resolved on read: %q", got.Source)
	}
	if got.ComputedHash != "abc" {
		t.Fatalf("hash mismatch: %q", got.ComputedHash)
	}
}

func TestGlobalLockRoundTrip(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	if err := AddSkillToLock("demo", SkillLockEntry{
		Source: "owner/repo", SourceType: "github", SourceUrl: "https://github.com/owner/repo",
		SkillFolderHash: "hash", InstallMode: "copy",
	}); err != nil {
		t.Fatal(err)
	}
	lock, err := ReadSkillLock()
	if err != nil {
		t.Fatal(err)
	}
	if lock.Version != GlobalLockVer || len(lock.Skills) != 1 {
		t.Fatalf("unexpected lock: %+v", lock)
	}
	e := lock.Skills["demo"]
	if e.InstalledAt == "" || e.UpdatedAt == "" {
		t.Fatalf("timestamps missing: %+v", e)
	}
	if _, err := RemoveSkillsFromLock([]string{"demo"}); err != nil {
		t.Fatal(err)
	}
	lock, _ = ReadSkillLock()
	if len(lock.Skills) != 0 {
		t.Fatalf("skill not removed: %+v", lock)
	}
}

func TestLockedSkillState(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "demo")
	h, _ := ComputeSkillFolderHash(dir)
	if got := GetLockedSkillState(dir, h); got != "tracked" {
		t.Fatalf("expected tracked, got %q", got)
	}
	if got := GetLockedSkillState(dir, "other"); got != "modified" {
		t.Fatalf("expected modified, got %q", got)
	}
	if got := GetLockedSkillState(filepath.Join(dir, "missing"), h); got != "missing" {
		t.Fatalf("expected missing, got %q", got)
	}
}
