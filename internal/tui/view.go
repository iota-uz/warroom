package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/iota-uz/warroom2/internal/config"
)

// ActivityEntry is a structured log entry for the dashboard activity feed.
type ActivityEntry struct {
	Round     int
	ModelKey  string
	Codename  string
	RoundName string
	CharCount int
	Excerpt   string // first ~60 chars of response, single line
	Status    string // "done", "calling", "error"
	IsSystem  bool   // summaries, automod, discovery, smoke test, etc.
	Label     string // for system entries: "Summary", "Auto-mod", "Discovery", etc.
}

// View renders the TUI.
func (m Model) View() string {
	if m.Width == 0 || m.Height == 0 {
		// Before first WindowSizeMsg, show minimal output.
		return m.renderMinimalView()
	}

	switch m.Phase {
	case phaseAPIKeySetup, phaseTopicInput:
		return m.renderInputView()
	case phaseError:
		return m.renderErrorView()
	case phaseDiscovery, phaseAskUser:
		return m.renderDiscoveryView()
	default:
		return m.renderDashboardView()
	}
}

// renderMinimalView is shown before we know terminal dimensions.
func (m Model) renderMinimalView() string {
	var b strings.Builder
	b.WriteString(headerStyle.Render("  WAR ROOM v6"))
	b.WriteString("\n\n")
	b.WriteString(dimStyle.Render("  " + m.StatusLine))
	b.WriteString("\n")
	return b.String()
}

// renderInputView renders a centered box for API key or topic input.
func (m Model) renderInputView() string {
	title := "WAR ROOM v6"
	var content strings.Builder
	content.WriteString("\n")

	switch m.Phase {
	case phaseAPIKeySetup:
		if m.APIKeyInput != nil {
			content.WriteString(dimStyle.Render("  OpenRouter API key not found."))
			content.WriteString("\n\n")
			content.WriteString("  " + m.APIKeyInput.View())
			content.WriteString("\n\n")
			content.WriteString(dimStyle.Render("  Press Enter to save to Keychain. ctrl+c to quit."))
		}
	case phaseTopicInput:
		if m.TopicInput != nil {
			content.WriteString(dimStyle.Render("  Enter your mission or topic for the debate:"))
			content.WriteString("\n\n")
			content.WriteString("  " + m.TopicInput.View())
			content.WriteString("\n\n")
			content.WriteString(dimStyle.Render("  Press Enter to start. q or ctrl+c to quit."))
		}
	}
	content.WriteString("\n")

	boxW := m.Width - 4
	if boxW > 80 {
		boxW = 80
	}
	if boxW < 30 {
		boxW = 30
	}

	box := panelBorderActive.Width(boxW).Render(
		panelTitleStyle.Render(title) + "\n" + content.String(),
	)

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, box)
}

// renderErrorView renders a red-bordered error box.
func (m Model) renderErrorView() string {
	errMsg := "unknown error"
	if m.Err != nil {
		errMsg = m.Err.Error()
	}

	content := "\n" + errorStyle.Render("  ✗ "+errMsg) + "\n\n" +
		dimStyle.Render("  Press q or ctrl+c to exit.") + "\n"

	boxW := m.Width - 4
	if boxW > 80 {
		boxW = 80
	}
	if boxW < 30 {
		boxW = 30
	}

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(colorError)).
		Width(boxW).
		Render(panelTitleStyle.Render("ERROR") + content)

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, box)
}

// renderDiscoveryView renders a two-column layout during discovery.
func (m Model) renderDiscoveryView() string {
	ps := computeLayout(m.Width, m.Height)

	// Header.
	elapsed := m.elapsed()
	totalCost := m.totalCost()
	header := renderHeader(-1, "", totalCost, elapsed, ps.TotalW)

	// If in ask_user sub-phase, show the AskModel.
	if m.Phase == phaseAskUser && m.AskUser != nil {
		// AskUser takes the full body.
		askView := m.AskUser.View()
		status := renderStatusBar("Answering Opus's questions", ps.TotalW)
		return header + "\n" + askView + "\n" + status
	}

	// Activity feed (discovery log) — use viewport for scrolling.
	var body string
	if ps.ShowStats {
		statsContent := m.renderStatsContent(ps.StatsW - 2)
		feedPanel := renderPanel("DISCOVERY", m.ActivityFeed.View(), ps.FeedW+2, ps.BodyH, true)
		statsPanel := renderPanel("STATS", statsContent, ps.StatsW+2, ps.BodyH, false)
		body = lipgloss.JoinHorizontal(lipgloss.Top, feedPanel, statsPanel)
	} else {
		body = renderPanel("DISCOVERY", m.ActivityFeed.View(), ps.FeedW+2, ps.BodyH, true)
	}

	status := renderStatusBar(m.StatusLine, ps.TotalW)
	return header + "\n" + body + "\n" + status
}

// renderDashboardView renders the full 3-column dashboard.
func (m Model) renderDashboardView() string {
	ps := computeLayout(m.Width, m.Height)

	// Header.
	roundName := ""
	if m.CurrentRound >= 0 && m.CurrentRound <= 5 {
		roundName = config.RoundNames[m.CurrentRound]
	}
	elapsed := m.elapsed()
	totalCost := m.totalCost()
	header := renderHeader(m.CurrentRound, roundName, totalCost, elapsed, ps.TotalW)

	// Build feed panel using the viewport (content is synced in model.go).
	feedPanel := renderPanel("ACTIVITY", m.ActivityFeed.View(), ps.FeedW+2, ps.BodyH, true)

	var body string
	if ps.ShowRoster && ps.ShowStats {
		rosterContent := m.renderRosterContent(ps.RosterW - 2)
		statsContent := m.renderStatsContent(ps.StatsW - 2)
		rosterPanel := renderPanel("MODELS", rosterContent, ps.RosterW+2, ps.BodyH, false)
		statsPanel := renderPanel("STATS", statsContent, ps.StatsW+2, ps.BodyH, false)
		body = lipgloss.JoinHorizontal(lipgloss.Top, rosterPanel, feedPanel, statsPanel)
	} else if ps.ShowRoster {
		rosterContent := m.renderRosterContent(ps.RosterW - 2)
		rosterPanel := renderPanel("MODELS", rosterContent, ps.RosterW+2, ps.BodyH, false)
		body = lipgloss.JoinHorizontal(lipgloss.Top, rosterPanel, feedPanel)
	} else {
		body = feedPanel
	}

	// Status bar.
	statusText := m.StatusLine
	if m.Phase == phaseComplete {
		statusText = "Debate complete. Press q or ctrl+c to exit."
	}
	status := renderStatusBar(statusText, ps.TotalW)

	return header + "\n" + body + "\n" + status
}

// renderRosterContent renders the model roster panel content.
func (m Model) renderRosterContent(maxW int) string {
	var b strings.Builder
	order := debaterKeys()

	for i, key := range order {
		if i > 0 {
			b.WriteString("\n")
		}

		// Model name with accent color.
		nameStyle := lipgloss.NewStyle().Foreground(modelColor(key))
		status := m.modelStatus(key)
		indicator := modelStatusIndicator(status)

		// Codename.
		codename := ""
		if m.Anon != nil {
			codename = m.Anon.GetCodename(key)
		}

		// Per-model cost.
		cost := m.modelCost(key)

		// Line 1: indicator + name
		line1 := fmt.Sprintf(" %s %s", indicator, nameStyle.Render(key))
		b.WriteString(line1)

		// Line 2: codename + cost (if available)
		if codename != "" || cost > 0 {
			b.WriteString("\n")
			parts := []string{"  "}
			if codename != "" {
				parts = append(parts, dimStyle.Render(codename))
			}
			if cost > 0 {
				parts = append(parts, costStyle.Render(fmt.Sprintf("$%.3f", cost)))
			}
			b.WriteString(strings.Join(parts, " "))
		}

		// Line 3: status text
		b.WriteString("\n")
		b.WriteString("   " + dimStyle.Render(status))
	}

	return b.String()
}

// renderFeedContent renders the activity feed as scrollable content.
func (m Model) renderFeedContent(maxW int) string {
	if len(m.Activities) == 0 {
		// Fall back to LogLines if no structured activities yet.
		return m.renderLogLines(maxW)
	}

	var b strings.Builder
	currentRound := -1

	for _, entry := range m.Activities {
		if entry.IsSystem {
			b.WriteString(dimStyle.Render(" "+entry.Label) + "\n")
			continue
		}

		// Round header when round changes.
		if entry.Round != currentRound {
			if currentRound >= 0 {
				b.WriteString("\n")
			}
			currentRound = entry.Round
			b.WriteString(roundHeaderStyle.Render(fmt.Sprintf(" R%d %s", entry.Round, entry.RoundName)))
			b.WriteString("\n")
		}

		// Model entry line.
		nameStyle := lipgloss.NewStyle().Foreground(modelColor(entry.ModelKey))
		name := nameStyle.Render(entry.ModelKey)

		codePart := ""
		if entry.Codename != "" {
			codePart = dimStyle.Render(" ("+entry.Codename+")")
		}

		switch entry.Status {
		case "done":
			charCount := dimStyle.Render(fmt.Sprintf("%s ch", formatNumber(entry.CharCount)))
			b.WriteString(fmt.Sprintf("  %s%s: %s\n", name, codePart, charCount))
			if entry.Excerpt != "" {
				excW := maxW - 6
				if excW < 10 {
					excW = 10
				}
				exc := entry.Excerpt
				if len(exc) > excW {
					exc = exc[:excW-3] + "..."
				}
				b.WriteString("    " + excerptStyle.Render(exc) + "\n")
			}
		case "calling":
			b.WriteString(fmt.Sprintf("  %s%s: %s calling...\n", name, codePart, lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)).Render("⠋")))
		case "error":
			b.WriteString(fmt.Sprintf("  %s%s: %s\n", name, codePart, errorStyle.Render("error")))
			if entry.Excerpt != "" {
				b.WriteString("    " + errorStyle.Render(entry.Excerpt) + "\n")
			}
		}
	}

	return b.String()
}

// renderLogLines renders the classic log lines (fallback).
func (m Model) renderLogLines(maxW int) string {
	var b strings.Builder
	for _, line := range m.LogLines {
		b.WriteString(" " + line + "\n")
	}
	return b.String()
}

// renderStatsContent renders the stats panel content.
func (m Model) renderStatsContent(maxW int) string {
	var b strings.Builder

	// Token counts.
	promptTok := 0
	completionTok := 0
	if m.Cost != nil {
		promptTok = m.Cost.PromptTokens
		completionTok = m.Cost.CompletionTokens
	}

	b.WriteString(panelTitleStyle.Render("Tokens") + "\n")
	b.WriteString(dimStyle.Render(" In:  ") + fmt.Sprintf("%s\n", formatNumber(promptTok)))
	b.WriteString(dimStyle.Render(" Out: ") + fmt.Sprintf("%s\n", formatNumber(completionTok)))
	b.WriteString("\n")

	// Cost.
	totalCost := m.totalCost()
	b.WriteString(panelTitleStyle.Render("Cost") + "\n")
	b.WriteString(dimStyle.Render(" Total: ") + costStyle.Render(fmt.Sprintf("$%.4f", totalCost)) + "\n")
	b.WriteString("\n")

	// Round checklist.
	b.WriteString(panelTitleStyle.Render("Rounds") + "\n")
	for r := 0; r <= 5; r++ {
		indicator := roundStatusIndicator(r, m.CurrentRound, m.Phase)
		label := fmt.Sprintf(" %s %d %s", indicator, r, roundLabel(r))

		if r == m.CurrentRound && (m.Phase == phaseRound || m.Phase == phaseRoundSummary || m.Phase == phaseRoundAutoMod) {
			b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)).Render(label) + "\n")
		} else if r < m.CurrentRound {
			b.WriteString(successStyle.Render(label) + "\n")
		} else {
			b.WriteString(dimStyle.Render(label) + "\n")
		}
	}

	return b.String()
}

// modelStatus returns the current status of a model in the active round.
func (m Model) modelStatus(key string) string {
	if m.Phase == phaseComplete {
		return "done"
	}
	if m.Phase != phaseRound && m.Phase != phaseRoundSummary && m.Phase != phaseRoundAutoMod {
		return "waiting"
	}

	order := config.SpeakingOrderByRound[m.CurrentRound]
	for i, k := range order {
		if k == key {
			if i < m.CurrentModelIx {
				return "done"
			}
			if i == m.CurrentModelIx && m.Phase == phaseRound {
				return "calling"
			}
			return "waiting"
		}
	}
	// Model not in this round's order (e.g., Round 4 only has gpt + opus).
	return "skip"
}

// modelCost returns the accumulated cost for a single model.
func (m Model) modelCost(key string) float64 {
	if m.CostDetail == nil {
		return 0
	}
	return m.CostDetail.ModelCost(key)
}

// totalCost returns the total debate cost.
func (m Model) totalCost() float64 {
	if m.CostDetail != nil {
		return m.CostDetail.TotalCost()
	}
	if m.Cost != nil {
		return m.Cost.TotalCost()
	}
	return 0
}

// formatNumber formats an integer with comma separators.
func formatNumber(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	// Insert commas from right to left.
	var b strings.Builder
	offset := len(s) % 3
	if offset > 0 {
		b.WriteString(s[:offset])
	}
	for i := offset; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
