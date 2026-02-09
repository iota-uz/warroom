package tui

import "github.com/charmbracelet/lipgloss"

// Color palette (ANSI 256).
const (
	colorFg       = "252" // primary text
	colorFgDim    = "245" // secondary/muted text
	colorBorder   = "240" // separators, rules
	colorBorderHi = "240" // same as border (no active border — chrome removed)
	colorHeader   = "255" // header text
	colorAccent   = "75"  // accent (spinner, active items)
	colorSuccess  = "78"  // done/complete
	colorError    = "196" // errors
	colorCost     = "180" // cost figures (muted amber)
)

// Reusable styles.
var (
	// Header bar.
	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(colorHeader))

	// Status bar.
	statusBarStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colorFgDim))

	// Column/section title (bold white — minimal, professional).
	panelTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(colorHeader))

	// Horizontal rule / column separator.
	ruleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colorBorder))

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

	// Cheap mode badge.
	cheapModeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("0")).
			Background(lipgloss.Color("220")) // yellow/gold background
)
