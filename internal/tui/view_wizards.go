package tui

import (
	"fmt"
	"strings"

	"github.com/kianooshaz/skillup/internal/agent"
)

func (m *Model) addSourceView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  Add skill"))
	b.WriteString("\n\n")
	b.WriteString("  " + mutedStyle.Render("Source (owner/repo, local path, git URL, SKILL.md or archive URL):") + "\n")
	b.WriteString("  " + m.sourceInput.View() + "\n\n")
	depth := checkboxEmpty
	if m.addFullDepth {
		depth = checkboxSelected
	}
	b.WriteString(fmt.Sprintf("  %s %s  %s\n", depth, "Search all subdirectories (full depth)", dimmedStyle.Render("Tab to toggle")))
	if m.statusMsg != "" {
		style := infoStyle
		if m.statusIsErr {
			style = errorStyle
		}
		b.WriteString("\n  " + style.Render(m.statusMsg) + "\n")
	}
	b.WriteString("\n  " + infoStyle.Render("Enter") + " " + dimmedStyle.Render("Fetch source") + "    " +
		infoStyle.Render("Esc") + " " + dimmedStyle.Render("Cancel") + "\n")
	return appStyle.Render(b.String())
}

func (m *Model) addSelectView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  Select skills to install"))
	b.WriteString("\n\n")
	if len(m.fetchedGroups) == 1 && m.fetchedGroups[0] != nil {
		b.WriteString(fmt.Sprintf("  %s %s\n\n", mutedStyle.Render("Source:"), m.fetchedGroups[0].Source.Raw))
	} else if len(m.fetchedGroups) > 1 {
		b.WriteString(fmt.Sprintf("  %s %d sources\n\n", mutedStyle.Render("Source:"), len(m.fetchedGroups)))
	}
	if len(m.addSkills) == 0 {
		b.WriteString(dimmedStyle.Render("  No skills found in source.") + "\n")
	} else {
		h := m.addSkillHeight()
		end := min(m.addSkillTop+h, len(m.addSkills))
		for i := m.addSkillTop; i < end; i++ {
			ws := m.addSkills[i]
			check := checkboxEmpty
			if m.addSelectedSkills[ws.key] {
				check = checkboxSelected
			}
			line := fmt.Sprintf("  %s %s  %s", check, padRight(ws.skill.Name, 30), dimmedStyle.Render(truncate(ws.skill.Description, max(m.width-48, 20))))
			if i == m.addCursor {
				line = cursorStyle.Render(line)
			}
			b.WriteString(line + "\n")
		}
	}
	if m.statusMsg != "" {
		style := infoStyle
		if m.statusIsErr {
			style = errorStyle
		}
		b.WriteString("\n  " + style.Render(m.statusMsg) + "\n")
	}
	b.WriteString("\n  " + dimmedStyle.Render("↑/↓ Navigate  Space Select  a All  n None  Enter Continue  Esc Cancel") + "\n")
	return appStyle.Render(b.String())
}

func (m *Model) addAgentsView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  Choose agents and scope"))
	b.WriteString("\n\n")
	scope := "project"
	if m.wizardGlobal {
		scope = "global"
	}
	mode := "symlink"
	if m.wizardCopy {
		mode = "copy"
	}
	names := m.selectedAddSkillNames()
	b.WriteString(fmt.Sprintf("  %s %s    %s %s    %s %s    %s %d\n\n",
		mutedStyle.Render("Scope:"), infoStyle.Render(scope),
		mutedStyle.Render("Mode:"), infoStyle.Render(mode),
		mutedStyle.Render("Skills:"), infoStyle.Render(fmt.Sprintf("%d", len(names))),
		mutedStyle.Render("Selected agents:"), len(m.selectedAddAgents()),
	))
	b.WriteString(fmt.Sprintf("  %s %s\n", mutedStyle.Render("Skills:"), strings.Join(names, ", ")))
	b.WriteString(fmt.Sprintf("  %s %s\n", mutedStyle.Render("Options:"),
		dimmedStyle.Render("Tab/g scope · c copy/symlink · * all · 0 none · t detected")))
	b.WriteString("  " + dimmedStyle.Render("Active/detected agents are shown first with ●; Space toggles any agent.") + "\n\n")
	h := m.addAgentHeight()
	end := min(m.addAgentTop+h, len(m.addAgentList))
	detected := m.detectedAgentSet()
	for i := m.addAgentTop; i < end; i++ {
		a := m.addAgentList[i]
		cfg := agent.Agents[a]
		selected := m.addSelectedAgents[a]
		isDetected := detected[a]
		check := checkboxEmpty
		if selected {
			check = checkboxSelected
		}
		label := string(a)
		if cfg.DisplayName != "" && cfg.DisplayName != label {
			label = fmt.Sprintf("%s (%s)", cfg.DisplayName, a)
		}
		marker := "  "
		if isDetected {
			marker = successStyle.Render("● ")
		}
		// Detected/active agents are highlighted; the rest stay dimmed.
		labelCell := padRight(label, 36)
		stateCell := padRight("", 10)
		if selected && isDetected {
			stateCell = successStyle.Render(padRight("detected", 10))
		} else if isDetected {
			stateCell = warningStyle.Render(padRight("detected", 10))
		} else if selected {
			stateCell = infoStyle.Render(padRight("selected", 10))
		}
		if isDetected {
			labelCell = accentStyle.Render(labelCell)
		} else {
			labelCell = mutedStyle.Render(labelCell)
		}
		line := fmt.Sprintf("  %s %s %s %s", check, marker, labelCell, stateCell)
		if i == m.addAgentCursor {
			line = cursorStyle.Render(line)
		}
		b.WriteString(line + "\n")
	}
	if m.statusMsg != "" {
		style := infoStyle
		if m.statusIsErr {
			style = errorStyle
		}
		b.WriteString("\n  " + style.Render(m.statusMsg) + "\n")
	}
	b.WriteString("\n  " + dimmedStyle.Render("↑/↓ Navigate  Space Toggle  Enter Continue  Esc Back") + "\n")
	return appStyle.Render(b.String())
}

func (m *Model) findView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  Find skills on skills.sh"))
	b.WriteString("\n\n")
	b.WriteString("  " + infoStyle.Render("Search:") + " " + m.findInput.View() + "\n")
	if m.findPopular && !m.findSearched {
		b.WriteString("\n  " + dimmedStyle.Render("Most installed skills on skills.sh") + "\n")
	}
	if m.findSearching {
		label := "Searching..."
		if !m.findSearched {
			label = "Loading popular skills..."
		}
		b.WriteString("\n  " + m.spinner.View() + " " + dimmedStyle.Render(label) + "\n")
	}
	if m.findError != "" {
		b.WriteString("\n  " + errorStyle.Render(markerError+" "+m.findError) + "\n")
	}
	if m.findSearched && !m.findSearching && m.findError == "" && len(m.findResults) == 0 {
		b.WriteString("\n  " + dimmedStyle.Render("  No results found.") + "\n")
	}
	if len(m.findResults) > 0 {
		b.WriteString("\n")
		header := fmt.Sprintf("  %s %s %s %s", "  ", padRight("Skill", 28), padRight("Source", 38), padRight("Installs", 8))
		b.WriteString(dimmedStyle.Render(header) + "\n")
		b.WriteString(dimmedStyle.Render(strings.Repeat("─", max(m.width-4, 50))) + "\n")
		h := m.findHeight()
		end := min(m.findTop+h, len(m.findResults))
		for i := m.findTop; i < end; i++ {
			r := m.findResults[i]
			installed := m.isFindInstalled(r)
			check := checkboxEmpty
			if installed {
				check = successStyle.Render(markerSuccess)
			} else if m.findSelected[findResultKey(r)] {
				check = checkboxSelected
			}
			nameCell := padRight(r.Name, 28)
			sourceCell := padRight(r.Source, 38)
			countCell := fmt.Sprintf("%-8s", compactCount(r.Installs))
			if installed {
				line := fmt.Sprintf("  %s %s %s %s %s",
					check,
					mutedStyle.Render(nameCell),
					mutedStyle.Render(sourceCell),
					mutedStyle.Render(countCell),
					successStyle.Render("installed"))
				if !m.findFocusInput && i == m.findCursor {
					line = cursorStyle.Render(line)
				}
				b.WriteString(line + "\n")
				continue
			}
			line := fmt.Sprintf("  %s %s %s %s", check, nameCell, sourceCell, countCell)
			if !m.findFocusInput && i == m.findCursor {
				line = cursorStyle.Render(line)
			}
			b.WriteString(line + "\n")
		}
	}
	b.WriteString("\n")
	if m.findFocusInput {
		if len(m.findResults) > 0 {
			b.WriteString("  " + dimmedStyle.Render("Type query  Enter Search  Tab Browse  Esc Back"))
		} else {
			b.WriteString("  " + dimmedStyle.Render("Type query  Enter Search  Esc Back"))
		}
	} else {
		if n := len(m.findSelected); n > 0 {
			b.WriteString(fmt.Sprintf("  %s %d selected\n", accentStyle.Render("●"), n))
		}
		b.WriteString("  " + dimmedStyle.Render("↑/↓ Navigate  Space Select  a All  n None  Enter Install  / New search  Esc Back"))
	}
	b.WriteString("\n")
	return appStyle.Render(b.String())
}

func (m *Model) findHeight() int {
	h := m.height - 14
	if h < 3 {
		h = 3
	}
	return h
}

func (m *Model) initView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  Init new skill"))
	b.WriteString("\n\n")
	b.WriteString("  " + mutedStyle.Render("Skill name (leave empty to create ./SKILL.md):") + "\n")
	b.WriteString("  " + m.initInput.View() + "\n\n")
	b.WriteString("  " + infoStyle.Render("Enter") + " " + dimmedStyle.Render("Create template") + "    " +
		infoStyle.Render("Esc") + " " + dimmedStyle.Render("Cancel") + "\n")
	return appStyle.Render(b.String())
}

func (m *Model) configView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  Configuration"))
	b.WriteString("\n\n")
	b.WriteString("  " + mutedStyle.Render("Project canonical directory:") + "\n")
	b.WriteString("  " + m.cfgProjectInput.View() + "\n\n")
	b.WriteString("  " + mutedStyle.Render("Global canonical directory:") + "\n")
	b.WriteString("  " + m.cfgGlobalInput.View() + "\n\n")
	b.WriteString("  " + dimmedStyle.Render("Tab Switch field  Enter Save  Esc Cancel") + "\n")
	return appStyle.Render(b.String())
}

func (m *Model) useView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  Use a skill without installing"))
	b.WriteString("\n\n")
	b.WriteString("  " + mutedStyle.Render("Package and skill (package@skill):") + "\n")
	b.WriteString("  " + m.useInput.View() + "\n\n")
	b.WriteString("  " + infoStyle.Render("Enter") + " " + dimmedStyle.Render("Fetch prompt") + "    " +
		infoStyle.Render("Esc") + " " + dimmedStyle.Render("Cancel") + "\n")
	return appStyle.Render(b.String())
}

func (m *Model) useResultView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  " + m.useName))
	b.WriteString("\n\n")
	lines := strings.Split(m.useContent, "\n")
	visible := max(m.height-8, 5)
	start := m.useScroll
	if start > len(lines) {
		start = len(lines)
	}
	end := min(start+visible, len(lines))
	for _, line := range lines[start:end] {
		b.WriteString("  " + line + "\n")
	}
	b.WriteString("\n  " + dimmedStyle.Render(fmt.Sprintf("Lines %d-%d of %d  ↑/↓ Scroll  Esc/q Back", start+1, end, len(lines))) + "\n")
	return appStyle.Render(b.String())
}

func compactCount(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1_000)
	default:
		return fmt.Sprintf("%d", n)
	}
}

func (m *Model) sourcesView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  Popular sources on skills.sh"))
	b.WriteString("\n\n")
	b.WriteString("  " + dimmedStyle.Render("Sources ranked by total installs of their skills") + "\n")
	b.WriteString(fmt.Sprintf("  %s %s\n", infoStyle.Render("Search:"), m.sourcesInput.View()))
	if !m.sourcesFiltering && m.sourcesQuery != "" {
		list := m.filteredSources()
		b.WriteString(fmt.Sprintf("  %s %s  %s\n", dimmedStyle.Render("Filter:"), m.sourcesQuery,
			dimmedStyle.Render(fmt.Sprintf("(%d match%s)", len(list), plural(len(list), "", "es")))))
	}
	if m.sourcesSearching {
		b.WriteString("\n  " + m.spinner.View() + " " + dimmedStyle.Render("Loading popular sources...") + "\n")
	}
	if m.sourcesError != "" {
		b.WriteString("\n  " + errorStyle.Render(markerError+" "+m.sourcesError) + "\n")
		b.WriteString("  " + dimmedStyle.Render("Press r to retry.") + "\n")
	}
	list := m.filteredSources()
	if len(list) > 0 {
		b.WriteString("\n")
		header := fmt.Sprintf("  %s %s %s %s", "  ", padRight("Source", 40), padRight("Skills", 8), padRight("Installs", 9))
		b.WriteString(dimmedStyle.Render(header) + "\n")
		b.WriteString(dimmedStyle.Render(strings.Repeat("─", max(m.width-4, 50))) + "\n")
		h := m.sourcesHeight()
		end := min(m.sourcesTop+h, len(list))
		for i := m.sourcesTop; i < end; i++ {
			r := list[i]
			check := checkboxEmpty
			if m.sourcesSelected[r.Source] {
				check = checkboxSelected
			}
			line := fmt.Sprintf("  %s %s %s %s",
				check,
				padRight(r.Source, 40),
				padRight(fmt.Sprintf("%d", r.Skills), 8),
				compactCount(r.Installs))
			if i == m.sourcesCursor {
				line = cursorStyle.Render(line)
			}
			b.WriteString(line + "\n")
		}
	} else if m.sourcesQuery != "" && !m.sourcesSearching && m.sourcesError == "" && len(m.sourcesResults) > 0 {
		b.WriteString("\n  " + dimmedStyle.Render("No sources match the current filter.") + "\n")
	}
	b.WriteString("\n")
	if n := len(m.sourcesSelected); n > 0 {
		b.WriteString(fmt.Sprintf("  %s %d %s selected\n", accentStyle.Render("●"), n, plural(n, "source", "sources")))
	}
	if m.sourcesFiltering {
		b.WriteString("  " + dimmedStyle.Render("Type Search  ↑/↓ Navigate  Space Select  Enter/Tab Browse  a All  n None  r Refresh  Esc Clear") + "\n")
	} else {
		b.WriteString("  " + dimmedStyle.Render("↑/↓ Navigate  / Search  Space Select  a All  n None  Enter Install  r Refresh  Esc Back") + "\n")
	}
	return appStyle.Render(b.String())
}
