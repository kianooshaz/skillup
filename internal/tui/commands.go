package tui

import (
	"context"
	"fmt"
	"strings"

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

func addInstallGroupsCmd(groups []*source.FetchedSource, selected map[int][]string, opts manager.InstallOptions) tea.Cmd {
	return func() tea.Msg {
		defer func() {
			for _, g := range groups {
				if g != nil {
					g.Cleanup()
				}
			}
		}()
		var results []manager.InstallResult
		for gi, g := range groups {
			names := selected[gi]
			if g == nil || len(names) == 0 {
				continue
			}
			groupOpts := opts
			groupOpts.SkillNames = names
			results = append(results, manager.InstallFetched(context.Background(), g, groupOpts)...)
		}
		if len(selected) > 0 && len(opts.Agents) > 0 {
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

func sourcesCmd() tea.Cmd {
	return func() tea.Msg {
		results, err := manager.PopularSources(context.Background())
		return sourcesDoneMsg{results: results, err: err}
	}
}

func fetchSourcesCmd(results []manager.PopularSource, cwd string) tea.Cmd {
	return func() tea.Msg {
		var groups []*source.FetchedSource
		cleanupAll := func() {
			for _, g := range groups {
				if g != nil {
					g.Cleanup()
				}
			}
		}
		for _, r := range results {
			parsed, err := source.ParseSource(r.Source, cwd)
			if err != nil {
				cleanupAll()
				return sourcesFetchDoneMsg{err: err}
			}
			fetched, err := source.Fetch(context.Background(), parsed, true)
			if err != nil {
				cleanupAll()
				return sourcesFetchDoneMsg{err: err}
			}
			groups = append(groups, fetched)
		}
		return sourcesFetchDoneMsg{groups: groups}
	}
}

func findPopularCmd() tea.Cmd {
	return func() tea.Msg {
		results, err := manager.PopularSkills(context.Background())
		return findPopularDoneMsg{results: results, err: err}
	}
}

func findSearchCmd(query string) tea.Cmd {
	return func() tea.Msg {
		results, err := manager.SearchSkills(context.Background(), query, "")
		return findSearchDoneMsg{results: results, err: err}
	}
}

func findFetchManyCmd(results []manager.FoundSkill, cwd string) tea.Cmd {
	return func() tea.Msg {
		type reqGroup struct {
			source string
			names  []string
			seen   map[string]bool
		}
		var order []string
		groups := map[string]*reqGroup{}
		for _, r := range results {
			g, ok := groups[r.Source]
			if !ok {
				g = &reqGroup{source: r.Source, seen: map[string]bool{}}
				groups[r.Source] = g
				order = append(order, r.Source)
			}
			if !g.seen[strings.ToLower(r.Name)] {
				g.seen[strings.ToLower(r.Name)] = true
				g.names = append(g.names, r.Name)
			}
		}
		var out []*source.FetchedSource
		cleanupAll := func() {
			for _, g := range out {
				if g != nil {
					g.Cleanup()
				}
			}
		}
		for _, key := range order {
			rg := groups[key]
			parsed, err := source.ParseSource(rg.source, cwd)
			if err != nil {
				cleanupAll()
				return findFetchDoneMsg{err: err}
			}
			fetched, err := source.Fetch(context.Background(), parsed, true)
			if err != nil {
				cleanupAll()
				return findFetchDoneMsg{err: err}
			}
			var skills []source.FetchedSkill
			seen := map[string]bool{}
			for _, s := range fetched.Skills {
				for _, want := range rg.names {
					if strings.EqualFold(s.Name, want) || strings.EqualFold(s.Name, agent.SanitizeName(want)) {
						if !seen[s.Name] {
							seen[s.Name] = true
							skills = append(skills, s)
						}
					}
				}
			}
			if len(skills) == 0 {
				fetched.Cleanup()
				cleanupAll()
				return findFetchDoneMsg{err: fmt.Errorf("skill not found in %s", rg.source)}
			}
			filtered := *fetched
			filtered.Skills = skills
			out = append(out, &filtered)
		}
		return findFetchDoneMsg{groups: out}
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
