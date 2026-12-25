package tui

import (
	"fmt"
	"strings"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/skill"
)

func (m *Model) scopeName() string {
	if m.global {
		return "global"
	}
	return "project"
}

// View implements tea.Model.
func (m *Model) View() string {
	switch m.screen {
	case screenLoading:
		return m.loadingView()
	case screenList:
		return m.listView()
	case screenDetail:
		return m.detailView()
	case screenSkipped:
		return m.skippedView()
	case screenConfirm:
		return m.confirmView()
	case screenProcessing:
		return m.processingView()
	case screenDone:
		return m.doneView()
	case screenHelp:
		return m.helpView()
	case screenAddSource:
		return m.addSourceView()
	case screenAddSelect:
		return m.addSelectView()
	case screenAddAgents:
		return m.addAgentsView()
	case screenFind:
		return m.findView()
	case screenInit:
		return m.initView()
	case screenConfig:
		return m.configView()
	case screenUse:
		return m.useView()
	case screenUseResult:
		return m.useResultView()
	case screenSources:
		return m.sourcesView()
	}
	return ""
}

func (m *Model) loadingView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  skillup — Agent Skills manager"))
	b.WriteString("\n\n")
	b.WriteString(fmt.Sprintf("  %s %s\n", m.spinner.View(), infoStyle.Render(m.loadingItem)))
	if m.loadingTotal > 0 {
		b.WriteString(fmt.Sprintf("  %s %d of %d\n", dimmedStyle.Render("·"), m.loadingDone, m.loadingTotal))
	}
	if m.statusMsg != "" {
		b.WriteString("\n  " + m.statusMsg + "\n")
	}
	b.WriteString("\n")
	b.WriteString("  " + infoStyle.Render("q") + " " + dimmedStyle.Render("Cancel") + "\n")
	return appStyle.Render(b.String())
}

func (m *Model) listView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  skillup — Agent Skills manager"))
	b.WriteString("\n\n")

	scopeBadge := infoStyle.Render(m.scopeName())
	counts := m.countsSummary()
	b.WriteString(fmt.Sprintf("  %s  %s\n", scopeBadge, subtitleStyle.Render(counts)))

	if m.statusMsg != "" {
		style := infoStyle
		if m.statusIsErr {
			style = errorStyle
		}
		b.WriteString("  " + style.Render(m.statusMsg) + "\n")
	}
	if m.searching {
		b.WriteString(fmt.Sprintf("  %s %s█\n", infoStyle.Render("Search:"), m.query))
	} else if m.query != "" {
		b.WriteString(fmt.Sprintf("  %s %s  %s\n", dimmedStyle.Render("Filter:"), m.query,
			dimmedStyle.Render(fmt.Sprintf("(%d match%s)", len(m.visible), plural(len(m.visible), "", "es")))))
	}
	if m.loadingStage == "checking" || (m.loadingStage == "discovering" && m.screen == screenList) {
		line := m.loadingItem
		if m.loadingTotal > 0 {
			line += fmt.Sprintf(" (%d/%d)", m.loadingDone, m.loadingTotal)
		}
		b.WriteString("  " + m.spinner.View() + " " + dimmedStyle.Render(line) + "\n")
	}
	b.WriteString("\n")

	if len(m.visible) == 0 {
		if m.query != "" {
			b.WriteString(dimmedStyle.Render("  No skills match the current filter.") + "\n")
		} else if len(m.items) == 0 {
			b.WriteString(dimmedStyle.Render("  No skills installed in this scope.") + "\n")
			b.WriteString(dimmedStyle.Render("  Press + to add a skill or f to search skills.sh.") + "\n")
		} else {
			b.WriteString(dimmedStyle.Render("  No skills match the current filter.") + "\n")
		}
	} else {
		header := fmt.Sprintf("  %s %s %s %s %s %s",
			"  ",
			padRight("Skill", nameColumnWidth),
			padRight("Status", statusColumnW),
			padRight("Agents", agentsColumnW),
			padRight("Source", sourceColumnW),
			"Update")
		b.WriteString(dimmedStyle.Render(header) + "\n")
		b.WriteString(dimmedStyle.Render(strings.Repeat("─", max(m.width-4, 50))) + "\n")
		h := m.listHeight()
		end := min(m.topIndex+h, len(m.visible))
		for row := m.topIndex; row < end; row++ {
			idx := m.visible[row]
			b.WriteString(m.renderSkillRow(m.items[idx], row == m.cursor))
			b.WriteString("\n")
		}
		if it := m.currentItem(); it != nil && it.UpdateError != "" {
			b.WriteString("\n  " + warningStyle.Render(markerWarning+" Check failed for "+it.Name+":") + "\n")
			b.WriteString("    " + errorStyle.Render(it.UpdateError) + "\n")
			b.WriteString("    " + dimmedStyle.Render("Press s to see every failed check.") + "\n")
		}
	}

	b.WriteString("\n")
	if m.loadingStage == "checking" {
		b.WriteString(fmt.Sprintf("  %s\n", dimmedStyle.Render(fmt.Sprintf("%d of %d skills match", len(m.visible), len(m.items)))))
	}
	if n := len(m.selected); n > 0 {
		b.WriteString(fmt.Sprintf("  %s %d selected\n", accentStyle.Render("●"), n))
	}
	b.WriteString("  ")
	if m.searching {
		b.WriteString(dimmedStyle.Render("Type Search  ↑/↓ Navigate  Space Select  Enter Apply  Esc Clear"))
	} else {
		b.WriteString(dimmedStyle.Render("↑/↓ Navigate  Space Select  / Search  d Details  Enter Update  x Remove  + Add  f Find"))
		b.WriteString("\n  ")
		b.WriteString(dimmedStyle.Render("Tab Scope  S Sources  i Restore  y Sync  N Init  c Config  u Use  ? Help  q Quit"))
	}
	b.WriteString("\n")
	return appStyle.Render(b.String())
}

func (m *Model) countsSummary() string {
	if len(m.items) == 0 {
		return "no skills"
	}
	updates, missing, modified, untracked, failed := 0, 0, 0, 0, 0
	for _, it := range m.items {
		switch {
		case it.Missing:
			missing++
		case it.UpdateAvailable:
			updates++
		case it.Modified:
			modified++
		case it.Untracked:
			untracked++
		}
		if it.UpdateError != "" {
			failed++
		}
	}
	parts := []string{fmt.Sprintf("%d %s", len(m.items), plural(len(m.items), "skill", "skills"))}
	if updates > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", updates, plural(updates, "update", "updates")))
	}
	if missing > 0 {
		parts = append(parts, fmt.Sprintf("%d missing", missing))
	}
	if modified > 0 {
		parts = append(parts, fmt.Sprintf("%d modified", modified))
	}
	if untracked > 0 {
		parts = append(parts, fmt.Sprintf("%d untracked", untracked))
	}
	if failed > 0 {
		parts = append(parts, fmt.Sprintf("%d check failed (s)", failed))
	}
	return strings.Join(parts, " · ")
}

func (m *Model) renderSkillRow(it skill.InstalledSkill, isCursor bool) string {
	check := checkboxEmpty
	if m.selected[it.Name] {
		check = checkboxSelected
	}
	status := it.Status()
	statusText := padRight(status, statusColumnW)
	switch status {
	case "tracked":
		statusText = successStyle.Render(statusText)
	case "missing":
		statusText = errorStyle.Render(statusText)
	case "modified":
		statusText = warningStyle.Render(statusText)
	case "untracked":
		statusText = mutedStyle.Render(statusText)
	}
	agentCount := fmt.Sprintf("%d", len(it.Agents))
	if len(it.Agents) == 0 {
		agentCount = "—"
	}
	update := ""
	switch {
	case it.Missing && it.Locked:
		update = successStyle.Render("↑ restore")
	case it.UpdateAvailable:
		update = successStyle.Render("↑ update")
	case it.UpdateError != "":
		update = warningStyle.Render("⚠ failed")
	case !it.UpdateChecked && !m.noCheck && it.Locked:
		update = dimmedStyle.Render("… checking")
	case it.Locked:
		update = dimmedStyle.Render("✓")
	}
	line := fmt.Sprintf("  %s %s %s %s %s %s",
		check,
		padRight(it.Name, nameColumnWidth),
		statusText,
		padRight(agentCount, agentsColumnW),
		padRight(it.Source, sourceColumnW),
		update,
	)
	if isCursor {
		return cursorStyle.Render(line)
	}
	return line
}

func (m *Model) detailView() string {
	if m.detailIndex < 0 || m.detailIndex >= len(m.items) {
		return m.listView()
	}
	it := m.items[m.detailIndex]
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  Skill details"))
	b.WriteString("\n\n")
	row := func(label, value string) {
		b.WriteString(fmt.Sprintf("  %s %s\n", mutedStyle.Render(padRight(label, 14)), value))
	}
	row("Name:", accentStyle.Render(it.Name))
	row("Status:", it.Status())
	row("Scope:", it.Scope)
	row("Path:", it.Path)
	row("Canonical:", it.CanonicalPath)
	if it.Source != "" {
		row("Source:", it.Source)
		row("Source type:", it.SourceType)
	}
	if it.SourceURL != "" {
		row("Source URL:", it.SourceURL)
	}
	if it.InstallMode != "" {
		row("Install mode:", it.InstallMode)
	}
	if len(it.Agents) > 0 {
		names := make([]string, 0, len(it.Agents))
		for _, a := range it.Agents {
			names = append(names, string(a))
		}
		row("Agents:", strings.Join(names, ", "))
	}
	if it.UpdateError != "" {
		row("Check error:", errorStyle.Render(it.UpdateError))
	}
	if it.UpdateChecked {
		switch {
		case it.UpdateAvailable:
			row("Update:", successStyle.Render("available"+latestRefSuffix(it.LatestRef)))
		case it.UpdateError != "":
			// Shown above as Check error.
		default:
			row("Update:", dimmedStyle.Render("up to date"))
		}
	}
	if it.Description != "" {
		b.WriteString("\n  " + mutedStyle.Render("Description:") + "\n")
		b.WriteString("    " + it.Description + "\n")
	}
	content := m.skillContent(it)
	if content != "" {
		b.WriteString("\n  " + mutedStyle.Render("SKILL.md:") + "\n")
		lines := strings.Split(content, "\n")
		maxLines := max(m.height-18, 5)
		for i, line := range lines {
			if i >= maxLines {
				b.WriteString(dimmedStyle.Render(fmt.Sprintf("    … %d more lines", len(lines)-maxLines)) + "\n")
				break
			}
			b.WriteString("    " + line + "\n")
		}
	}
	b.WriteString("\n  " + dimmedStyle.Render("Esc/q Back"))
	b.WriteString("\n")
	return appStyle.Render(b.String())
}

func latestRefSuffix(ref string) string {
	if ref == "" {
		return ""
	}
	if len(ref) > 10 {
		ref = ref[:10]
	}
	return " (" + ref + ")"
}

func (m *Model) skillContent(it skill.InstalledSkill) string {
	dir := it.CanonicalPath
	if dir == "" {
		dir = it.Path
	}
	parsed, err := skill.ParseSkillDir(dir)
	if err != nil {
		return ""
	}
	return parsed.RawContent
}

func (m *Model) skippedView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  Failed checks"))
	b.WriteString("\n\n")
	count := 0
	for _, it := range m.items {
		if it.UpdateError == "" {
			continue
		}
		count++
		b.WriteString(fmt.Sprintf("  %s %s\n", warningStyle.Render(markerWarning), accentStyle.Render(it.Name)))
		b.WriteString(fmt.Sprintf("      %s %s\n\n", mutedStyle.Render("reason:"), it.UpdateError))
	}
	if count == 0 {
		b.WriteString(dimmedStyle.Render("  No failed checks.") + "\n")
	}
	if m.statusIsErr && m.statusMsg != "" {
		b.WriteString("\n  " + errorStyle.Render(m.statusMsg) + "\n")
	}
	b.WriteString("\n  " + dimmedStyle.Render("Esc/q Back"))
	b.WriteString("\n")
	return appStyle.Render(b.String())
}

func (m *Model) confirmView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  Confirm"))
	b.WriteString("\n\n")
	b.WriteString("  " + m.confirmMessage + "\n\n")
	if len(m.confirmNames) > 0 && m.confirmKind != confirmAdd {
		for _, name := range m.confirmNames {
			b.WriteString("    " + dimmedStyle.Render("• ") + name + "\n")
		}
		b.WriteString("\n")
	}
	if m.confirmKind == confirmAdd {
		if len(m.fetchedGroups) == 1 && m.fetchedGroups[0] != nil {
			b.WriteString("  " + mutedStyle.Render("Source: ") + m.fetchedGroups[0].Source.Raw + "\n")
		} else if len(m.fetchedGroups) > 1 {
			b.WriteString("  " + mutedStyle.Render("Sources:") + "\n")
			for _, g := range m.fetchedGroups {
				if g != nil {
					b.WriteString("    " + dimmedStyle.Render("• ") + g.Source.Raw + "\n")
				}
			}
		}
		b.WriteString("  " + mutedStyle.Render("Skills: ") + strings.Join(m.confirmNames, ", ") + "\n")
		agents := m.selectedAddAgents()
		names := make([]string, 0, len(agents))
		for _, a := range agents {
			names = append(names, string(a))
		}
		b.WriteString("  " + mutedStyle.Render("Agents: ") + strings.Join(names, ", ") + "\n\n")
	}
	b.WriteString("  " + infoStyle.Render("Enter/y") + " " + dimmedStyle.Render("Confirm") + "    " +
		infoStyle.Render("Esc/n") + " " + dimmedStyle.Render("Cancel") + "\n")
	return appStyle.Render(b.String())
}

func (m *Model) processingView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  " + m.procTitle))
	b.WriteString("\n\n")
	b.WriteString(fmt.Sprintf("  %s %s\n", m.spinner.View(), infoStyle.Render("Working...")))
	b.WriteString("\n  " + dimmedStyle.Render("Ctrl+C Quit"))
	b.WriteString("\n")
	return appStyle.Render(b.String())
}

func (m *Model) doneView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  " + m.doneTitle))
	b.WriteString("\n\n")
	for _, line := range m.doneLines {
		b.WriteString("  " + line + "\n")
	}
	b.WriteString("\n  " + infoStyle.Render("Enter/Esc") + " " + dimmedStyle.Render("Continue") + "\n")
	return appStyle.Render(b.String())
}

func (m *Model) helpView() string {
	rows := [][2]string{
		{"↑/↓, j/k", "Navigate skills"},
		{"Space", "Toggle selection"},
		{"a / n", "Select all / none"},
		{"/", "Search installed skills"},
		{"d", "Show skill details"},
		{"Enter", "Update selected skills"},
		{"x", "Remove selected skills"},
		{"+", "Add skill from source"},
		{"f", "Find skills on skills.sh"},
		{"S", "Browse popular sources on skills.sh"},
		{"Tab / g", "Switch project/global scope"},
		{"i", "Restore from lockfile"},
		{"y", "Sync from node_modules"},
		{"N", "Init new skill"},
		{"c", "Configure canonical directories"},
		{"u", "Show prompt for a remote skill (use)"},
		{"s", "Show failed update checks"},
		{"q / Esc", "Quit or go back"},
		{"Ctrl+C", "Quit immediately"},
	}
	var b strings.Builder
	b.WriteString(titleStyle.Render("\n  Keyboard shortcuts"))
	b.WriteString("\n\n")
	for _, r := range rows {
		b.WriteString(fmt.Sprintf("  %s %s\n", infoStyle.Render(padRight(r[0], 12)), r[1]))
	}
	b.WriteString("\n  " + dimmedStyle.Render("Esc/Enter Back"))
	b.WriteString("\n")
	return appStyle.Render(b.String())
}

var _ = agent.AgentUniversal
