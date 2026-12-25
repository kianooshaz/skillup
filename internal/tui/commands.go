package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/manager"
	"github.com/kianooshaz/skillup/internal/source"
)

func updateCmd(names []string, opts manager.UpdateOptions) tea.Cmd {
	return func() tea.Msg {
		results := manager.Update(context.Background(), names, opts, nil)
		return updateDoneMsg{results: results}
	}
}

func removeCmd(names []string, opts manager.RemoveOptions) tea.Cmd {
	return func() tea.Msg {
		results := manager.Remove(names, opts)
		return removeDoneMsg{results: results}
	}
}

func restoreCmd(opts manager.UpdateOptions) tea.Cmd {
	return func() tea.Msg {
		results := manager.Restore(context.Background(), opts, nil)
		return updateDoneMsg{results: results, restore: true}
	}
}

func syncCmd(opts manager.SyncOptions) tea.Cmd {
	return func() tea.Msg {
		results := manager.Sync(context.Background(), opts)
		return syncDoneMsg{results: results}
	}
}

func addInstallCmd(fetched *source.FetchedSource, opts manager.InstallOptions) tea.Cmd {
	return func() tea.Msg {
		if fetched != nil {
			defer fetched.Cleanup()
		}
		results := manager.InstallFetched(context.Background(), fetched, opts)
		if len(opts.Agents) > 0 {
			names := make([]string, 0, len(opts.Agents))
			for _, a := range opts.Agents {
				names = append(names, string(a))
			}
			_ = manager.SaveSelectedAgents(names)
		}
		return addInstallDoneMsg{results: results}
	}
}

func addFetchCmd(input, cwd string, fullDepth bool) tea.Cmd {
	return func() tea.Msg {
		fetched, err := manager.FetchSource(context.Background(), input, cwd, fullDepth)
		return addFetchDoneMsg{fetched: fetched, err: err}
	}
}

func findSearchCmd(query string) tea.Cmd {
	return func() tea.Msg {
		results, err := manager.SearchSkills(context.Background(), query, "")
		return findSearchDoneMsg{results: results, err: err}
	}
}

func findFetchCmd(result manager.FoundSkill, cwd string) tea.Cmd {
	return func() tea.Msg {
		parsed, err := source.ParseSource(result.Source, cwd)
		if err != nil {
			return findFetchDoneMsg{err: err}
		}
		parsed.SkillName = result.Name
		fetched, err := source.Fetch(context.Background(), parsed, false)
		return findFetchDoneMsg{fetched: fetched, err: err}
	}
}

func useCmd(input, cwd string) tea.Cmd {
	return func() tea.Msg {
		name, content, err := manager.Use(context.Background(), input, cwd)
		return useDoneMsg{name: name, content: content, err: err}
	}
}

func initCmd(name, cwd string) tea.Cmd {
	return func() tea.Msg {
		path, err := manager.InitSkill(name, cwd)
		return initDoneMsg{path: path, err: err}
	}
}

func configCmd(project, global string) tea.Cmd {
	return func() tea.Msg {
		if err := manager.ConfigSet("canonicalDir.project", project); err != nil {
			return configDoneMsg{err: err}
		}
		if err := manager.ConfigSet("canonicalDir.global", global); err != nil {
			return configDoneMsg{err: err}
		}
		return configDoneMsg{}
	}
}

// Ensure agent package is referenced for future wizard helpers.
var _ = agent.AgentUniversal
