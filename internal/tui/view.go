package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/iota-uz/warroom/internal/engine"
)

// spinnerFrames are the braille characters used for the animated spinner.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// View renders the TUI.
func (m Model) View() string {
	if m.Width == 0 || m.Height == 0 {
		return m.renderMinimalView()
	}

	switch m.phase() {
	case engine.PhaseAPIKeySetup, engine.PhaseTopicInput:
		return m.renderInputView()
	case engine.PhaseError:
		return m.renderErrorView()
	case engine.PhaseDiscovery, engine.PhaseAskUser:
		return m.renderDiscoveryView()
	default:
		return m.renderDashboardView()
	}
}

func (m Model) renderMinimalView() string {
	var b strings.Builder
	b.WriteString(headerStyle.Render("  WAR ROOM v6"))
	b.WriteString("\n\n")
	b.WriteString(dimStyle.Render("  " + m.Engine.StatusLine()))
	b.WriteString("\n")
	return b.String()
}

func (m Model) renderInputView() string {
	var content strings.Builder

	content.WriteString(headerStyle.Render("  WAR ROOM v6"))
	content.WriteString("\n\n")

	switch m.phase() {
	case engine.PhaseAPIKeySetup:
		if m.APIKeyInput != nil {
			content.WriteString(dimStyle.Render("  OpenRouter API key not found."))
			content.WriteString("\n\n")
			content.WriteString("  " + m.APIKeyInput.View())
			content.WriteString("\n\n")
			content.WriteString(dimStyle.Render("  Press Enter to save to Keychain. ctrl+c to quit."))
		}
	case engine.PhaseTopicInput:
		if m.TopicInput != nil {
			content.WriteString(dimStyle.Render("  Enter your mission or topic for the debate:"))
			content.WriteString("\n\n")
			content.WriteString("  " + m.TopicInput.View())
			content.WriteString("\n\n")
			content.WriteString(dimStyle.Render("  Press Enter to start. q or ctrl+c to quit."))
		}
	}
	content.WriteString("\n")

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, content.String())
}

func (m Model) renderErrorView() string {
	errMsg := "unknown error"
	if m.Engine.Err() != nil {
		errMsg = m.Engine.Err().Error()
	}

	var content strings.Builder
	content.WriteString(errorStyle.Render("  ERROR"))
	content.WriteString("\n\n")
	content.WriteString(errorStyle.Render("  ✗ " + errMsg))
	content.WriteString("\n\n")
	content.WriteString(dimStyle.Render("  Press q or ctrl+c to exit."))
	content.WriteString("\n")

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, content.String())
}

func (m Model) renderDiscoveryView() string {
	ps := computeLayout(m.Width, m.Height)

	elapsed := m.elapsed()
	totalCost := m.Engine.TotalCost()
	header := renderHeader(-1, "", totalCost, elapsed, ps.TotalW, m.CheapMode)

	if m.phase() == engine.PhaseAskUser && m.AskUser != nil {
		askView := m.AskUser.View()
		status := renderStatusBar("Answering Opus's questions", ps.TotalW)
		return header + "\n" + askView + "\n" + status
	}

	showStats := ps.TotalW >= 70
	var body string
	if showStats {
		discFeedW := ps.TotalW - statsWidth - 3
		statsContent := m.renderStatsContent(statsWidth)
		feedCol := renderColumn("DISCOVERY", m.ActivityFeed.View(), discFeedW, ps.BodyH)
		statsCol := renderColumn("STATS", statsContent, statsWidth, ps.BodyH)
		body = joinColumns([][]string{feedCol, statsCol}, ps.BodyH)
	} else {
		feedCol := renderColumn("DISCOVERY", m.ActivityFeed.View(), ps.TotalW, ps.BodyH)
		body = strings.Join(feedCol, "\n")
	}

	status := renderStatusBar(m.Engine.StatusLine(), ps.TotalW)
	return header + "\n" + body + "\n" + status
}

func (m Model) renderDashboardView() string {
	ps := computeLayout(m.Width, m.Height)

	roundName := ""
	currentRound := m.Engine.CurrentRound()
	if currentRound >= 0 && currentRound <= 5 {
		roundName = m.Engine.Format().RoundName(currentRound)
	}
	elapsed := m.elapsed()
	totalCost := m.Engine.TotalCost()
	header := renderHeader(currentRound, roundName, totalCost, elapsed, ps.TotalW, m.CheapMode)

	feedCol := renderColumn("ACTIVITY", m.ActivityFeed.View(), ps.FeedW, ps.BodyH)

	var body string
	if ps.ShowRoster && ps.ShowStats {
		rosterContent := m.renderRosterContent(ps.RosterW)
		statsContent := m.renderStatsContent(ps.StatsW)
		rosterCol := renderColumn("MODELS", rosterContent, ps.RosterW, ps.BodyH)
		statsCol := renderColumn("STATS", statsContent, ps.StatsW, ps.BodyH)
		body = joinColumns([][]string{rosterCol, feedCol, statsCol}, ps.BodyH)
	} else if ps.ShowRoster {
		rosterContent := m.renderRosterContent(ps.RosterW)
		rosterCol := renderColumn("MODELS", rosterContent, ps.RosterW, ps.BodyH)
		body = joinColumns([][]string{rosterCol, feedCol}, ps.BodyH)
	} else {
		body = strings.Join(feedCol, "\n")
	}

	statusText := m.Engine.StatusLine()
	if m.phase() == engine.PhaseComplete {
		statusText = "Debate complete. Press q or ctrl+c to exit."
	}
	status := renderStatusBar(statusText, ps.TotalW)

	return header + "\n" + body + "\n" + status
}

func (m Model) renderRosterContent(maxW int) string {
	var b strings.Builder
	order := m.Engine.Format().DebaterKeys()

	for i, key := range order {
		if i > 0 {
			b.WriteString("\n")
		}

		nameStyle := lipgloss.NewStyle().Foreground(modelColor(key))
		status := m.modelStatus(key)
		indicator := modelStatusIndicator(status, m.SpinnerFrame)

		codename := m.Engine.GetCodename(key)

		cost := m.Engine.ModelCost(key)

		b.WriteString(fmt.Sprintf(" %s %s", indicator, nameStyle.Render(key)))

		var detail []string
		if codename != "" {
			detail = append(detail, dimStyle.Render(codename))
		}
		if cost > 0 {
			detail = append(detail, costStyle.Render(fmt.Sprintf("$%.3f", cost)))
		}
		if len(detail) > 0 {
			b.WriteString("\n   " + strings.Join(detail, " "))
		}
	}

	return b.String()
}

// renderFeedContentFromActivities renders the activity feed from engine activities.
func (m Model) renderFeedContentFromActivities(maxW int, activities []engine.Activity) string {
	var b strings.Builder
	currentRound := -1

	for _, entry := range activities {
		if entry.IsSystem {
			b.WriteString(dimStyle.Render(" "+entry.Label) + "\n")
			continue
		}

		if entry.Round != currentRound {
			if currentRound >= 0 {
				b.WriteString("\n")
			}
			currentRound = entry.Round
			roundName := m.Engine.Format().RoundName(entry.Round)
			b.WriteString(roundHeaderStyle.Render(fmt.Sprintf(" R%d %s", entry.Round, roundName)))
			b.WriteString("\n")
			ruleW := maxW / 3
			if ruleW < 10 {
				ruleW = 10
			}
			b.WriteString(" " + ruleStyle.Render(strings.Repeat("─", ruleW)) + "\n")
		}

		nameStyle := lipgloss.NewStyle().Foreground(modelColor(entry.ModelKey))
		name := nameStyle.Render(entry.ModelKey)

		codePart := ""
		if codename := m.Engine.GetCodename(entry.ModelKey); codename != "" && codename != entry.ModelKey {
			codePart = dimStyle.Render(" (" + codename + ")")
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
			frame := spinnerFrames[m.SpinnerFrame%len(spinnerFrames)]
			spinner := lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)).Render(frame)
			action := "calling..."
			if entry.Excerpt != "" {
				action = entry.Excerpt + "..."
			}
			order := m.Engine.Format().SpeakingOrder(m.Engine.CurrentRound())
			pos := fmt.Sprintf("(%d/%d)", m.Engine.CurrentModelIx()+1, len(order))
			elapsed := ""
			if !m.ModelCallStart.IsZero() && m.Env != nil && m.Env.Clock != nil {
				d := m.Env.Clock.Now().Sub(m.ModelCallStart)
				elapsed = " " + dimStyle.Render(formatCallElapsed(d))
			}
			b.WriteString(fmt.Sprintf("  %s%s: %s %s %s%s\n", name, codePart, spinner, action, dimStyle.Render(pos), elapsed))
		case "error":
			b.WriteString(fmt.Sprintf("  %s%s: %s\n", name, codePart, errorStyle.Render("error")))
			if entry.Excerpt != "" {
				b.WriteString("    " + errorStyle.Render(entry.Excerpt) + "\n")
			}
		}
	}

	return b.String()
}

// renderLogLinesFromEngine renders the engine's log lines.
func (m Model) renderLogLinesFromEngine(maxW int) string {
	var b strings.Builder
	for _, line := range m.Engine.LogLines() {
		b.WriteString(" " + line + "\n")
	}
	return b.String()
}

// Legacy methods kept for compatibility
func (m Model) renderFeedContent(maxW int) string {
	return m.renderFeedContentFromActivities(maxW, m.Engine.Activities())
}

func (m Model) renderLogLines(maxW int) string {
	return m.renderLogLinesFromEngine(maxW)
}

func (m Model) renderStatsContent(maxW int) string {
	var b strings.Builder

	promptTok := m.Engine.PromptTokens()
	completionTok := m.Engine.CompletionTokens()

	b.WriteString(panelTitleStyle.Render("Tokens") + "\n")
	b.WriteString(dimStyle.Render(" In:  ") + fmt.Sprintf("%s\n", formatNumber(promptTok)))
	b.WriteString(dimStyle.Render(" Out: ") + fmt.Sprintf("%s\n", formatNumber(completionTok)))
	b.WriteString("\n")

	totalCost := m.Engine.TotalCost()
	b.WriteString(panelTitleStyle.Render("Cost") + "\n")
	b.WriteString(dimStyle.Render(" Total: ") + costStyle.Render(fmt.Sprintf("$%.4f", totalCost)) + "\n")
	b.WriteString("\n")

	currentRound := m.Engine.CurrentRound()
	b.WriteString(panelTitleStyle.Render("Rounds") + "\n")
	for r := 0; r <= 5; r++ {
		indicator := roundStatusIndicator(r, currentRound, m.phase())
		label := fmt.Sprintf(" %s %d %s", indicator, r, roundLabel(r))

		if r == currentRound && (m.phase() == engine.PhaseRound || m.phase() == engine.PhaseRoundSummary || m.phase() == engine.PhaseRoundAutoMod) {
			b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)).Render(label) + "\n")
		} else if r < currentRound {
			b.WriteString(successStyle.Render(label) + "\n")
		} else {
			b.WriteString(dimStyle.Render(label) + "\n")
		}
	}

	return b.String()
}

func (m Model) modelStatus(key string) string {
	if m.phase() == engine.PhaseComplete {
		return "done"
	}
	if m.phase() != engine.PhaseRound && m.phase() != engine.PhaseRoundSummary && m.phase() != engine.PhaseRoundAutoMod {
		return "waiting"
	}

	currentRound := m.Engine.CurrentRound()
	currentModelIx := m.Engine.CurrentModelIx()
	order := m.Engine.Format().SpeakingOrder(currentRound)
	for i, k := range order {
		if k == key {
			if i < currentModelIx {
				return "done"
			}
			if i == currentModelIx && m.phase() == engine.PhaseRound {
				return "calling"
			}
			return "waiting"
		}
	}
	return "skip"
}

func formatCallElapsed(d time.Duration) string {
	s := int(d.Seconds())
	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}
	return fmt.Sprintf("%dm%02ds", s/60, s%60)
}

func formatNumber(n int) string {
	negative := n < 0
	if negative {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		if negative {
			return "-" + s
		}
		return s
	}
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
	if negative {
		return "-" + b.String()
	}
	return b.String()
}
