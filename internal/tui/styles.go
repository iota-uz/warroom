package tui

import "github.com/charmbracelet/lipgloss"

// Color palette (ANSI 256).
const (
	colorFg       = "252" // primary text
	colorFgDim    = "245" // secondary/muted text
	colorBorder   = "240" // panel borders
	colorBorderHi = "75"  // active/highlighted border
	colorHeader   = "255" // header text
	colorAccent   = "75"  // accent (progress, active items)
	colorSuccess  = "78"  // done/complete
	colorError    = "196" // errors
	colorCost     = "222" // cost figures
)

// Reusable styles.
var (
	// Panel border (rounded).
	panelBorder = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(colorBorder))

	// Active panel border.
	panelBorderActive = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(colorBorderHi))

	// Header bar.
	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(colorHeader))

	// Status bar.
	statusBarStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colorFgDim))

	// Panel title.
	panelTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(colorAccent))

	// Dim text.
	dimStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colorFgDim))

	// Success text.
	successStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colorSuccess))

	// Error text.
	errorStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colorError))

	// Cost figure text.
	costStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colorCost))

	// Round header in activity feed.
	roundHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color(colorHeader))

	// Excerpt text.
	excerptStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colorFgDim)).
			Italic(true)
)
