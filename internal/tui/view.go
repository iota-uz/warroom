package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/engine"
)

// spinnerFrames are the braille characters used for the animated spinner.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// ActivityEntry is a structured log entry for the dashboard activity feed.
type ActivityEntry struct {
	Round      int
	ModelKey   string
	Codename   string
	RoundName  string
	CharCount  int
	Excerpt    string // first ~60 chars of response, single line
	Status     string // "done", "calling", "error"
	IsSystem   bool   // summaries, automod, discovery, smoke test, etc.
	Label      string // for system entries: "Summary", "Auto-mod", "Discovery", etc.
	HasPreview bool   // true when Excerpt contains streaming preview content
}

// View renders the TUI.
func (m Model) View() string {
	if m.Width == 0 || m.Height == 0 {
		// Before first WindowSizeMsg, show minimal output.
		return m.renderMinimalView()
	}

	switch m.Phase {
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

// renderMinimalView is shown before we know terminal dimensions.
func (m Model) renderMinimalView() string {
	var b strings.Builder
	b.WriteString(headerStyle.Render("  WAR ROOM v6"))
	b.WriteString("\n\n")
	b.WriteString(dimStyle.Render("  " + m.StatusLine))
	b.WriteString("\n")
	return b.String()
}

// renderBanner renders the double-border banner with title and tagline.
func renderBanner(width int) string {
	narrow := width < 80

	if narrow {
		// Simplified banner for narrow terminals.
		var b strings.Builder
		b.WriteString(headerStyle.Render("WAR ROOM v6"))
		b.WriteString("\n")
		b.WriteString(taglineStyle.Render("Multi-LLM Debate Arena"))
		return b.String()
	}

	title := "WAR  ROOM  v6"
	tagline := "Multi-LLM Debate Arena"
	inner := title + "\n" + tagline
	return bannerStyle.Render(inner)
}

// renderModelLineup renders the model names in their colors.
func (m Model) renderModelLineup(width int) string {
	narrow := width < 80
	order := m.Preset.SpeakingOrder(0)

	var models []string
	for _, key := range order {
		s := lipgloss.NewStyle().Foreground(modelColor(key)).Bold(true).Render(key)
		models = append(models, s)
	}

	var b strings.Builder
	b.WriteString(sectionLabelStyle.Render("MODELS"))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render(strings.Repeat("\u2500", 30)))
	b.WriteString("\n")

	if narrow {
		// Stack models in 2 rows for narrow terminals.
		half := (len(models) + 1) / 2
		b.WriteString(" " + strings.Join(models[:half], "  "))
		b.WriteString("\n")
		b.WriteString(" " + strings.Join(models[half:], "  "))
	} else {
		b.WriteString(" " + strings.Join(models, "  "))
	}

	if m.CheapMode {
		b.WriteString("  " + cheapModeStyle.Render(" CHEAP "))
	}

	return b.String()
}

// renderRoundPipeline renders the round names as a pipeline.
func (m Model) renderRoundPipeline() string {
	var names []string
	for r := 0; r < m.Preset.RoundCount(); r++ {
		names = append(names, m.Preset.RoundName(r))
	}

	var b strings.Builder
	b.WriteString(sectionLabelStyle.Render("ROUNDS"))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render(strings.Repeat("\u2500", 30)))
	b.WriteString("\n")
	b.WriteString(" " + dimStyle.Render(strings.Join(names, " \u203a ")))
	return b.String()
}

// renderInputView renders a clean, centered prompt for API key or topic input.
func (m Model) renderInputView() string {
	var content strings.Builder

	switch m.Phase {
	case engine.PhaseAPIKeySetup:
		// API key setup: banner + minimal input.
		content.WriteString(renderBanner(m.Width))
		content.WriteString("\n\n")
		if m.APIKeyInput != nil {
			content.WriteString(dimStyle.Render("OpenRouter API key not found."))
			content.WriteString("\n\n")
			content.WriteString(m.APIKeyInput.View())
			content.WriteString("\n\n")
			content.WriteString(dimStyle.Render("Press Enter to save to Keychain. ctrl+c to quit."))
		}

	case engine.PhaseTopicInput:
		// Full starting screen with banner, models, rounds, and input.
		content.WriteString(renderBanner(m.Width))
		content.WriteString("\n\n")

		if m.Preset != nil {
			content.WriteString(m.renderModelLineup(m.Width))
			content.WriteString("\n\n")

			if m.Width >= 80 {
				content.WriteString(m.renderRoundPipeline())
				content.WriteString("\n\n")
			}
		}

		content.WriteString("\n")
		content.WriteString(dimStyle.Render("Enter your mission or topic for the debate:"))
		content.WriteString("\n\n")

		if m.TopicInput != nil {
			content.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)).Render("\u203a ") + m.TopicInput.View())
		}
		content.WriteString("\n\n")
		content.WriteString(dimStyle.Render("Press Enter to start \u00b7 q or ctrl+c to quit"))
	}

	content.WriteString("\n")
	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, content.String())
}

// renderErrorView renders a centered error message.
func (m Model) renderErrorView() string {
	errMsg := "unknown error"
	if m.Err != nil {
		errMsg = m.Err.Error()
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

// renderDiscoveryView renders a two-column layout during discovery.
func (m Model) renderDiscoveryView() string {
	ps := computeLayout(m.Width, m.Height)

	// Header with turn progress.
	elapsed := m.elapsed()
	totalCost := m.totalCost()
	roundName := ""
	if m.DiscoveryTurns > 0 && m.MaxDiscoveryTurns > 0 {
		roundName = fmt.Sprintf("Discovery — Turn %d/%d", m.DiscoveryTurns, m.MaxDiscoveryTurns)
	} else if m.Phase == engine.PhaseDiscovery || m.Phase == engine.PhaseAskUser {
		roundName = "Discovery"
	}
	header := renderHeader(-1, roundName, totalCost, elapsed, ps.TotalW, m.CheapMode)

	// If in ask_user sub-phase, show inline AskUser with feed above.
	if m.Phase == engine.PhaseAskUser && m.AskUser != nil {
		turnInfo := ""
		if m.MaxDiscoveryTurns > 0 {
			turnInfo = fmt.Sprintf(" — turn %d/%d", m.DiscoveryTurns+1, m.MaxDiscoveryTurns)
		}
		statusText := fmt.Sprintf("Answering Opus's questions%s", turnInfo)

		// Narrow terminal fallback: full-screen AskUser.
		if ps.BodyH < 15 {
			askView := m.AskUser.View()
			status := renderStatusBar(statusText, ps.TotalW)
			return header + "\n" + askView + "\n" + status
		}

		// Split layout: feed on top, separator, AskUser below.
		feedH := ps.BodyH * 2 / 5
		if feedH < 3 {
			feedH = 3
		}
		askH := ps.BodyH - feedH - 1 // 1 for separator
		if askH < 5 {
			askH = 5
			feedH = ps.BodyH - askH - 1
		}

		// Render feed section (truncated to feedH).
		feedContent := m.renderFeedContent(ps.TotalW)
		feedLines := strings.Split(feedContent, "\n")
		// Show last feedH lines (most recent activity).
		if len(feedLines) > feedH {
			feedLines = feedLines[len(feedLines)-feedH:]
		}
		for len(feedLines) < feedH {
			feedLines = append(feedLines, "")
		}
		feedSection := strings.Join(feedLines, "\n")

		// Separator.
		sep := " " + ruleStyle.Render(strings.Repeat("─", ps.TotalW-2))

		// AskUser section.
		askView := m.AskUser.View()
		askLines := strings.Split(askView, "\n")
		if len(askLines) > askH {
			askLines = askLines[:askH]
		}
		for len(askLines) < askH {
			askLines = append(askLines, "")
		}
		askSection := strings.Join(askLines, "\n")

		status := renderStatusBar(statusText, ps.TotalW)
		return header + "\n" + feedSection + "\n" + sep + "\n" + askSection + "\n" + status
	}

	// Discovery uses 2 columns max (no roster).
	showStats := ps.TotalW >= 70
	var body string
	if showStats {
		discFeedW := ps.TotalW - statsWidth - 3 // 1 separator
		statsContent := m.renderStatsContent(statsWidth)
		feedCol := renderColumn("DISCOVERY", m.ActivityFeed.View(), discFeedW, ps.BodyH)
		statsCol := renderColumn("STATS", statsContent, statsWidth, ps.BodyH)
		body = joinColumns([][]string{feedCol, statsCol}, ps.BodyH)
	} else {
		feedCol := renderColumn("DISCOVERY", m.ActivityFeed.View(), ps.TotalW, ps.BodyH)
		body = strings.Join(feedCol, "\n")
	}

	status := renderStatusBar(m.StatusLine, ps.TotalW)
	return header + "\n" + body + "\n" + status
}

// renderDashboardView renders the full 3-column dashboard.
func (m Model) renderDashboardView() string {
	ps := computeLayout(m.Width, m.Height)

	// Header.
	roundName := ""
	if m.Preset != nil && m.CurrentRound >= 0 && m.CurrentRound < m.Preset.RoundCount() {
		roundName = m.Preset.RoundName(m.CurrentRound)
	}
	elapsed := m.elapsed()
	totalCost := m.totalCost()
	header := renderHeader(m.CurrentRound, roundName, totalCost, elapsed, ps.TotalW, m.CheapMode)

	// Build columns.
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

	// Status bar.
	statusText := m.StatusLine
	if m.Phase == engine.PhaseComplete {
		statusText = "Debate complete. Press q or ctrl+c to exit."
	}
	status := renderStatusBar(statusText, ps.TotalW)

	return header + "\n" + body + "\n" + status
}

// renderRosterContent renders the model roster column content.
func (m Model) renderRosterContent(maxW int) string {
	var b strings.Builder
	order := m.Preset.SpeakingOrder(0)

	for i, key := range order {
		if i > 0 {
			b.WriteString("\n")
		}

		// Model name with accent color.
		nameStyle := lipgloss.NewStyle().Foreground(modelColor(key))
		status := m.modelStatus(key)
		indicator := modelStatusIndicator(status, m.SpinnerFrame)

		// Codename.
		codename := ""
		if m.Anon != nil {
			codename = m.Anon.GetCodename(key)
		}

		// Per-model cost.
		cost := m.modelCost(key)

		// Line 1: indicator + name (+ cheap model label)
		b.WriteString(fmt.Sprintf(" %s %s", indicator, nameStyle.Render(key)))
		if m.CheapMode {
			if cl := config.CheapDisplayLabels[key]; cl != "" {
				b.WriteString(" " + dimStyle.Render("("+cl+")"))
			}
		}

		// Line 2: codename + cost (compact)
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

// renderFeedContent renders the activity feed as scrollable content.
func (m Model) renderFeedContent(maxW int) string {
	if len(m.Activities) == 0 {
		// Fall back to LogLines if no structured activities yet.
		return m.renderLogLines(maxW)
	}

	var b strings.Builder
	currentRound := -2 // sentinel: no round emitted yet

	for _, entry := range m.Activities {
		if entry.IsSystem {
			b.WriteString(dimStyle.Render(" "+entry.Label) + "\n")
			if entry.Excerpt != "" {
				for _, excLine := range strings.Split(entry.Excerpt, "\n") {
					b.WriteString("    " + excerptStyle.Render(excLine) + "\n")
				}
			}
			continue
		}

		// Round header when round changes.
		if entry.Round != currentRound {
			if currentRound >= 0 {
				b.WriteString("\n")
			}
			currentRound = entry.Round

			var headerText string
			if entry.Round < 0 {
				headerText = " DISCOVERY"
			} else {
				headerText = fmt.Sprintf(" R%d %s", entry.Round, entry.RoundName)
			}
			b.WriteString(roundHeaderStyle.Render(headerText))
			b.WriteString("\n")
			// Thin rule under round header for visual grouping.
			ruleW := maxW / 3
			if ruleW < 10 {
				ruleW = 10
			}
			b.WriteString(" " + ruleStyle.Render(strings.Repeat("─", ruleW)) + "\n")
		}

		// Model entry line.
		nameStyle := lipgloss.NewStyle().Foreground(modelColor(entry.ModelKey))
		name := nameStyle.Render(entry.ModelKey)
		if m.CheapMode {
			if cl := config.CheapDisplayLabels[entry.ModelKey]; cl != "" {
				name += " " + dimStyle.Render("("+cl+")")
			}
		}

		codePart := ""
		if entry.Codename != "" && entry.Round >= 0 {
			codePart = dimStyle.Render(" (" + entry.Codename + ")")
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
				for _, excLine := range strings.Split(entry.Excerpt, "\n") {
					if len(excLine) > excW {
						excLine = excLine[:excW-3] + "..."
					}
					b.WriteString("    " + excerptStyle.Render(excLine) + "\n")
				}
			}
		case "calling":
			frame := spinnerFrames[m.SpinnerFrame%len(spinnerFrames)]
			spinner := lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)).Render(frame)
			// Position and elapsed.
			pos := ""
			if entry.Round >= 0 {
				order := m.Preset.SpeakingOrder(m.CurrentRound)
				pos = fmt.Sprintf("(%d/%d)", m.CurrentModelIx+1, len(order))
			} else if m.MaxDiscoveryTurns > 0 {
				pos = fmt.Sprintf("(turn %d/%d)", m.DiscoveryTurns+1, m.MaxDiscoveryTurns)
			}
			elapsed := ""
			if !m.ModelCallStart.IsZero() && m.Env != nil && m.Env.Clock != nil {
				d := m.Env.Clock.Now().Sub(m.ModelCallStart)
				elapsed = " " + dimStyle.Render(formatCallElapsed(d))
			}
			if entry.HasPreview {
				// Streaming preview: show spinner + "thinking..." header, then indented preview lines.
				b.WriteString(fmt.Sprintf("  %s%s: %s thinking... %s%s\n", name, codePart, spinner, dimStyle.Render(pos), elapsed))
				previewLines := previewLines(entry.Excerpt, maxW-6, 3)
				for _, pl := range previewLines {
					b.WriteString("    " + previewStyle.Render(pl) + "\n")
				}
			} else {
				// Tool name or "calling..." without preview.
				action := "calling..."
				if entry.Excerpt != "" {
					action = entry.Excerpt + "..."
				}
				b.WriteString(fmt.Sprintf("  %s%s: %s %s %s%s\n", name, codePart, spinner, action, dimStyle.Render(pos), elapsed))
			}
		case "error":
			b.WriteString(fmt.Sprintf("  %s%s: %s\n", name, codePart, errorStyle.Render("error")))
			if entry.Excerpt != "" {
				b.WriteString("    " + errorStyle.Render(entry.Excerpt) + "\n")
			}
		}
	}

	return b.String()
}

// renderLogLines renders the classic log lines (fallback) with word wrapping.
func (m Model) renderLogLines(maxW int) string {
	var b strings.Builder
	wrapW := maxW - 2 // 1 char indent + 1 margin
	if wrapW < 20 {
		wrapW = 20
	}
	for _, line := range m.LogLines {
		if len(line) <= wrapW {
			b.WriteString(" " + line + "\n")
		} else {
			wrapped := wordWrap(line, wrapW)
			for i, wl := range wrapped {
				if i == 0 {
					b.WriteString(" " + wl + "\n")
				} else {
					b.WriteString("   " + wl + "\n") // continuation indent
				}
			}
		}
	}
	return b.String()
}

// renderStatsContent renders the stats column content.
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
	for r := 0; r < m.Preset.RoundCount(); r++ {
		indicator := roundStatusIndicator(r, m.CurrentRound, m.Phase)
		label := fmt.Sprintf(" %s %d %s", indicator, r, m.Preset.RoundName(r))

		if r == m.CurrentRound && (m.Phase == engine.PhaseRound || m.Phase == engine.PhaseRoundSummary || m.Phase == engine.PhaseRoundAutoMod) {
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
	if m.Phase == engine.PhaseComplete {
		return "done"
	}
	if m.Phase != engine.PhaseRound && m.Phase != engine.PhaseRoundSummary && m.Phase != engine.PhaseRoundAutoMod {
		return "waiting"
	}

	order := m.Preset.SpeakingOrder(m.CurrentRound)
	for i, k := range order {
		if k == key {
			if i < m.CurrentModelIx {
				return "done"
			}
			if i == m.CurrentModelIx && m.Phase == engine.PhaseRound {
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

// formatCallElapsed formats the elapsed time for a model call.
func formatCallElapsed(d time.Duration) string {
	s := int(d.Seconds())
	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}
	return fmt.Sprintf("%dm%02ds", s/60, s%60)
}

// truncatePreview returns the last portion of streaming content, limited to ~200 runes.
func truncatePreview(content string) string {
	const maxRunes = 200
	runes := []rune(content)
	if len(runes) <= maxRunes {
		return content
	}
	return string(runes[len(runes)-maxRunes:])
}

// previewLines splits preview text into at most maxLines lines, each at most maxW runes.
func previewLines(text string, maxW, maxLines int) []string {
	if maxW < 10 {
		maxW = 10
	}
	// Replace newlines with spaces, trim.
	text = strings.ReplaceAll(text, "\n", " ")
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}

	runes := []rune(text)
	var lines []string
	for len(runes) > 0 && len(lines) < maxLines {
		if len(runes) <= maxW {
			lines = append(lines, string(runes))
			break
		}
		// Find break point at word boundary.
		cut := maxW
		for cut > 0 && runes[cut] != ' ' {
			cut--
		}
		if cut == 0 {
			cut = maxW
		}
		lines = append(lines, string(runes[:cut]))
		runes = []rune(strings.TrimSpace(string(runes[cut:])))
	}
	return lines
}

// formatNumber formats an integer with comma separators.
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
	// Insert commas from right to left (digits only), then reapply minus.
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
