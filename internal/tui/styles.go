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

	// Column/section title — same as header (bold white); alias to keep in sync.
	panelTitleStyle = headerStyle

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

	// Round header in activity feed — same as header; alias to keep in sync.
	roundHeaderStyle = headerStyle

	// Excerpt text.
	excerptStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colorFgDim)).
			Italic(true)

	// Streaming preview text.
	previewStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colorFgDim)).
			Italic(true)

	// Cheap mode badge.
	cheapModeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("0")).
			Background(lipgloss.Color("220")) // yellow/gold background

	// Banner styles for starting screen.
	bannerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(colorHeader)).
			BorderStyle(lipgloss.DoubleBorder()).
			BorderForeground(lipgloss.Color(colorAccent)).
			Padding(1, 4).
			Align(lipgloss.Center)

	taglineStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colorFgDim)).
			Italic(true)

	sectionLabelStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color(colorFgDim))

	// Session list: highlighted row.
	sessionActiveStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color(colorAccent)).
				Bold(true)

	// Session list: status badges.
	sessionStatusInProgress = lipgloss.NewStyle().
				Foreground(lipgloss.Color(colorAccent))
	sessionStatusComplete = lipgloss.NewStyle().
				Foreground(lipgloss.Color(colorSuccess))
	sessionStatusError = lipgloss.NewStyle().
				Foreground(lipgloss.Color(colorError))
)
