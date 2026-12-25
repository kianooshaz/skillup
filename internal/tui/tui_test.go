package tui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/manager"
	"github.com/kianooshaz/skillup/internal/skill"
)

func TestListViewRendersAndFilters(t *testing.T) {
	m := NewModel(Options{Cwd: t.TempDir(), NoCheck: true})
	m.width = 120
	m.height = 30
	m.items = []skill.InstalledSkill{
		{Name: "alpha", Scope: "project", Locked: true, Agents: []agent.AgentType{"claude-code"}, UpdateAvailable: true, UpdateChecked: true},
		{Name: "beta", Scope: "project", Locked: true, UpdateChecked: true},
		{Name: "gamma", Scope: "project", Untracked: true},
	}
	m.rebuildVisible()
	m.screen = screenList
	view := m.View()
	if !strings.Contains(view, "alpha") || !strings.Contains(view, "3 skills") {
		t.Fatalf("unexpected list view:\n%s", view)
	}
	if !strings.Contains(view, "↑ update") {
		t.Fatalf("expected update badge:\n%s", view)
	}
	m.query = "alp"
	m.rebuildVisible()
	if len(m.visible) != 1 || m.items[m.visible[0]].Name != "alpha" {
		t.Fatalf("filter failed: %+v", m.visible)
	}
	m.toggleCurrent()
	if !m.selected["alpha"] {
		t.Fatalf("selection did not toggle")
	}
}

func TestListViewShowsCheckErrorForCurrentSkill(t *testing.T) {
	m := NewModel(Options{Cwd: t.TempDir(), NoCheck: false})
	m.width = 120
	m.height = 30
	m.items = []skill.InstalledSkill{
		{Name: "broken", Scope: "global", Locked: true, UpdateChecked: true, UpdateError: "network timeout"},
	}
	m.rebuildVisible()
	m.screen = screenList
	view := m.View()
	if !strings.Contains(view, "Check failed for broken") || !strings.Contains(view, "network timeout") {
		t.Fatalf("expected inline check error in list view:\n%s", view)
	}
	m.screen = screenDetail
	m.detailIndex = 0
	detail := m.View()
	if !strings.Contains(detail, "Check error:") || !strings.Contains(detail, "network timeout") {
		t.Fatalf("expected check error in detail view:\n%s", detail)
	}
}

func TestFindNavigationScrollsResults(t *testing.T) {
	m := NewModel(Options{Cwd: t.TempDir(), NoCheck: true})
	m.width = 100
	m.height = 16
	m.screen = screenFind
	m.findFocusInput = false
	for i := 0; i < 12; i++ {
		m.findResults = append(m.findResults, manager.FoundSkill{Name: fmt.Sprintf("skill-%c", rune('a'+i))})
	}
	m.findHeight() // ensure height is valid
	for i := 0; i < 10; i++ {
		_, _ = m.handleFindKey(tea.KeyMsg{Type: tea.KeyDown})
	}
	if m.findCursor != 10 {
		t.Fatalf("expected cursor 10, got %d", m.findCursor)
	}
	if m.findTop == 0 {
		t.Fatalf("expected result list to scroll, top still 0")
	}
	view := m.View()
	if !strings.Contains(view, "skill-k") {
		t.Fatalf("expected cursor row visible after scrolling:\n%s", view)
	}
	_, _ = m.handleFindKey(tea.KeyMsg{Type: tea.KeyUp})
	if m.findCursor != 9 {
		t.Fatalf("expected cursor 9 after up, got %d", m.findCursor)
	}
}

func TestFindViewAndConfirmViewRender(t *testing.T) {
	m := NewModel(Options{Cwd: t.TempDir(), NoCheck: true})
	m.width = 100
	m.height = 30
	m.screen = screenFind
	m.findFocusInput = true
	if v := m.View(); !strings.Contains(v, "Find skills") {
		t.Fatalf("unexpected find view:\n%s", v)
	}
	m.screen = screenConfirm
	m.confirmKind = confirmRemove
	m.confirmNames = []string{"alpha"}
	m.confirmMessage = "Remove 1 selected skill?"
	if v := m.View(); !strings.Contains(v, "alpha") || !strings.Contains(v, "Confirm") {
		t.Fatalf("unexpected confirm view:\n%s", v)
	}
}

func setupTUIHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	agent.RefreshAgents()
	t.Cleanup(func() { agent.RefreshAgents() })
	return home
}

func writeTUISkill(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: " + name + "\ndescription: " + name + " skill\n---\n\nbody\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func sendRune(t *testing.T, m *Model, r rune) tea.Cmd {
	t.Helper()
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	return cmd
}

func sendKey(t *testing.T, m *Model, k tea.KeyType) tea.Cmd {
	t.Helper()
	_, cmd := m.Update(tea.KeyMsg{Type: k})
	return cmd
}

func TestAddWizardFullFlow(t *testing.T) {
	setupTUIHome(t)
	cwd := t.TempDir()
	srcRoot := t.TempDir()
	writeTUISkill(t, filepath.Join(srcRoot, "demo"), "demo")

	m := NewModel(Options{Cwd: cwd, NoCheck: true})
	m.width = 120
	m.height = 30
	m.screen = screenList

	sendRune(t, m, '+')
	if m.screen != screenAddSource {
		t.Fatalf("expected add source screen, got %v", m.screen)
	}
	m.sourceInput.SetValue(srcRoot)
	cmd := sendKey(t, m, tea.KeyEnter)
	if cmd == nil {
		t.Fatalf("expected fetch command")
	}
	msg := cmd()
	if done, ok := msg.(addFetchDoneMsg); ok && done.err != nil {
		t.Fatalf("fetch failed: %v", done.err)
	}
	m.Update(msg)
	if m.screen != screenAddSelect {
		t.Fatalf("expected add select screen, got %v", m.screen)
	}
	if len(m.addSkills) != 1 || m.addSkills[0].skill.Name != "demo" {
		t.Fatalf("unexpected fetched skills: %+v", m.addSkills)
	}
	sendKey(t, m, tea.KeyEnter)
	if m.screen != screenAddAgents {
		t.Fatalf("expected agents screen, got %v", m.screen)
	}
	sendKey(t, m, tea.KeyEnter)
	if m.screen != screenConfirm {
		t.Fatalf("expected confirm screen, got %v", m.screen)
	}
	cmd = sendKey(t, m, tea.KeyEnter)
	if cmd == nil {
		t.Fatalf("expected install command")
	}
	msg = cmd()
	m.Update(msg)
	if m.screen != screenDone {
		t.Fatalf("expected done screen, got %v", m.screen)
	}
	view := m.View()
	if !strings.Contains(view, "Add complete") || !strings.Contains(view, "demo installed") {
		t.Fatalf("unexpected done view:\n%s", view)
	}
	if _, err := os.Stat(filepath.Join(cwd, ".agents", "skills", "demo", "SKILL.md")); err != nil {
		t.Fatalf("installed skill missing: %v", err)
	}
}

func TestFindFlowThroughSearchAndFetch(t *testing.T) {
	setupTUIHome(t)
	cwd := t.TempDir()
	srcRoot := t.TempDir()
	writeTUISkill(t, filepath.Join(srcRoot, "demo"), "demo")
	payload, _ := json.Marshal(map[string]any{
		"skills": []map[string]any{{
			"id": "owner/repo/demo", "name": "demo", "installs": 7, "source": srcRoot,
		}},
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	defer srv.Close()
	t.Setenv("SKILLS_API_URL", srv.URL)

	m := NewModel(Options{Cwd: cwd, NoCheck: true})
	m.width = 100
	m.height = 24
	m.screen = screenList

	sendRune(t, m, 'f')
	if m.screen != screenFind || !m.findFocusInput {
		t.Fatalf("expected find input screen")
	}
	m.findInput.SetValue("demo")
	cmd := sendKey(t, m, tea.KeyEnter)
	if cmd == nil {
		t.Fatalf("expected search command")
	}
	msg := cmd()
	m.Update(msg)
	if len(m.findResults) != 1 || m.findResults[0].Name != "demo" || m.findFocusInput {
		t.Fatalf("unexpected find results: %+v", m.findResults)
	}
	view := m.View()
	if !strings.Contains(view, "demo") || !strings.Contains(view, "7") {
		t.Fatalf("unexpected find view:\n%s", view)
	}
	cmd = sendKey(t, m, tea.KeyEnter)
	if cmd == nil {
		t.Fatalf("expected fetch command")
	}
	msg = cmd()
	m.Update(msg)
	if m.screen != screenAddAgents {
		t.Fatalf("expected agents screen after find fetch, got %v", m.screen)
	}
	if len(m.fetchedGroups) != 1 || len(m.fetchedGroups[0].Skills) != 1 || m.fetchedGroups[0].Skills[0].Name != "demo" {
		t.Fatalf("unexpected fetched result: %+v", m.fetchedGroups)
	}
	m.cancelWizard()
}

func TestRemoveConfirmCancelAndConfirm(t *testing.T) {
	setupTUIHome(t)
	m := NewModel(Options{Cwd: t.TempDir(), NoCheck: true})
	m.width = 100
	m.height = 24
	m.items = []skill.InstalledSkill{{Name: "demo", Scope: "project", Locked: true}}
	m.rebuildVisible()
	m.screen = screenList
	m.selected["demo"] = true

	sendRune(t, m, 'x')
	if m.screen != screenConfirm || m.confirmKind != confirmRemove {
		t.Fatalf("expected remove confirm screen")
	}
	sendKey(t, m, tea.KeyEsc)
	if m.screen != screenList {
		t.Fatalf("expected back to list after cancel")
	}
	sendRune(t, m, 'x')
	cmd := sendKey(t, m, tea.KeyEnter)
	if m.screen != screenProcessing || m.confirmKind != confirmRemove || cmd == nil {
		t.Fatalf("expected processing screen with command")
	}
	msg := cmd()
	if _, ok := msg.(removeDoneMsg); !ok {
		t.Fatalf("expected removeDoneMsg, got %T", msg)
	}
}

func TestFindMultiSelectAcrossSources(t *testing.T) {
	setupTUIHome(t)
	cwd := t.TempDir()
	srcA := t.TempDir()
	srcB := t.TempDir()
	writeTUISkill(t, filepath.Join(srcA, "alpha"), "alpha")
	writeTUISkill(t, filepath.Join(srcB, "beta"), "beta")

	m := NewModel(Options{Cwd: cwd, NoCheck: true})
	m.width = 100
	m.height = 24
	m.screen = screenFind
	m.findFocusInput = false
	m.findResults = []manager.FoundSkill{
		{Name: "alpha", Source: srcA, Slug: "src-a/alpha"},
		{Name: "beta", Source: srcB, Slug: "src-b/beta"},
	}
	m.findSelected = map[string]bool{}

	sendKey(t, m, tea.KeySpace)
	sendKey(t, m, tea.KeyDown)
	sendKey(t, m, tea.KeySpace)
	if len(m.findSelected) != 2 {
		t.Fatalf("expected 2 selected find results, got %+v", m.findSelected)
	}
	view := m.View()
	if !strings.Contains(view, "2 selected") {
		t.Fatalf("expected selected count in view:\n%s", view)
	}
	cmd := sendKey(t, m, tea.KeyEnter)
	if cmd == nil {
		t.Fatalf("expected fetch command")
	}
	msg := cmd()
	if done, ok := msg.(findFetchDoneMsg); ok && done.err != nil {
		t.Fatalf("fetch failed: %v", done.err)
	}
	m.Update(msg)
	if m.screen != screenAddAgents {
		t.Fatalf("expected agents screen, got %v", m.screen)
	}
	if len(m.fetchedGroups) != 2 {
		t.Fatalf("expected 2 fetched groups, got %d", len(m.fetchedGroups))
	}
	if len(m.addSkills) != 2 {
		t.Fatalf("expected 2 wizard skills, got %d", len(m.addSkills))
	}
	m.cancelWizard()
	if len(m.fetchedGroups) != 0 {
		t.Fatalf("wizard not cleaned up")
	}
}

func TestFindShowsPopularSkillsByDefault(t *testing.T) {
	setupTUIHome(t)
	html := `<a href="/vercel-labs/skills/find-skills"> 1 find-skills vercel-labs/skills <svg><path d="M0 0"/></svg> 4.9M </a>
<a href="/mattpocock/skills/grill-me"> 2 grill-me mattpocock/skills <svg><path d="M0 0"/></svg> 12K </a>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()
	t.Setenv("SKILLS_API_URL", srv.URL)

	m := NewModel(Options{Cwd: t.TempDir(), NoCheck: true})
	m.width = 110
	m.height = 24
	m.screen = screenList
	cmd := sendRune(t, m, 'f')
	if cmd == nil {
		t.Fatalf("expected popular fetch command")
	}
	if !m.findSearching {
		t.Fatalf("expected loading state for popular skills")
	}
	msg := cmd()
	m.Update(msg)
	if m.findSearching || len(m.findResults) != 2 || !m.findPopular {
		t.Fatalf("unexpected popular state: searching=%v results=%+v popular=%v", m.findSearching, m.findResults, m.findPopular)
	}
	view := m.View()
	if !strings.Contains(view, "Most installed skills") || !strings.Contains(view, "find-skills") {
		t.Fatalf("expected popular list in view:\n%s", view)
	}
	// Tab moves focus to the results so the default list can be browsed/selected.
	sendKey(t, m, tea.KeyTab)
	if m.findFocusInput {
		t.Fatalf("expected result focus after Tab")
	}
	sendKey(t, m, tea.KeySpace)
	if len(m.findSelected) != 1 {
		t.Fatalf("expected selected popular result, got %+v", m.findSelected)
	}
}

func TestFindMarksInstalledAndBlocksSelection(t *testing.T) {
	home := setupTUIHome(t)
	cwd := t.TempDir()
	writeTUISkill(t, filepath.Join(home, ".agents", "skills", "find-skills"), "find-skills")

	m := NewModel(Options{Cwd: cwd, NoCheck: true})
	m.width = 110
	m.height = 24
	m.screen = screenFind
	m.findFocusInput = false
	m.findResults = []manager.FoundSkill{
		{Name: "find-skills", Source: "vercel-labs/skills", Slug: "vercel-labs/skills/find-skills", Installs: 4_900_000},
		{Name: "grill-me", Source: "mattpocock/skills", Slug: "mattpocock/skills/grill-me", Installs: 1_800_000},
	}
	m.findSelected = map[string]bool{}
	m.refreshFindInstalled()

	view := m.View()
	if !strings.Contains(view, "installed") || !strings.Contains(view, "✓") {
		t.Fatalf("expected installed marker in view:\n%s", view)
	}
	// Selecting the already-installed row must be ignored.
	sendKey(t, m, tea.KeySpace)
	if len(m.findSelected) != 0 {
		t.Fatalf("installed skill should not be selectable: %+v", m.findSelected)
	}
	// Select all only picks non-installed rows.
	sendRune(t, m, 'a')
	if len(m.findSelected) != 1 || !m.findSelected["mattpocock/skills/grill-me"] {
		t.Fatalf("expected only non-installed skill selected: %+v", m.findSelected)
	}
	// Pressing Enter on the installed row does not start a fetch.
	m.findSelected = map[string]bool{}
	m.findCursor = 0
	if cmd := sendKey(t, m, tea.KeyEnter); cmd != nil {
		t.Fatalf("installed skill should not trigger fetch")
	}
}

func TestSourcesScreenSelectsAndFetchesWholeSource(t *testing.T) {
	setupTUIHome(t)
	cwd := t.TempDir()
	srcRoot := t.TempDir()
	writeTUISkill(t, filepath.Join(srcRoot, "one"), "one")
	writeTUISkill(t, filepath.Join(srcRoot, "two"), "two")

	m := NewModel(Options{Cwd: cwd, NoCheck: true})
	m.width = 110
	m.height = 24
	m.screen = screenList
	cmd := sendRune(t, m, 'S')
	if cmd == nil || m.screen != screenSources || !m.sourcesSearching {
		t.Fatalf("expected sources screen loading")
	}
	msg := cmd()
	if _, ok := msg.(sourcesDoneMsg); !ok {
		t.Fatalf("expected sourcesDoneMsg, got %T", msg)
	}
	m.Update(sourcesDoneMsg{results: []manager.PopularSource{
		{Source: srcRoot, Skills: 2, Installs: 150_000},
		{Source: "other/repo", Skills: 1, Installs: 80_000},
	}})
	if m.sourcesSearching || len(m.sourcesResults) != 2 {
		t.Fatalf("unexpected sources state: %+v", m.sourcesResults)
	}
	view := m.View()
	if !strings.Contains(view, "Popular sources") || !strings.Contains(view, "150.0K") {
		t.Fatalf("unexpected sources view:\n%s", view)
	}
	sendKey(t, m, tea.KeySpace)
	if !m.sourcesSelected[srcRoot] {
		t.Fatalf("source not selected")
	}
	cmd = sendKey(t, m, tea.KeyEnter)
	if cmd == nil {
		t.Fatalf("expected fetch command")
	}
	msg = cmd()
	if done, ok := msg.(sourcesFetchDoneMsg); ok && done.err != nil {
		t.Fatalf("fetch failed: %v", done.err)
	}
	m.Update(msg)
	if m.screen != screenAddSelect {
		t.Fatalf("expected add select screen, got %v", m.screen)
	}
	if len(m.addSkills) != 2 {
		t.Fatalf("expected all 2 source skills, got %d", len(m.addSkills))
	}
	if len(m.selectedAddSkillNames()) != 2 {
		t.Fatalf("expected whole source preselected, got %v", m.selectedAddSkillNames())
	}
	m.cancelWizard()
}
