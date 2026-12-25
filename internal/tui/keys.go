package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/manager"
)

const (
	keyUp        = "up"
	keyDown      = "down"
	keyK         = "k"
	keyJ         = "j"
	keySpace     = " "
	keyEnter     = "enter"
	keyEsc       = "esc"
	keyCtrlC     = "ctrl+c"
	keyCtrlH     = "ctrl+h"
	keyBackspace = "backspace"
	keyQuit      = "q"
	keySearch    = "/"
	keyAll       = "a"
	keyNone      = "n"
	keyDetails   = "d"
	keySkipped   = "s"
	keyTab       = "tab"
)

func (m *Model) handleKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.screen {
	case screenLoading:
		switch msg.String() {
		case keyQuit, keyEsc, keyCtrlC:
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		}
	case screenList:
		return m.handleListKey(msg)
	case screenDetail, screenSkipped:
		return m.handleBackKey(msg, screenList)
	case screenHelp, screenUseResult:
		return m.handleHelpResultKey(msg)
	case screenConfirm:
		return m.handleConfirmKey(msg)
	case screenProcessing:
		if msg.String() == keyCtrlC {
			return m, tea.Quit
		}
	case screenDone:
		return m.handleDoneKey(msg)
	case screenAddSource:
		return m.handleAddSourceKey(msg)
	case screenAddSelect:
		return m.handleAddSelectKey(msg)
	case screenAddAgents:
		return m.handleAddAgentsKey(msg)
	case screenFind:
		return m.handleFindKey(msg)
	case screenInit:
		return m.handleInitKey(msg)
	case screenConfig:
		return m.handleConfigKey(msg)
	case screenUse:
		return m.handleUseKey(msg)
	case screenSources:
		return m.handleSourcesKey(msg)
	}
	return m, nil
}

func (m *Model) handleBackKey(msg tea.KeyMsg, back screen) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keyQuit, keyEsc, keyEnter, keyDetails, keySkipped:
		m.screen = back
	}
	return m, nil
}

func (m *Model) handleHelpResultKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keyQuit, keyEsc, keyEnter:
		if m.screen == screenUseResult {
			m.screen = screenList
		} else {
			m.screen = m.returnTo
		}
	case keyUp, keyK:
		if m.screen == screenUseResult && m.useScroll > 0 {
			m.useScroll--
		}
	case keyDown, keyJ:
		if m.screen == screenUseResult {
			m.useScroll++
		}
	case "pgup":
		m.useScroll -= 10
		if m.useScroll < 0 {
			m.useScroll = 0
		}
	case "pgdown":
		if m.screen == screenUseResult {
			m.useScroll += 10
		}
	}
	return m, nil
}

func (m *Model) handleListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.searching {
		return m.handleSearchKey(msg)
	}
	switch msg.String() {
	case keyQuit:
		return m, tea.Quit
	case keyCtrlC:
		return m, tea.Quit
	case keyEsc:
		if m.query != "" {
			m.query = ""
			m.cursor = 0
			m.topIndex = 0
			m.rebuildVisible()
			return m, nil
		}
		return m, tea.Quit
	case keySearch:
		m.searching = true
		return m, nil
	case keyUp, keyK:
		if m.cursor > 0 {
			m.cursor--
			m.ensureCursorVisible()
		}
	case keyDown, keyJ:
		if m.cursor < len(m.visible)-1 {
			m.cursor++
			m.ensureCursorVisible()
		}
	case "pgup":
		m.cursor = max(m.cursor-m.listHeight(), 0)
		m.ensureCursorVisible()
	case "pgdown":
		if len(m.visible) > 0 {
			m.cursor = min(m.cursor+m.listHeight(), len(m.visible)-1)
		}
		m.ensureCursorVisible()
	case keySpace:
		m.toggleCurrent()
	case keyAll:
		m.selectAllVisible()
	case keyNone:
		m.clearSelection()
	case keyDetails:
		if it := m.currentItem(); it != nil {
			for i := range m.items {
				if m.items[i].Name == it.Name {
					m.detailIndex = i
					break
				}
			}
			m.screen = screenDetail
		}
	case keySkipped:
		hasErrors := false
		for _, it := range m.items {
			if it.UpdateError != "" {
				hasErrors = true
				break
			}
		}
		if hasErrors || m.statusIsErr {
			m.screen = screenSkipped
		} else {
			m.setStatus("No failed checks to show.", false)
		}
	case keyEnter:
		names := m.selectedNames()
		if len(names) == 0 {
			m.setStatus("Select skills with Space first.", false)
			return m, nil
		}
		m.confirmKind = confirmUpdate
		m.confirmNames = names
		m.confirmMessage = fmt.Sprintf("Update %d selected %s?", len(names), plural(len(names), "skill", "skills"))
		m.returnTo = screenList
		m.screen = screenConfirm
	case "x":
		names := m.selectedNames()
		if len(names) == 0 {
			m.setStatus("Select skills with Space first.", false)
			return m, nil
		}
		m.confirmKind = confirmRemove
		m.confirmNames = names
		m.confirmMessage = fmt.Sprintf("Remove %d selected %s from %s scope?", len(names), plural(len(names), "skill", "skills"), m.scopeName())
		m.returnTo = screenList
		m.screen = screenConfirm
	case "i":
		m.confirmKind = confirmRestore
		m.confirmNames = nil
		m.confirmMessage = fmt.Sprintf("Restore all skills from the %s lockfile?", m.scopeName())
		m.returnTo = screenList
		m.screen = screenConfirm
	case "y":
		m.confirmKind = confirmSync
		m.confirmNames = nil
		m.confirmMessage = "Scan node_modules and install skills shipped by dependencies?"
		m.returnTo = screenList
		m.screen = screenConfirm
	case "+":
		m.sourceInput.SetValue("")
		m.sourceInput.Focus()
		m.addFullDepth = false
		m.screen = screenAddSource
	case "f":
		m.refreshFindInstalled()
		m.findInput.SetValue("")
		m.findInput.Focus()
		m.findFocusInput = true
		m.findResults = nil
		m.findSearched = false
		m.findSearching = true
		m.findPopular = false
		m.findError = ""
		m.findCursor = 0
		m.findTop = 0
		m.findSelected = map[string]bool{}
		m.screen = screenFind
		return m, findPopularCmd()
	case "S":
		m.sourcesResults = nil
		m.sourcesSelected = map[string]bool{}
		m.sourcesCursor = 0
		m.sourcesTop = 0
		m.sourcesError = ""
		m.sourcesSearching = true
		m.sourcesQuery = ""
		m.sourcesFiltering = true
		m.sourcesInput.SetValue("")
		m.sourcesInput.Focus()
		m.screen = screenSources
		return m, sourcesCmd()
	case "N":
		m.initInput.SetValue("")
		m.initInput.Focus()
		m.screen = screenInit
	case "c":
		m.loadConfigInputs()
		m.cfgFocus = 0
		m.cfgProjectInput.Focus()
		m.cfgGlobalInput.Blur()
		m.screen = screenConfig
	case "u":
		m.useInput.SetValue("")
		m.useInput.Focus()
		m.screen = screenUse
	case "?":
		m.returnTo = screenList
		m.screen = screenHelp
	case keyTab, "g":
		m.global = !m.global
		return m, m.reloadCmd()
	}
	return m, nil
}

func (m *Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keyEsc:
		m.searching = false
		m.query = ""
		m.cursor = 0
		m.topIndex = 0
		m.rebuildVisible()
	case keyEnter:
		m.searching = false
	case keyBackspace, keyCtrlH:
		if r := []rune(m.query); len(r) > 0 {
			m.query = string(r[:len(r)-1])
			m.cursor = 0
			m.topIndex = 0
			m.rebuildVisible()
		}
	case keyUp:
		if m.cursor > 0 {
			m.cursor--
			m.ensureCursorVisible()
		}
	case keyDown:
		if m.cursor < len(m.visible)-1 {
			m.cursor++
			m.ensureCursorVisible()
		}
	case keySpace:
		m.toggleCurrent()
	default:
		if runes := msg.Runes; len(runes) > 0 {
			m.query += string(runes)
			m.cursor = 0
			m.topIndex = 0
			m.rebuildVisible()
		}
	}
	return m, nil
}

func (m *Model) handleConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keyQuit, keyEsc, "n":
		m.screen = m.returnTo
		if m.screen == 0 {
			m.screen = screenList
		}
		return m, nil
	case keyEnter, "y":
		switch m.confirmKind {
		case confirmUpdate:
			names := append([]string{}, m.confirmNames...)
			m.screen = screenProcessing
			m.procKind = procUpdate
			m.procTitle = fmt.Sprintf("Updating %d %s...", len(names), plural(len(names), "skill", "skills"))
			return m, updateCmd(names, manager.UpdateOptions{Global: m.global, Cwd: m.cwd})
		case confirmRemove:
			names := append([]string{}, m.confirmNames...)
			m.screen = screenProcessing
			m.procKind = procRemove
			m.procTitle = fmt.Sprintf("Removing %d %s...", len(names), plural(len(names), "skill", "skills"))
			return m, removeCmd(names, manager.RemoveOptions{Global: m.global, Cwd: m.cwd})
		case confirmRestore:
			opts := manager.UpdateOptions{Global: m.global, Cwd: m.cwd}
			m.screen = screenProcessing
			m.procKind = procRestore
			m.procTitle = "Restoring skills from lockfile..."
			return m, restoreCmd(opts)
		case confirmSync:
			opts := manager.SyncOptions{Global: m.global, Cwd: m.cwd}
			m.screen = screenProcessing
			m.procKind = procSync
			m.procTitle = "Syncing skills from node_modules..."
			return m, syncCmd(opts)
		case confirmAdd:
			groups := m.fetchedGroups
			names := m.selectedAddSkillNames()
			selectedByGroup := m.selectedWizardSkillsByGroup()
			agents := m.selectedAddAgents()
			opts := manager.InstallOptions{
				Global: m.wizardGlobal,
				Cwd:    m.cwd,
				Agents: agents,
				Copy:   m.wizardCopy,
			}
			m.fetchedGroups = nil
			m.addSkills = nil
			m.addSelectedSkills = nil
			m.screen = screenProcessing
			m.procKind = procAdd
			m.procTitle = fmt.Sprintf("Installing %d %s...", len(names), plural(len(names), "skill", "skills"))
			return m, addInstallGroupsCmd(groups, selectedByGroup, opts)
		}
	}
	return m, nil
}

func (m *Model) handleDoneKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyQuit, keyEsc, keyEnter, keyCtrlC, keySearch:
		if m.reloadOnDone {
			return m, m.reloadCmd()
		}
		m.screen = screenList
		return m, nil
	}
	return m, nil
}

func (m *Model) handleAddSourceKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keyEsc:
		m.sourceInput.Blur()
		m.screen = screenList
		return m, nil
	case keyTab:
		m.addFullDepth = !m.addFullDepth
		return m, nil
	case keyEnter:
		input := strings.TrimSpace(m.sourceInput.Value())
		if input == "" {
			m.setStatus("Enter a source first.", true)
			return m, nil
		}
		m.sourceInput.Blur()
		m.screen = screenProcessing
		m.procKind = procFetchAdd
		m.procTitle = "Fetching source..."
		return m, addFetchCmd(input, m.cwd, m.addFullDepth)
	}
	var cmd tea.Cmd
	m.sourceInput, cmd = m.sourceInput.Update(msg)
	return m, cmd
}

func (m *Model) addSkillHeight() int {
	h := m.height - 12
	if h < 4 {
		h = 4
	}
	return h
}

func (m *Model) addAgentHeight() int {
	h := m.height - 14
	if h < 4 {
		h = 4
	}
	return h
}

func (m *Model) ensureAddSkillVisible() {
	h := m.addSkillHeight()
	if m.addCursor < m.addSkillTop {
		m.addSkillTop = m.addCursor
	}
	if m.addCursor >= m.addSkillTop+h {
		m.addSkillTop = m.addCursor - h + 1
	}
	if m.addSkillTop < 0 {
		m.addSkillTop = 0
	}
}

func (m *Model) ensureAddAgentVisible() {
	h := m.addAgentHeight()
	if m.addAgentCursor < m.addAgentTop {
		m.addAgentTop = m.addAgentCursor
	}
	if m.addAgentCursor >= m.addAgentTop+h {
		m.addAgentTop = m.addAgentCursor - h + 1
	}
	if m.addAgentTop < 0 {
		m.addAgentTop = 0
	}
}

func (m *Model) handleAddSelectKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keyEsc:
		m.cancelWizard()
		m.screen = screenList
	case keyUp, keyK:
		if m.addCursor > 0 {
			m.addCursor--
			m.ensureAddSkillVisible()
		}
	case keyDown, keyJ:
		if m.addCursor < len(m.addSkills)-1 {
			m.addCursor++
			m.ensureAddSkillVisible()
		}
	case keySpace:
		if m.addCursor >= 0 && m.addCursor < len(m.addSkills) {
			key := m.addSkills[m.addCursor].key
			if m.addSelectedSkills[key] {
				delete(m.addSelectedSkills, key)
			} else {
				m.addSelectedSkills[key] = true
			}
		}
	case keyAll:
		for _, s := range m.addSkills {
			m.addSelectedSkills[s.key] = true
		}
	case keyNone:
		m.addSelectedSkills = map[string]bool{}
	case keyEnter:
		if len(m.selectedAddSkillNames()) == 0 {
			m.setStatus("Select at least one skill.", true)
			return m, nil
		}
		m.wizardGlobal = m.global
		m.wizardCopy = false
		m.addAgentCursor = 0
		m.addAgentTop = 0
		m.initAddAgentList()
		m.screen = screenAddAgents
	}
	return m, nil
}

func (m *Model) handleAddAgentsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keyEsc:
		m.screen = screenAddSelect
	case keyUp, keyK:
		if m.addAgentCursor > 0 {
			m.addAgentCursor--
			m.ensureAddAgentVisible()
		}
	case keyDown, keyJ:
		if m.addAgentCursor < len(m.addAgentList)-1 {
			m.addAgentCursor++
			m.ensureAddAgentVisible()
		}
	case "pgup":
		m.addAgentCursor = max(m.addAgentCursor-m.addAgentHeight(), 0)
		m.ensureAddAgentVisible()
	case "pgdown":
		if len(m.addAgentList) > 0 {
			m.addAgentCursor = min(m.addAgentCursor+m.addAgentHeight(), len(m.addAgentList)-1)
		}
		m.ensureAddAgentVisible()
	case keySpace:
		if m.addAgentCursor >= 0 && m.addAgentCursor < len(m.addAgentList) {
			a := m.addAgentList[m.addAgentCursor]
			if m.addSelectedAgents[a] {
				delete(m.addSelectedAgents, a)
			} else {
				m.addSelectedAgents[a] = true
			}
		}
	case "*":
		for _, a := range m.addAgentList {
			m.addSelectedAgents[a] = true
		}
	case "0":
		m.addSelectedAgents = map[agent.AgentType]bool{}
	case "t":
		m.addSelectedAgents = map[agent.AgentType]bool{}
		detected := agent.DetectInstalledAgents(m.cwd)
		if len(detected) == 0 {
			detected = []agent.AgentType{agent.AgentUniversal}
		}
		for _, a := range detected {
			m.addSelectedAgents[a] = true
		}
	case keyTab, "g":
		m.wizardGlobal = !m.wizardGlobal
	case "c":
		m.wizardCopy = !m.wizardCopy
	case keyEnter:
		names := m.selectedAddSkillNames()
		agents := m.selectedAddAgents()
		if len(names) == 0 {
			m.setStatus("Select at least one skill.", true)
			return m, nil
		}
		if len(agents) == 0 {
			m.setStatus("Select at least one agent.", true)
			return m, nil
		}
		scope := "project"
		if m.wizardGlobal {
			scope = "global"
		}
		mode := "symlink"
		if m.wizardCopy {
			mode = "copy"
		}
		m.confirmKind = confirmAdd
		m.confirmNames = names
		m.confirmMessage = fmt.Sprintf("Install %d %s into %s scope for %d %s (%s)?",
			len(names), plural(len(names), "skill", "skills"), scope,
			len(agents), plural(len(agents), "agent", "agents"), mode)
		m.returnTo = screenAddAgents
		m.screen = screenConfirm
	}
	return m, nil
}

func (m *Model) ensureFindVisible() {
	h := m.findHeight()
	if m.findCursor < m.findTop {
		m.findTop = m.findCursor
	}
	if m.findCursor >= m.findTop+h {
		m.findTop = m.findCursor - h + 1
	}
	if m.findTop < 0 {
		m.findTop = 0
	}
	maxTop := max(len(m.findResults)-h, 0)
	if m.findTop > maxTop {
		m.findTop = maxTop
	}
}

func (m *Model) handleFindKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.findFocusInput {
		switch msg.String() {
		case keyCtrlC:
			return m, tea.Quit
		case keyEsc:
			m.findInput.Blur()
			m.screen = screenList
			return m, nil
		case keyTab:
			if len(m.findResults) > 0 {
				m.findFocusInput = false
				m.findInput.Blur()
			}
			return m, nil
		case keyEnter:
			q := strings.TrimSpace(m.findInput.Value())
			if q == "" {
				if len(m.findResults) > 0 {
					m.findFocusInput = false
					m.findInput.Blur()
					return m, nil
				}
				return m, nil
			}
			m.findSearching = true
			m.findSearched = true
			m.findPopular = false
			m.findError = ""
			m.findResults = nil
			m.findSelected = map[string]bool{}
			return m, findSearchCmd(q)
		}
		var cmd tea.Cmd
		m.findInput, cmd = m.findInput.Update(msg)
		return m, cmd
	}
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keyEsc, keyQuit:
		m.screen = screenList
	case keySearch, "i", keyTab:
		m.findFocusInput = true
		m.findInput.Focus()
	case keyUp, keyK:
		if m.findCursor > 0 {
			m.findCursor--
			m.ensureFindVisible()
		}
	case keyDown, keyJ:
		if m.findCursor < len(m.findResults)-1 {
			m.findCursor++
			m.ensureFindVisible()
		}
	case "pgup":
		m.findCursor = max(m.findCursor-m.findHeight(), 0)
		m.ensureFindVisible()
	case "pgdown":
		if len(m.findResults) > 0 {
			m.findCursor = min(m.findCursor+m.findHeight(), len(m.findResults)-1)
		}
		m.ensureFindVisible()
	case keySpace:
		if m.findCursor >= 0 && m.findCursor < len(m.findResults) {
			r := m.findResults[m.findCursor]
			if m.isFindInstalled(r) {
				m.setStatus(r.Name+" is already installed.", false)
				return m, nil
			}
			key := findResultKey(r)
			if m.findSelected[key] {
				delete(m.findSelected, key)
			} else {
				m.findSelected[key] = true
			}
		}
	case "a":
		for _, r := range m.findResults {
			if !m.isFindInstalled(r) {
				m.findSelected[findResultKey(r)] = true
			}
		}
	case "n":
		m.findSelected = map[string]bool{}
	case keyEnter:
		var chosen []manager.FoundSkill
		for _, r := range m.findResults {
			if m.findSelected[findResultKey(r)] {
				chosen = append(chosen, r)
			}
		}
		if len(chosen) == 0 {
			if m.findCursor < 0 || m.findCursor >= len(m.findResults) {
				return m, nil
			}
			current := m.findResults[m.findCursor]
			if m.isFindInstalled(current) {
				m.setStatus(current.Name+" is already installed.", false)
				return m, nil
			}
			chosen = []manager.FoundSkill{current}
		}
		m.screen = screenProcessing
		m.procKind = procFetchFin
		if len(chosen) == 1 {
			m.procTitle = fmt.Sprintf("Fetching %s...", chosen[0].Name)
		} else {
			m.procTitle = fmt.Sprintf("Fetching %d skills...", len(chosen))
		}
		return m, findFetchManyCmd(chosen, m.cwd)
	}
	return m, nil
}

func (m *Model) sourcesHeight() int {
	h := m.height - 12
	if h < 4 {
		h = 4
	}
	return h
}

func (m *Model) handleSourcesKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.sourcesFiltering {
		return m.handleSourcesFilterKey(msg)
	}
	list := m.filteredSources()
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keySearch:
		m.sourcesFiltering = true
		m.sourcesInput.SetValue(m.sourcesQuery)
		m.sourcesInput.Focus()
		return m, nil
	case keyQuit:
		if m.sourcesQuery != "" {
			m.sourcesQuery = ""
			m.sourcesInput.SetValue("")
			m.sourcesCursor = 0
			m.sourcesTop = 0
			return m, nil
		}
		m.screen = screenList
	case keyEsc:
		if m.sourcesQuery != "" {
			m.sourcesQuery = ""
			m.sourcesInput.SetValue("")
			m.sourcesCursor = 0
			m.sourcesTop = 0
			return m, nil
		}
		m.screen = screenList
	case "r":
		m.sourcesSearching = true
		m.sourcesError = ""
		return m, sourcesCmd()
	case keyTab, "i":
		m.sourcesFiltering = true
		m.sourcesInput.SetValue(m.sourcesQuery)
		m.sourcesInput.Focus()
		return m, nil
	case keyUp, keyK:
		if m.sourcesCursor > 0 {
			m.sourcesCursor--
			m.ensureSourcesVisible()
		}
	case keyDown, keyJ:
		if m.sourcesCursor < len(list)-1 {
			m.sourcesCursor++
			m.ensureSourcesVisible()
		}
	case "pgup":
		m.sourcesCursor = max(m.sourcesCursor-m.sourcesHeight(), 0)
		m.ensureSourcesVisible()
	case "pgdown":
		if len(list) > 0 {
			m.sourcesCursor = min(m.sourcesCursor+m.sourcesHeight(), len(list)-1)
		}
		m.ensureSourcesVisible()
	case keySpace:
		if m.sourcesCursor >= 0 && m.sourcesCursor < len(list) {
			src := list[m.sourcesCursor].Source
			if m.sourcesSelected[src] {
				delete(m.sourcesSelected, src)
			} else {
				m.sourcesSelected[src] = true
			}
		}
	case keyAll:
		for _, r := range list {
			m.sourcesSelected[r.Source] = true
		}
	case keyNone:
		m.sourcesSelected = map[string]bool{}
	case keyEnter:
		var chosen []manager.PopularSource
		for _, r := range list {
			if m.sourcesSelected[r.Source] {
				chosen = append(chosen, r)
			}
		}
		if len(chosen) == 0 {
			if m.sourcesCursor < 0 || m.sourcesCursor >= len(list) {
				return m, nil
			}
			chosen = []manager.PopularSource{list[m.sourcesCursor]}
		}
		m.screen = screenProcessing
		m.procKind = procSources
		m.procTitle = fmt.Sprintf("Fetching %d %s...", len(chosen), plural(len(chosen), "source", "sources"))
		return m, fetchSourcesCmd(chosen, m.cwd)
	}
	return m, nil
}

func (m *Model) handleSourcesFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keyEsc:
		m.sourcesFiltering = false
		m.sourcesQuery = ""
		m.sourcesInput.SetValue("")
		m.sourcesInput.Blur()
		m.sourcesCursor = 0
		m.sourcesTop = 0
		return m, nil
	case keyEnter:
		if len(m.filteredSources()) > 0 {
			m.sourcesFiltering = false
			m.sourcesInput.Blur()
		}
		return m, nil
	case keyTab:
		if len(m.filteredSources()) > 0 {
			m.sourcesFiltering = false
			m.sourcesInput.Blur()
		}
		return m, nil
	case keyUp:
		if m.sourcesCursor > 0 {
			m.sourcesCursor--
			m.ensureSourcesVisible()
		}
		return m, nil
	case keyDown:
		if m.sourcesCursor < len(m.filteredSources())-1 {
			m.sourcesCursor++
			m.ensureSourcesVisible()
		}
		return m, nil
	case keySpace:
		list := m.filteredSources()
		if m.sourcesCursor >= 0 && m.sourcesCursor < len(list) {
			src := list[m.sourcesCursor].Source
			if m.sourcesSelected[src] {
				delete(m.sourcesSelected, src)
			} else {
				m.sourcesSelected[src] = true
			}
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.sourcesInput, cmd = m.sourcesInput.Update(msg)
	q := m.sourcesInput.Value()
	if q != m.sourcesQuery {
		m.sourcesQuery = q
		m.sourcesCursor = 0
		m.sourcesTop = 0
	}
	return m, cmd
}

func (m *Model) ensureSourcesVisible() {
	h := m.sourcesHeight()
	if m.sourcesCursor < m.sourcesTop {
		m.sourcesTop = m.sourcesCursor
	}
	if m.sourcesCursor >= m.sourcesTop+h {
		m.sourcesTop = m.sourcesCursor - h + 1
	}
	if m.sourcesTop < 0 {
		m.sourcesTop = 0
	}
	maxTop := max(len(m.filteredSources())-h, 0)
	if m.sourcesTop > maxTop {
		m.sourcesTop = maxTop
	}
}

func (m *Model) handleInitKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keyEsc:
		m.initInput.Blur()
		m.screen = screenList
		return m, nil
	case keyEnter:
		name := strings.TrimSpace(m.initInput.Value())
		m.initInput.Blur()
		m.screen = screenProcessing
		m.procKind = procInit
		m.procTitle = "Creating skill template..."
		return m, initCmd(name, m.cwd)
	}
	var cmd tea.Cmd
	m.initInput, cmd = m.initInput.Update(msg)
	return m, cmd
}

func (m *Model) handleConfigKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keyEsc:
		m.cfgProjectInput.Blur()
		m.cfgGlobalInput.Blur()
		m.screen = screenList
		return m, nil
	case keyTab, "shift+tab":
		m.cfgFocus = 1 - m.cfgFocus
		if m.cfgFocus == 0 {
			m.cfgProjectInput.Focus()
			m.cfgGlobalInput.Blur()
		} else {
			m.cfgGlobalInput.Focus()
			m.cfgProjectInput.Blur()
		}
		return m, nil
	case keyEnter:
		project := strings.TrimSpace(m.cfgProjectInput.Value())
		global := strings.TrimSpace(m.cfgGlobalInput.Value())
		m.cfgProjectInput.Blur()
		m.cfgGlobalInput.Blur()
		m.screen = screenProcessing
		m.procKind = procConfig
		m.procTitle = "Saving configuration..."
		return m, configCmd(project, global)
	}
	var cmd tea.Cmd
	if m.cfgFocus == 0 {
		m.cfgProjectInput, cmd = m.cfgProjectInput.Update(msg)
	} else {
		m.cfgGlobalInput, cmd = m.cfgGlobalInput.Update(msg)
	}
	return m, cmd
}

func (m *Model) handleUseKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case keyCtrlC:
		return m, tea.Quit
	case keyEsc:
		m.useInput.Blur()
		m.screen = screenList
		return m, nil
	case keyEnter:
		input := strings.TrimSpace(m.useInput.Value())
		if input == "" {
			m.setStatus("Enter a package and skill (package@skill).", true)
			return m, nil
		}
		m.useInput.Blur()
		m.screen = screenProcessing
		m.procKind = procUse
		m.procTitle = "Fetching skill prompt..."
		return m, useCmd(input, m.cwd)
	}
	var cmd tea.Cmd
	m.useInput, cmd = m.useInput.Update(msg)
	return m, cmd
}
