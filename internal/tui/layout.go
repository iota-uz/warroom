package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/iota-uz/warroom/internal/config"
)

const (
	rosterWidth = 22
	statsWidth  = 22
	minWidth    = 40
	minHeight   = 10
)

// panelSizes holds computed dimensions for the dashboard columns.
type panelSizes struct {
	TotalW, TotalH int
	RosterW        int
	FeedW          int
	StatsW         int
	BodyH          int // height available for the column body (between rules)
	ShowRoster     bool
	ShowStats      bool
}

// computeLayout calculates column dimensions from terminal size.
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
		BodyH:  h - 4, // header + rule + rule + status
	}
	if ps.BodyH < 3 {
		ps.BodyH = 3
	}

	// Column separators: " │ " = 3 chars each.
	switch {
	case w >= 100:
		ps.ShowRoster = true
		ps.ShowStats = true
		ps.RosterW = rosterWidth
		ps.StatsW = statsWidth
		ps.FeedW = w - ps.RosterW - ps.StatsW - 6 // 2 separators × 3 chars
	case w >= 70:
		ps.ShowRoster = true
		ps.ShowStats = false
		ps.RosterW = rosterWidth
		ps.FeedW = w - ps.RosterW - 3 // 1 separator
	default:
		ps.ShowRoster = false
		ps.ShowStats = false
		ps.FeedW = w
	}
	if ps.FeedW < 10 {
		ps.FeedW = 10
	}
	return ps
}

// renderColumn renders a column as a slice of lines, each padded to width w.
// Returns exactly h lines. Title goes on the first line if non-empty.
func renderColumn(title, content string, w, h int) []string {
	lines := make([]string, 0, h)

	// Title line (indented to align with content).
	if title != "" {
		lines = append(lines, " "+panelTitleStyle.Render(title))
	}

	// Content lines.
	contentLines := strings.Split(content, "\n")
	lines = append(lines, contentLines...)

	// Truncate to h.
	if len(lines) > h {
		lines = lines[:h]
	}
	// Pad to h.
	for len(lines) < h {
		lines = append(lines, "")
	}

	// Ensure each line is exactly w chars wide.
	for i, line := range lines {
		lw := lipgloss.Width(line)
		if lw > w {
			lines[i] = truncateToWidth(line, w)
		} else if lw < w {
			lines[i] = line + strings.Repeat(" ", w-lw)
		}
	}

	return lines
}

// joinColumns joins multiple columns side-by-side with " │ " separators.
func joinColumns(columns [][]string, h int) string {
	sep := " " + ruleStyle.Render("│") + " "
	var b strings.Builder
	for row := 0; row < h; row++ {
		for ci, col := range columns {
			if ci > 0 {
				b.WriteString(sep)
			}
			if row < len(col) {
				b.WriteString(col[row])
			}
		}
		if row < h-1 {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// horizontalRule renders a full-width thin horizontal rule.
func horizontalRule(width int) string {
	rw := width - 2
	if rw < 1 {
		rw = 1
	}
	return " " + ruleStyle.Render(strings.Repeat("─", rw))
}

// renderHeader renders the header bar followed by a horizontal rule.
func renderHeader(round int, roundName string, totalCost float64, elapsed time.Duration, width int, cheapMode bool) string {
	left := headerStyle.Render("  WAR ROOM v6")
	if cheapMode {
		left += " " + cheapModeStyle.Render(" CHEAP ")
	}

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

	rightContent := fmt.Sprintf("%s  %s", costStr, dimStyle.Render(elapsedStr))
	var headerLine string
	if leftW+rightW > width {
		allowedRightW := width - leftW
		if allowedRightW < 0 {
			allowedRightW = 0
		}
		truncatedRight := truncateToWidth(rightContent, allowedRightW)
		headerLine = left + truncatedRight
	} else {
		availCenter := width - leftW - rightW
		if availCenter < centerW {
			gap := width - leftW - rightW
			if gap < 0 {
				gap = 0
			}
			headerLine = left + strings.Repeat(" ", gap) + right
		} else {
			gapLeft := (availCenter - centerW) / 2
			gapRight := availCenter - centerW - gapLeft
			if gapLeft < 1 {
				gapLeft = 1
			}
			if gapRight < 1 {
				gapRight = 1
			}
			headerLine = left + strings.Repeat(" ", gapLeft) + center + strings.Repeat(" ", gapRight) + right
		}
	}

	return headerLine + "\n" + horizontalRule(width)
}

// renderStatusBar renders the horizontal rule and status bar.
func renderStatusBar(action string, width int) string {
	rule := horizontalRule(width)
	hints := dimStyle.Render("↑↓  q")
	left := statusBarStyle.Render("  " + action)

	leftW := lipgloss.Width(left)
	rightW := lipgloss.Width(hints)
	gap := width - leftW - rightW - 2
	var statusLine string
	if gap < 1 {
		statusLine = left
	} else {
		statusLine = left + strings.Repeat(" ", gap) + hints + "  "
	}
	return rule + "\n" + statusLine
}

// modelStatusIndicator returns a styled indicator for a model's current status.
func modelStatusIndicator(status string, spinnerFrame int) string {
	switch status {
	case "done":
		return successStyle.Render("✓")
	case "calling":
		frame := spinnerFrames[spinnerFrame%len(spinnerFrames)]
		return lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)).Render(frame)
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
// It uses lipgloss.Width and rune-aware trimming so ANSI sequences and UTF-8
// are preserved and no byte-level slicing can corrupt or panic.
func truncateToWidth(s string, maxW int) string {
	if lipgloss.Width(s) <= maxW {
		return s
	}
	for lipgloss.Width(s) > maxW && len(s) > 0 {
		_, size := utf8.DecodeLastRuneInString(s)
		if size == 0 {
			break
		}
		s = s[:len(s)-size]
	}
	return s
}

// wordWrap breaks a long line into multiple lines, splitting at word boundaries.
// Each resulting line is at most maxW characters (or a single long word if no break fits).
func wordWrap(s string, maxW int) []string {
	if maxW <= 0 {
		return []string{s}
	}
	if len(s) <= maxW {
		return []string{s}
	}
	var lines []string
	for len(s) > 0 {
		if len(s) <= maxW {
			lines = append(lines, s)
			break
		}
		// Find last space within maxW.
		cut := maxW
		for cut > 0 && s[cut] != ' ' {
			cut--
		}
		if cut == 0 {
			// No space found — hard break.
			cut = maxW
		}
		lines = append(lines, s[:cut])
		s = s[cut:]
		// Trim leading space on next segment.
		if len(s) > 0 && s[0] == ' ' {
			s = s[1:]
		}
	}
	return lines
}

// modelColor returns the lipgloss color for a model key.
func modelColor(modelKey string) lipgloss.Color {
	if c, ok := config.ModelColors[modelKey]; ok {
		return lipgloss.Color(c)
	}
	return lipgloss.Color(colorFg)
}

// roundLabel returns an abbreviated label for a round.
// Abbreviations correspond to config.RoundNames (RES→RESEARCH, PIT→PITCH, etc.);
// keep in sync if round names change.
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
// Source of truth: config.Models; keep this list in sync if debater models are added or removed.
func debaterKeys() []string {
	return []string{"deepseek", "kimi", "gpt", "opus", "gemini", "grok"}
}
