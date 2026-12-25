package tui

import "github.com/charmbracelet/lipgloss"

const (
	defaultWidth    = 100
	defaultHeight   = 28
	minListHeight   = 5
	nameColumnWidth = 28
	statusColumnW   = 11
	agentsColumnW   = 14
	sourceColumnW   = 28
)

var (
	appStyle = lipgloss.NewStyle().Padding(0, 1)

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FAFAFA"))

	subtitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#888888"))

	cursorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(lipgloss.Color("#333333"))

	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#00FF00"))
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF5555"))
	warningStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFA500"))
	infoStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#00BFFF"))
	mutedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#666666"))
	dimmedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#555555"))
	accentStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#A78BFA")).Bold(true)

	checkboxSelected = "◉"
	checkboxEmpty    = "◯"
	markerSuccess    = "✓"
	markerError      = "✗"
	markerUpdate     = "↑"
	markerWarning    = "⚠"
)

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	return string(runes[:width-1]) + "…"
}

func padRight(s string, width int) string {
	s = truncate(s, width)
	w := len([]rune(s))
	if w >= width {
		return s
	}
	for i := w; i < width; i++ {
		s += " "
	}
	return s
}
