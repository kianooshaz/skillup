package tui

import (
	"fmt"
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
