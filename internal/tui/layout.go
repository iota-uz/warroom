package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/iota-uz/warroom2/internal/config"
)

const (
	rosterWidth = 22
	statsWidth  = 22
	minWidth    = 40
	minHeight   = 10
)

// panelSizes holds computed dimensions for the dashboard panels.
type panelSizes struct {
	TotalW, TotalH     int
	RosterW            int
	FeedW              int
	StatsW             int
	BodyH              int // height available for the three-column body
	ShowRoster         bool
	ShowStats          bool
}

// computeLayout calculates panel dimensions from terminal size.
func computeLayout(w, h int) panelSizes {
	if w < minWidth {
		w = minWidth
	}
	if h < minHeight {
		h = minHeight
	}

	ps := panelSizes{
		TotalW: w,
		TotalH: h,
		BodyH:  h - 4, // 1 header + 1 status + 2 borders
	}
	if ps.BodyH < 3 {
		ps.BodyH = 3
	}

	switch {
	case w >= 100:
		ps.ShowRoster = true
		ps.ShowStats = true
		ps.RosterW = rosterWidth
		ps.StatsW = statsWidth
		ps.FeedW = w - ps.RosterW - ps.StatsW - 6 // 6 for borders (2 per panel)
	case w >= 70:
		ps.ShowRoster = true
		ps.ShowStats = false
		ps.RosterW = rosterWidth
		ps.FeedW = w - ps.RosterW - 4 // 4 for borders
	default:
		ps.ShowRoster = false
		ps.ShowStats = false
		ps.FeedW = w - 2 // 2 for single panel border
	}
	if ps.FeedW < 10 {
		ps.FeedW = 10
	}
	return ps
}

// renderPanel renders content inside a bordered box with an optional title.
func renderPanel(title, content string, w, h int, active bool) string {
	style := panelBorder
	if active {
		style = panelBorderActive
	}
	innerW := w - 2 // subtract left+right border
	if innerW < 1 {
		innerW = 1
	}
	innerH := h - 2 // subtract top+bottom border
	if innerH < 1 {
		innerH = 1
	}

	// Build title line if present.
	titleLine := ""
	if title != "" {
		titleLine = panelTitleStyle.Render(title) + "\n"
	}

	// Pad/truncate content to fill the panel.
	body := titleLine + content
	lines := strings.Split(body, "\n")

	// Truncate or pad to innerH lines.
	if len(lines) > innerH {
		lines = lines[:innerH]
	}
	for len(lines) < innerH {
		lines = append(lines, "")
	}

	// Truncate each line to innerW.
	for i, line := range lines {
		if lipgloss.Width(line) > innerW {
			lines[i] = truncateToWidth(line, innerW)
		}
	}

	rendered := strings.Join(lines, "\n")
	return style.Width(innerW).Height(innerH).Render(rendered)
}

// renderHeader renders the single-line header bar.
func renderHeader(round int, roundName string, totalCost float64, elapsed time.Duration, width int) string {
	left := headerStyle.Render("  WAR ROOM v6")

	center := ""
	if roundName != "" {
		center = headerStyle.Render(fmt.Sprintf("Round %d/6 %s", round+1, roundName))
	}

	elapsedStr := formatDuration(elapsed)
	costStr := costStyle.Render(fmt.Sprintf("$%.4f", totalCost))
	right := fmt.Sprintf("%s  %s", costStr, dimStyle.Render(elapsedStr))

	// Compose header: left + center + right
	leftW := lipgloss.Width(left)
	centerW := lipgloss.Width(center)
	rightW := lipgloss.Width(right)

	availCenter := width - leftW - rightW
	if availCenter < centerW {
		// Drop center if not enough room.
		gap := width - leftW - rightW
		if gap < 0 {
			gap = 0
		}
		return left + strings.Repeat(" ", gap) + right
	}

	gapLeft := (availCenter - centerW) / 2
	gapRight := availCenter - centerW - gapLeft
	if gapLeft < 1 {
		gapLeft = 1
	}
	if gapRight < 1 {
		gapRight = 1
	}
	return left + strings.Repeat(" ", gapLeft) + center + strings.Repeat(" ", gapRight) + right
}

// renderStatusBar renders the bottom status bar.
func renderStatusBar(action string, width int) string {
	hints := dimStyle.Render("↑↓:scroll  q:quit")
	left := statusBarStyle.Render("  " + action)

	leftW := lipgloss.Width(left)
	rightW := lipgloss.Width(hints)
	gap := width - leftW - rightW - 2
	if gap < 1 {
		return left
	}
	return left + strings.Repeat(" ", gap) + hints + "  "
}

// modelStatusIndicator returns a styled indicator for a model's current status.
func modelStatusIndicator(status string) string {
	switch status {
	case "done":
		return successStyle.Render("✓")
	case "calling":
		return lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)).Render("⠋")
	case "error":
		return errorStyle.Render("✗")
	case "skip":
		return dimStyle.Render("—")
	default: // waiting
		return dimStyle.Render("·")
	}
}

// roundStatusIndicator returns a styled indicator for a round's status.
func roundStatusIndicator(roundIdx, currentRound int, phase string) string {
	switch {
	case roundIdx < currentRound:
		return successStyle.Render("✓")
	case roundIdx == currentRound && (phase == phaseRound || phase == phaseRoundSummary || phase == phaseRoundAutoMod):
		return lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)).Render("▶")
	default:
		return dimStyle.Render("·")
	}
}

// formatDuration formats elapsed time as "Xm Ys".
func formatDuration(d time.Duration) string {
	m := int(d.Minutes())
	s := int(d.Seconds()) % 60
	if m > 0 {
		return fmt.Sprintf("%dm %02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

// truncateToWidth truncates a string to fit within a given visual width.
func truncateToWidth(s string, maxW int) string {
	if maxW <= 3 {
		return s[:maxW]
	}
	// Simple byte-level truncation (works for ASCII; good enough for logs).
	for lipgloss.Width(s) > maxW {
		s = s[:len(s)-1]
	}
	return s
}

// modelColor returns the lipgloss color for a model key.
func modelColor(modelKey string) lipgloss.Color {
	if c, ok := config.ModelColors[modelKey]; ok {
		return lipgloss.Color(c)
	}
	return lipgloss.Color(colorFg)
}

// roundLabel returns an abbreviated label for a round.
func roundLabel(round int) string {
	names := map[int]string{
		0: "RES",
		1: "PIT",
		2: "CHL",
		3: "CON",
		4: "SYN",
		5: "VOT",
	}
	if n, ok := names[round]; ok {
		return n
	}
	return "???"
}

// debaterKeys returns the 6 debater model keys (excluding sonar, moderator, summarizer).
func debaterKeys() []string {
	return []string{"deepseek", "kimi", "gpt", "opus", "gemini", "grok"}
}

