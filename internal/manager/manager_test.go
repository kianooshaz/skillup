package manager

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/lock"
	"github.com/kianooshaz/skillup/internal/skill"
)

func setupHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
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

func buildSkillZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCheckUpdateFromArchiveURL(t *testing.T) {
	setupHome(t)
	cwd := t.TempDir()
	version := "one"
	zipData := func() []byte {
		return buildSkillZip(t, map[string]string{
			"demo/SKILL.md": "---\nname: demo\ndescription: archive skill\n---\n\n" + version,
		})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(zipData())
	}))
	defer srv.Close()
	url := srv.URL + "/skill.zip"

	fetched, err := FetchSource(context.Background(), url, cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	results := InstallFetched(context.Background(), fetched, InstallOptions{
		Cwd: cwd, Agents: []agent.AgentType{agent.AgentUniversal},
	})
	fetched.Cleanup()
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("install failed: %+v", results)
	}

	// Regression: archive sources are fetched into a temporary directory that
	// must still exist while the update check hashes it.
	checked, err := CheckUpdates(context.Background(), CheckOptions{Cwd: cwd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(checked) != 1 {
		t.Fatalf("expected one skill, got %+v", checked)
	}
	if checked[0].UpdateError != "" {
		t.Fatalf("unexpected check error: %s", checked[0].UpdateError)
	}
	if checked[0].UpdateAvailable {
		t.Fatalf("expected up to date")
	}

	version = "two"
	checked, _ = CheckUpdates(context.Background(), CheckOptions{Cwd: cwd}, nil)
	if checked[0].UpdateError != "" || !checked[0].UpdateAvailable {
		t.Fatalf("expected update without error, got %+v", checked[0])
	}
	updated := Update(context.Background(), []string{"demo"}, UpdateOptions{Cwd: cwd}, nil)
	if len(updated) != 1 || updated[0].Err != nil {
		t.Fatalf("update failed: %+v", updated)
	}
	content, _ := os.ReadFile(filepath.Join(cwd, ".agents", "skills", "demo", "SKILL.md"))
	if !strings.Contains(string(content), "two") {
		t.Fatalf("update content not applied: %q", content)
	}
}

func TestSearchSkillsUseAndConfig(t *testing.T) {
	setupHome(t)
	cwd := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"skills":[{"id":"owner/repo/demo","name":"demo","installs":42,"source":"owner/repo","description":"demo desc"}]}`))
	}))
	defer srv.Close()
	t.Setenv("SKILLS_API_URL", srv.URL)
	found, err := SearchSkills(context.Background(), "demo", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Name != "demo" || found[0].Source != "owner/repo" || found[0].Installs != 42 {
		t.Fatalf("unexpected search results: %+v", found)
	}

	srcRoot := t.TempDir()
	skillDir := filepath.Join(srcRoot, "demo")
	makeSkill(t, skillDir, "demo", "hello prompt")
	name, content, err := Use(context.Background(), skillDir, cwd)
	if err != nil {
		t.Fatal(err)
	}
	if name != "demo" || !strings.Contains(content, "hello prompt") {
		t.Fatalf("unexpected use result: name=%q content=%q", name, content)
	}

	if err := ConfigSet("canonicalDir.project", "./custom-skills"); err != nil {
		t.Fatal(err)
	}
	project, _, err := ConfigGet()
	if err != nil {
		t.Fatal(err)
	}
	if project != "./custom-skills" {
		t.Fatalf("unexpected config: %q", project)
	}
}

func TestSyncFromNodeModulesAndPackageJSON(t *testing.T) {
	setupHome(t)
	cwd := t.TempDir()
	skillDir := filepath.Join(cwd, "node_modules", "my-pkg", "skills", "synced-skill")
	makeSkill(t, skillDir, "synced-skill", "from node_modules")
	if err := os.WriteFile(filepath.Join(cwd, "package.json"), []byte(`{"skills":["npm:my-pkg"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	results := Sync(context.Background(), SyncOptions{Cwd: cwd, Agents: []agent.AgentType{agent.AgentUniversal}})
	if len(results) == 0 {
		t.Fatalf("expected sync results")
	}
	for _, r := range results {
		if r.Err != nil {
			t.Fatalf("sync error for %s: %v", r.Name, r.Err)
		}
	}
	canonical := filepath.Join(cwd, ".agents", "skills", "synced-skill", "SKILL.md")
	if _, err := os.Stat(canonical); err != nil {
		t.Fatalf("synced skill missing: %v", err)
	}
	lockFile, err := lock.ReadLocalLock(cwd)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := lockFile.Skills["synced-skill"]; !ok {
		t.Fatalf("synced skill not recorded in lock: %+v", lockFile)
	}
}

func TestRemoveWithAgentFilterKeepsCanonicalWhenStillReferenced(t *testing.T) {
	setupHome(t)
	cwd := t.TempDir()
	srcRoot := t.TempDir()
	makeSkill(t, filepath.Join(srcRoot, "demo"), "demo", "v1")
	fetched, err := FetchSource(context.Background(), srcRoot, cwd, false)
	if err != nil {
		t.Fatal(err)
	}
	results := InstallFetched(context.Background(), fetched, InstallOptions{
		Cwd: cwd, Agents: []agent.AgentType{"claude-code", "windsurf"},
	})
	fetched.Cleanup()
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("install failed: %+v", results)
	}
	removed := Remove([]string{"demo"}, RemoveOptions{Cwd: cwd, Agents: []agent.AgentType{"claude-code"}})
	if len(removed) != 1 || removed[0].Err != nil {
		t.Fatalf("remove failed: %+v", removed)
	}
	if _, err := os.Lstat(filepath.Join(cwd, ".claude", "skills", "demo")); !os.IsNotExist(err) {
		t.Fatalf("claude link still exists")
	}
	if _, err := os.Stat(filepath.Join(cwd, ".agents", "skills", "demo", "SKILL.md")); err != nil {
		t.Fatalf("canonical should remain after removing only one agent link: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(cwd, ".windsurf", "skills", "demo")); err != nil {
		t.Fatalf("windsurf link should remain: %v", err)
	}
}

func TestPopularSkillsParsesHomepage(t *testing.T) {
	setupHome(t)
	html := `<!DOCTYPE html><html><body>
<a href="/_next/static/chunk.js">asset</a>
<a href="/vercel-labs/skills/find-skills"><span>1</span><span>find-skills</span><span>vercel-labs/skills</span><svg><path d="M0 0"/></svg><span>4.9M</span></a>
<a href="/mattpocock/skills/grill-me"><span>2</span><span>grill-me</span><span>mattpocock/skills</span><svg><path d="M0 0"/></svg><span>12K</span></a>
</body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()
	t.Setenv("SKILLS_API_URL", srv.URL)
	results, err := PopularSkills(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 popular skills, got %+v", results)
	}
	if results[0].Name != "find-skills" || results[0].Source != "vercel-labs/skills" || results[0].Installs != 4_900_000 {
		t.Fatalf("unexpected first result: %+v", results[0])
	}
	if results[1].Name != "grill-me" || results[1].Source != "mattpocock/skills" || results[1].Installs != 12_000 {
		t.Fatalf("unexpected second result: %+v", results[1])
	}
}

func TestPopularSourcesAggregates(t *testing.T) {
	setupHome(t)
	html := `<a href="/a/one/s1"> 1 s1 a/one <svg><path d="M0 0"/></svg> 100K </a>
<a href="/a/one/s2"> 2 s2 a/one <svg><path d="M0 0"/></svg> 50K </a>
<a href="/b/two/s3"> 3 s3 b/two <svg><path d="M0 0"/></svg> 80K </a>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()
	t.Setenv("SKILLS_API_URL", srv.URL)
	sources, err := PopularSources(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 2 {
		t.Fatalf("expected 2 sources, got %+v", sources)
	}
	if sources[0].Source != "a/one" || sources[0].Skills != 2 || sources[0].Installs != 150_000 {
		t.Fatalf("unexpected first source: %+v", sources[0])
	}
	if sources[1].Source != "b/two" || sources[1].Skills != 1 || sources[1].Installs != 80_000 {
		t.Fatalf("unexpected second source: %+v", sources[1])
	}
}
