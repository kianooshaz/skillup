package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/kianooshaz/skillup/internal/agent"
	"github.com/kianooshaz/skillup/internal/manager"
	"github.com/kianooshaz/skillup/internal/pipeline"
	"github.com/kianooshaz/skillup/internal/skill"
	"github.com/kianooshaz/skillup/internal/source"
)

type screen int

const (
	screenLoading screen = iota
	screenList
	screenDetail
	screenSkipped
	screenConfirm
	screenProcessing
	screenDone
	screenHelp
	screenAddSource
	screenAddSelect
	screenAddAgents
	screenFind
	screenInit
	screenConfig
	screenUse
	screenUseResult
	screenSources
)

type confirmKind int

const (
	confirmNone confirmKind = iota
	confirmUpdate
	confirmRemove
	confirmRestore
	confirmSync
	confirmAdd
)

type wizardSkill struct {
	group int
	skill source.FetchedSkill
	key   string
}

type processingKind string

const (
	procUpdate   processingKind = "update"
	procRemove   processingKind = "remove"
	procRestore  processingKind = "restore"
	procSync     processingKind = "sync"
	procAdd      processingKind = "add"
	procFetchAdd processingKind = "fetch-add"
	procFetchFin processingKind = "fetch-find"
	procSearch   processingKind = "search"
	procUse      processingKind = "use"
	procInit     processingKind = "init"
	procConfig   processingKind = "config"
	procSources  processingKind = "sources"
)

// Options configures the TUI model.
type Options struct {
	Cwd         string
	Global      bool
	NoCheck     bool
	AgentFilter []agent.AgentType
}

// Model is the Bubble Tea model for skillup.
type Model struct {
	cwd         string
	global      bool
	noCheck     bool
	agentFilter []agent.AgentType

	items     []skill.InstalledSkill
	visible   []int
	selected  map[string]bool
	query     string
	searching bool

	screen      screen
	returnTo    screen
	cursor      int
	topIndex    int
	width       int
	height      int
	statusMsg   string
	statusIsErr bool

	// Pipeline state.
	events       <-chan pipeline.Event
	pipelineID   int
	cancel       context.CancelFunc
	loadingStage string
	loadingItem  string
	loadingDone  int
	loadingTotal int

	// Detail/skipped state.
	detailIndex int

	// Confirm/processing/done state.
	confirmKind    confirmKind
	confirmNames   []string
	confirmMessage string
	procKind       processingKind
	procTitle      string
	doneTitle      string
	doneLines      []string
	reloadOnDone   bool

	// Add wizard state.
	sourceInput       textinput.Model
	addFullDepth      bool
	fetchedGroups     []*source.FetchedSource
	addSkills         []wizardSkill
	addSelectedSkills map[string]bool
	addCursor         int
	addSkillTop       int
	addAgentList      []agent.AgentType
	addSelectedAgents map[agent.AgentType]bool
	addAgentCursor    int
	addAgentTop       int
	wizardGlobal      bool
	wizardCopy        bool
	renameInput       textinput.Model
	addRenameMode     bool

	// Find state.
	findInput      textinput.Model
	findFocusInput bool
	findResults    []manager.FoundSkill
	findSelected   map[string]bool
	findInstalled  map[string]map[string]bool
	findCursor     int
	findTop        int
	findSearched   bool
	findSearching  bool
	findPopular    bool
	findError      string

	// Sources screen state.
	sourcesResults   []manager.PopularSource
	sourcesSelected  map[string]bool
	sourcesCursor    int
	sourcesTop       int
	sourcesSearching bool
	sourcesError     string
	sourcesInput     textinput.Model
	sourcesQuery     string
	sourcesFiltering bool

	// Init/config/use state.
	initInput       textinput.Model
	cfgProjectInput textinput.Model
	cfgGlobalInput  textinput.Model
	cfgFocus        int
	useInput        textinput.Model
	useContent      string
	useName         string
	useScroll       int

	spinner spinner.Model
}

type pipelineEventMsg struct {
	id int
	ev pipeline.Event
}
type pipelineClosedMsg struct{}

type updateDoneMsg struct {
	results []manager.UpdateResult
	restore bool
}
type removeDoneMsg struct{ results []manager.RemoveResult }
type syncDoneMsg struct{ results []manager.SyncResult }
type addInstallDoneMsg struct{ results []manager.InstallResult }
type addFetchDoneMsg struct {
	fetched *source.FetchedSource
	err     error
}
type findSearchDoneMsg struct {
	results []manager.FoundSkill
	err     error
}
type findPopularDoneMsg struct {
	results []manager.FoundSkill
	err     error
}
type sourcesDoneMsg struct {
	results []manager.PopularSource
	err     error
}
type sourcesFetchDoneMsg struct {
	groups []*source.FetchedSource
	err    error
}
type findFetchDoneMsg struct {
	groups []*source.FetchedSource
	err    error
}
type useDoneMsg struct {
	name    string
	content string
	err     error
}
type initDoneMsg struct {
	path string
	err  error
}
type configDoneMsg struct{ err error }

// NewModel creates a TUI model in the loading state.
func NewModel(opts Options) *Model {
	sp := spinner.New()
	sp.Spinner = spinner.Line
	sp.Style = infoStyle

	m := &Model{
		cwd:             opts.Cwd,
		global:          opts.Global,
		noCheck:         opts.NoCheck,
		agentFilter:     opts.AgentFilter,
		selected:        map[string]bool{},
		findSelected:    map[string]bool{},
		findInstalled:   map[string]map[string]bool{},
		sourcesSelected: map[string]bool{},
		screen:          screenLoading,
		width:           defaultWidth,
		height:          defaultHeight,
		loadingStage:    "discovering",
		loadingItem:     "Discovering installed skills...",
		spinner:         sp,
		returnTo:        screenList,
	}
	m.sourceInput = textinput.New()
	m.sourceInput.Placeholder = "owner/repo, ./local-path, https://..."
	m.sourceInput.CharLimit = 512
	m.sourceInput.Width = 60
	m.renameInput = textinput.New()
	m.renameInput.Placeholder = "new skill name (optional)"
	m.renameInput.CharLimit = 128
	m.renameInput.Width = 40
	m.findInput = textinput.New()
	m.findInput.Placeholder = "Search skills.sh..."
	m.findInput.CharLimit = 128
	m.findInput.Width = 50
	m.initInput = textinput.New()
	m.initInput.Placeholder = "my-new-skill"
	m.initInput.CharLimit = 128
	m.initInput.Width = 40
	m.cfgProjectInput = textinput.New()
	m.cfgProjectInput.Placeholder = ".agents/skills"
	m.cfgProjectInput.CharLimit = 512
	m.cfgProjectInput.Width = 50
	m.cfgGlobalInput = textinput.New()
	m.cfgGlobalInput.Placeholder = "~/.agents/skills"
	m.cfgGlobalInput.CharLimit = 512
	m.cfgGlobalInput.Width = 50
	m.sourcesInput = textinput.New()
	m.sourcesInput.Placeholder = "Filter sources..."
	m.sourcesInput.CharLimit = 128
	m.sourcesInput.Width = 50
	m.useInput = textinput.New()
	m.useInput.Placeholder = "owner/repo@skill"
	m.useInput.CharLimit = 256
	m.useInput.Width = 50
	m.loadConfigInputs()
	return m
}

// Init starts the spinner and the background loading pipeline.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.startPipeline())
}

func (m *Model) startPipeline() tea.Cmd {
	if m.cancel != nil {
		m.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.pipelineID++
	id := m.pipelineID
	m.events = pipeline.Run(ctx, pipeline.Options{
		Global:      m.global,
		Cwd:         m.cwd,
		AgentFilter: m.agentFilter,
		NoCheck:     m.noCheck,
	})
	m.loadingStage = "discovering"
	m.loadingItem = "Discovering installed skills..."
	m.loadingDone = 0
	m.loadingTotal = 0
	return waitForEvent(id, m.events)
}

func waitForEvent(id int, ch <-chan pipeline.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return pipelineClosedMsg{}
		}
		return pipelineEventMsg{id: id, ev: ev}
	}
}

func (m *Model) reloadCmd() tea.Cmd {
	m.screen = screenLoading
	m.items = nil
	m.visible = nil
	m.cursor = 0
	m.topIndex = 0
	m.selected = map[string]bool{}
	return m.startPipeline()
}

func (m *Model) applyItems(items []skill.InstalledSkill) {
	m.items = items
	valid := map[string]bool{}
	for _, it := range items {
		valid[it.Name] = true
	}
	for name := range m.selected {
		if !valid[name] {
			delete(m.selected, name)
		}
	}
	m.rebuildVisible()
}

func (m *Model) rebuildVisible() {
	q := strings.ToLower(strings.TrimSpace(m.query))
	type row struct {
		idx  int
		prio int
		name string
	}
	var rows []row
	for i, it := range m.items {
		if q != "" {
			hay := strings.ToLower(strings.Join([]string{
				it.Name, it.Description, it.Source, it.Status(), joinAgents(it.Agents),
			}, " "))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		prio := 2
		switch {
		case it.UpdateAvailable || it.Missing:
			prio = 0
		case it.Modified:
			prio = 1
		case it.Untracked:
			prio = 3
		}
		rows = append(rows, row{idx: i, prio: prio, name: it.Name})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].prio != rows[j].prio {
			return rows[i].prio < rows[j].prio
		}
		return rows[i].name < rows[j].name
	})
	m.visible = make([]int, len(rows))
	for i, r := range rows {
		m.visible[i] = r.idx
	}
	if m.cursor >= len(m.visible) {
		m.cursor = max(len(m.visible)-1, 0)
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.ensureCursorVisible()
}

func joinAgents(as []agent.AgentType) string {
	if len(as) == 0 {
		return ""
	}
	parts := make([]string, 0, len(as))
	for _, a := range as {
		parts = append(parts, string(a))
	}
	return strings.Join(parts, ",")
}

func (m *Model) currentItem() *skill.InstalledSkill {
	if m.cursor < 0 || m.cursor >= len(m.visible) {
		return nil
	}
	idx := m.visible[m.cursor]
	if idx < 0 || idx >= len(m.items) {
		return nil
	}
	return &m.items[idx]
}

func (m *Model) listHeight() int {
	h := m.height - 13
	if h < minListHeight {
		h = minListHeight
	}
	return h
}

func (m *Model) ensureCursorVisible() {
	h := m.listHeight()
	if m.cursor < m.topIndex {
		m.topIndex = m.cursor
	}
	if m.cursor >= m.topIndex+h {
		m.topIndex = m.cursor - h + 1
	}
	if m.topIndex < 0 {
		m.topIndex = 0
	}
}

func (m *Model) selectedNames() []string {
	var names []string
	for i := range m.items {
		if m.selected[m.items[i].Name] {
			names = append(names, m.items[i].Name)
		}
	}
	sort.Strings(names)
	return names
}

func (m *Model) toggleCurrent() {
	it := m.currentItem()
	if it == nil {
		return
	}
	if m.selected[it.Name] {
		delete(m.selected, it.Name)
	} else {
		m.selected[it.Name] = true
	}
}

func (m *Model) selectAllVisible() {
	for _, idx := range m.visible {
		m.selected[m.items[idx].Name] = true
	}
}

func (m *Model) clearSelection() {
	m.selected = map[string]bool{}
}

func (m *Model) setStatus(msg string, isErr bool) {
	m.statusMsg = msg
	m.statusIsErr = isErr
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ensureCursorVisible()
		return m, nil

	case tea.KeyMsg:
		return m.handleKeyMsg(msg)

	case spinner.TickMsg:
		if m.screen == screenLoading || m.screen == screenProcessing {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
		return m, nil

	case pipelineEventMsg:
		if msg.id != m.pipelineID {
			return m, nil
		}
		ev := msg.ev
		switch ev.Type {
		case "progress":
			m.loadingStage = ev.Stage
			m.loadingItem = ev.Item
			m.loadingDone = ev.Done
			m.loadingTotal = ev.Total
		case "items":
			m.applyItems(ev.Items)
			if m.screen == screenLoading {
				m.screen = screenList
			}
		case "result":
			m.applyItems(ev.Items)
			if ev.Err != nil {
				m.setStatus("Update check failed: "+ev.Err.Error(), true)
			}
			if m.screen == screenLoading {
				m.screen = screenList
			}
			m.loadingStage = "done"
			m.loadingItem = ""
		case "error":
			if ev.Err != nil {
				m.setStatus(ev.Err.Error(), true)
			}
			if m.screen == screenLoading {
				m.screen = screenList
			}
		}
		if m.events != nil {
			return m, waitForEvent(msg.id, m.events)
		}
		return m, nil

	case pipelineClosedMsg:
		return m, nil

	case updateDoneMsg:
		title := "Update complete"
		if msg.restore {
			title = "Restore complete"
		}
		m.finishUpdate(msg.results, title)
		return m, nil
	case removeDoneMsg:
		m.finishRemove(msg.results)
		return m, nil
	case syncDoneMsg:
		m.finishSync(msg.results)
		return m, nil
	case addInstallDoneMsg:
		m.finishAdd(msg.results)
		return m, nil
	case addFetchDoneMsg:
		if msg.err != nil {
			m.showDone("Fetch failed", []string{errorStyle.Render(markerError + " " + msg.err.Error())}, false)
			return m, nil
		}
		m.enterAddSelect([]*source.FetchedSource{msg.fetched})
		return m, nil
	case findSearchDoneMsg:
		m.findSearching = false
		m.findSearched = true
		m.findFocusInput = false
		if msg.err != nil {
			m.findError = msg.err.Error()
			m.findResults = nil
		} else {
			m.findError = ""
			m.findResults = msg.results
		}
		m.findSelected = map[string]bool{}
		m.findPopular = false
		m.findCursor = 0
		m.findTop = 0
		m.ensureFindVisible()
		return m, nil
	case findPopularDoneMsg:
		if m.screen != screenFind || m.findSearched {
			return m, nil
		}
		m.findSearching = false
		m.findPopular = true
		if msg.err != nil {
			m.findError = msg.err.Error()
		} else {
			m.findError = ""
			m.findResults = msg.results
		}
		m.findSelected = map[string]bool{}
		m.findCursor = 0
		m.findTop = 0
		return m, nil
	case sourcesDoneMsg:
		if m.screen != screenSources {
			return m, nil
		}
		m.sourcesSearching = false
		if msg.err != nil {
			m.sourcesError = msg.err.Error()
			m.sourcesResults = nil
		} else {
			m.sourcesError = ""
			m.sourcesResults = msg.results
		}
		m.sourcesSelected = map[string]bool{}
		m.sourcesCursor = 0
		m.sourcesTop = 0
		m.sourcesQuery = ""
		m.sourcesFiltering = false
		m.sourcesInput.SetValue("")
		m.sourcesInput.Blur()
		return m, nil
	case sourcesFetchDoneMsg:
		if msg.err != nil {
			m.showDone("Fetch failed", []string{errorStyle.Render(markerError + " " + msg.err.Error())}, false)
			return m, nil
		}
		m.enterAddSelect(msg.groups)
		return m, nil
	case findFetchDoneMsg:
		if msg.err != nil {
			m.showDone("Fetch failed", []string{errorStyle.Render(markerError + " " + msg.err.Error())}, false)
			return m, nil
		}
		m.enterAgentsForFetched(msg.groups)
		return m, nil
	case useDoneMsg:
		if msg.err != nil {
			m.showDone("Use failed", []string{errorStyle.Render(markerError + " " + msg.err.Error())}, false)
			return m, nil
		}
		m.useName = msg.name
		m.useContent = msg.content
		m.useScroll = 0
		m.screen = screenUseResult
		return m, nil
	case initDoneMsg:
		if msg.err != nil {
			m.showDone("Init failed", []string{errorStyle.Render(markerError + " " + msg.err.Error())}, false)
		} else {
			m.showDone("Skill created", []string{successStyle.Render(markerSuccess + " Created " + msg.path)}, false)
		}
		return m, nil
	case configDoneMsg:
		if msg.err != nil {
			m.showDone("Config failed", []string{errorStyle.Render(markerError + " " + msg.err.Error())}, false)
		} else {
			m.showDone("Configuration saved", []string{successStyle.Render(markerSuccess + " Canonical directories updated")}, false)
		}
		return m, nil
	}
	return m, nil
}

func (m *Model) showDone(title string, lines []string, reload bool) {
	m.doneTitle = title
	m.doneLines = lines
	m.reloadOnDone = reload
	m.screen = screenDone
}

func (m *Model) finishUpdate(results []manager.UpdateResult, title string) {
	var lines []string
	for _, r := range results {
		if r.Err != nil {
			lines = append(lines, errorStyle.Render(fmt.Sprintf("%s %s: %v", markerError, r.Name, r.Err)))
		} else {
			lines = append(lines, successStyle.Render(fmt.Sprintf("%s %s updated", markerSuccess, r.Name)))
		}
	}
	if len(lines) == 0 {
		lines = []string{dimmedStyle.Render("Nothing to do.")}
	}
	m.showDone(title, lines, true)
}

func (m *Model) finishRemove(results []manager.RemoveResult) {
	var lines []string
	for _, r := range results {
		if r.Err != nil {
			lines = append(lines, errorStyle.Render(fmt.Sprintf("%s %s: %v", markerError, r.Name, r.Err)))
		} else {
			lines = append(lines, successStyle.Render(fmt.Sprintf("%s %s removed", markerSuccess, r.Name)))
		}
	}
	if len(lines) == 0 {
		lines = []string{dimmedStyle.Render("Nothing to do.")}
	}
	m.showDone("Remove complete", lines, true)
}

func (m *Model) finishSync(results []manager.SyncResult) {
	var lines []string
	for _, r := range results {
		if r.Err != nil {
			lines = append(lines, errorStyle.Render(fmt.Sprintf("%s %s: %v", markerError, r.Name, r.Err)))
		} else {
			lines = append(lines, successStyle.Render(fmt.Sprintf("%s %s synced", markerSuccess, r.Name)))
		}
	}
	if len(lines) == 0 {
		lines = []string{dimmedStyle.Render("Nothing to do.")}
	}
	m.showDone("Sync complete", lines, true)
}

func (m *Model) finishAdd(results []manager.InstallResult) {
	var lines []string
	for _, r := range results {
		if r.Err != nil {
			lines = append(lines, errorStyle.Render(fmt.Sprintf("%s %s: %v", markerError, r.Name, r.Err)))
			continue
		}
		agentNames := make([]string, 0, len(r.Agents))
		for _, a := range r.Agents {
			agentNames = append(agentNames, string(a))
		}
		lines = append(lines, successStyle.Render(fmt.Sprintf("%s %s installed (%s) -> %s",
			markerSuccess, r.Name, r.InstallMode, strings.Join(agentNames, ", "))))
	}
	if len(lines) == 0 {
		lines = []string{dimmedStyle.Render("Nothing to do.")}
	}
	m.showDone("Add complete", lines, true)
}

func normalizeSourceKey(src string) string {
	s := strings.ToLower(strings.TrimSpace(src))
	for _, prefix := range []string{"https://", "http://", "ssh://", "git@"} {
		s = strings.TrimPrefix(s, prefix)
	}
	for _, host := range []string{"github.com/", "www.github.com/", "gitlab.com/", "www.gitlab.com/"} {
		s = strings.TrimPrefix(s, host)
	}
	s = strings.TrimSuffix(s, ".git")
	s = strings.Trim(s, "/")
	return s
}

func (m *Model) addFindInstalled(it skill.InstalledSkill) {
	if it.Missing {
		return
	}
	name := strings.ToLower(agent.SanitizeName(it.Name))
	sources := m.findInstalled[name]
	if sources == nil {
		sources = map[string]bool{}
		m.findInstalled[name] = sources
	}
	src := normalizeSourceKey(it.Source)
	url := normalizeSourceKey(it.SourceURL)
	if src == "" && url == "" {
		// Untracked local skill: we cannot know its origin, so treat the name
		// as installed to avoid overwriting it.
		sources[""] = true
		return
	}
	if src != "" {
		sources[src] = true
	}
	if url != "" {
		sources[url] = true
	}
}

func (m *Model) refreshFindInstalled() {
	m.findInstalled = map[string]map[string]bool{}
	for _, it := range m.items {
		m.addFindInstalled(it)
	}
	for _, global := range []bool{false, true} {
		items, err := skill.ListInstalled(skill.ListOptions{Global: global, Cwd: m.cwd})
		if err != nil {
			continue
		}
		for _, it := range items {
			m.addFindInstalled(it)
		}
	}
}

func (m *Model) isFindInstalled(r manager.FoundSkill) bool {
	if m.findInstalled == nil {
		return false
	}
	name := strings.ToLower(agent.SanitizeName(r.Name))
	sources := m.findInstalled[name]
	if len(sources) == 0 {
		return false
	}
	if sources[""] {
		return true
	}
	return sources[normalizeSourceKey(r.Source)]
}

func (m *Model) filteredSources() []manager.PopularSource {
	q := strings.ToLower(strings.TrimSpace(m.sourcesQuery))
	if q == "" {
		return m.sourcesResults
	}
	var out []manager.PopularSource
	for _, r := range m.sourcesResults {
		if strings.Contains(strings.ToLower(r.Source), q) {
			out = append(out, r)
		}
	}
	return out
}

func findResultKey(r manager.FoundSkill) string {
	if r.Slug != "" {
		return r.Slug
	}
	return r.Source + "|" + r.Name
}

func (m *Model) cancelWizard() {
	for _, g := range m.fetchedGroups {
		if g != nil {
			g.Cleanup()
		}
	}
	m.fetchedGroups = nil
	m.addSkills = nil
	m.addSelectedSkills = nil
}

func (m *Model) buildWizardSkills(groups []*source.FetchedSource) {
	m.addSkills = nil
	m.addSelectedSkills = map[string]bool{}
	for gi, g := range groups {
		if g == nil {
			continue
		}
		for _, s := range g.Skills {
			key := fmt.Sprintf("%d|%s", gi, s.Name)
			m.addSkills = append(m.addSkills, wizardSkill{group: gi, skill: s, key: key})
			m.addSelectedSkills[key] = true
		}
	}
}

func (m *Model) replaceFetchedGroups(groups []*source.FetchedSource) {
	for _, old := range m.fetchedGroups {
		if old == nil {
			continue
		}
		keep := false
		for _, g := range groups {
			if g == old {
				keep = true
				break
			}
		}
		if !keep {
			old.Cleanup()
		}
	}
	m.fetchedGroups = groups
	m.buildWizardSkills(groups)
}

func (m *Model) enterAddSelect(groups []*source.FetchedSource) {
	m.replaceFetchedGroups(groups)
	m.addCursor = 0
	m.addSkillTop = 0
	m.screen = screenAddSelect
}

func (m *Model) enterAgentsForFetched(groups []*source.FetchedSource) {
	m.replaceFetchedGroups(groups)
	m.wizardGlobal = m.global
	m.wizardCopy = false
	m.addAgentCursor = 0
	m.addAgentTop = 0
	m.initAddAgentList()
	m.screen = screenAddAgents
}

func (m *Model) initAddAgentList() {
	m.addAgentList = append([]agent.AgentType{}, agent.AllAgentTypes...)
	m.addSelectedAgents = map[agent.AgentType]bool{}
	detected := agent.DetectInstalledAgents(m.cwd)
	if len(detected) == 0 {
		detected = []agent.AgentType{agent.AgentUniversal}
	}
	for _, a := range detected {
		m.addSelectedAgents[a] = true
	}
	m.orderAgentsActiveFirst()
}

// orderAgentsActiveFirst moves detected/selected agents to the top of the
// agent list while keeping the remaining agents in their original order.
func (m *Model) orderAgentsActiveFirst() {
	detected := m.detectedAgentSet()
	var active, rest []agent.AgentType
	for _, a := range m.addAgentList {
		if m.addSelectedAgents[a] || detected[a] {
			active = append(active, a)
		} else {
			rest = append(rest, a)
		}
	}
	m.addAgentList = append(active, rest...)
}

// detectedAgentSet returns the agents installed on this machine.
func (m *Model) detectedAgentSet() map[agent.AgentType]bool {
	out := map[agent.AgentType]bool{}
	for _, a := range agent.DetectInstalledAgents(m.cwd) {
		out[a] = true
	}
	return out
}

// SelectedSkillNames returns currently selected skill names in the add wizard.
func (m *Model) selectedAddSkillNames() []string {
	var names []string
	for _, ws := range m.addSkills {
		if m.addSelectedSkills[ws.key] {
			names = append(names, ws.skill.Name)
		}
	}
	return names
}

func (m *Model) selectedWizardSkillsByGroup() map[int][]string {
	out := map[int][]string{}
	for _, ws := range m.addSkills {
		if m.addSelectedSkills[ws.key] {
			out[ws.group] = append(out[ws.group], ws.skill.Name)
		}
	}
	return out
}

func (m *Model) selectedAddAgents() []agent.AgentType {
	var out []agent.AgentType
	for _, a := range m.addAgentList {
		if m.addSelectedAgents[a] {
			out = append(out, a)
		}
	}
	return out
}

func (m *Model) loadConfigInputs() {
	project, global, err := manager.ConfigGet()
	if err != nil {
		return
	}
	m.cfgProjectInput.SetValue(project)
	m.cfgGlobalInput.SetValue(global)
}
