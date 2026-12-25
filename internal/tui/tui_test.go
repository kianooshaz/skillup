package tui

import (
	"strings"
	"testing"

	"github.com/kianooshaz/skillup/internal/agent"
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
