package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/config"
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

// safeActivityFeedView returns a robust feed view and falls back to direct render
// if the viewport is not ready or panics.
func (m Model) safeActivityFeedView(maxW int) (out string) {
	defer func() {
		if recover() != nil {
			out = m.renderFeedContent(maxW)
		}
	}()
	out = m.ActivityFeed.View()
	if strings.TrimSpace(out) == "" {
		out = m.renderFeedContent(maxW)
	}
	return out
}

// View renders the TUI.
func (m Model) View() string {
	if m.Width == 0 || m.Height == 0 {
		return m.renderMinimalView()
	}
	if m.OperatorInputActive {
		return m.renderOperatorInputView()
	}

	phase := m.phase()
	switch phase {
	case debate.PhaseAPIKeySetup, debate.PhaseTopicInput:
		return m.renderInputView()
	case debate.PhaseError:
		return m.renderErrorView()
	case debate.PhaseAskUser:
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
	b.WriteString(dimStyle.Render("  " + m.state().StatusLine))
	b.WriteString("\n")
	return b.String()
}

// renderBanner renders the double-border banner with title and tagline.
func renderBanner(width int) string {
	narrow := width < 80

	if narrow {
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
	agents := m.agents()
	if agents == nil {
		return sectionLabelStyle.Render("MODELS") + "\n" + dimStyle.Render(" (unavailable)")
	}
	order := agents.SpeakingOrderForRound(0)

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

// renderSessionList renders the recent sessions section for the landing page.
func (m Model) renderSessionList(width int) string {
	if len(m.recentSessions) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString(sectionLabelStyle.Render("RECENT SESSIONS"))
	b.WriteString("\n")
	ruleW := 30
	if ruleW > width-4 {
		ruleW = width - 4
	}
	b.WriteString(dimStyle.Render(strings.Repeat("\u2500", ruleW)))
	b.WriteString("\n")

	topicMax := 50
	if width < 80 {
		topicMax = 30
	}

	for i, s := range m.recentSessions {
		cursor := "  "
		if m.sessionBrowsing && i == m.sessionCursor {
			cursor = sessionActiveStyle.Render("> ")
		}

		topic := s.Topic
		topicRunes := []rune(topic)
		if len(topicRunes) > topicMax {
			topic = string(topicRunes[:topicMax-1]) + "\u2026"
		}

		date := s.CreatedAt.Local().Format("Jan _2")

		var statusBadge string
		switch s.Status {
		case "in_progress":
			statusBadge = sessionStatusInProgress.Render("\u25cf running")
		case "complete":
			statusBadge = sessionStatusComplete.Render("\u2713 done")
		case "error":
			statusBadge = sessionStatusError.Render("\u2717 error")
		default:
			statusBadge = dimStyle.Render(s.Status)
		}

		if m.sessionBrowsing && i == m.sessionCursor {
			b.WriteString(cursor + sessionActiveStyle.Render(topic) + "  " + dimStyle.Render(date) + "  " + statusBadge)
		} else {
			b.WriteString(cursor + topic + "  " + dimStyle.Render(date) + "  " + statusBadge)
		}

		// Action hint on selected row
		if m.sessionBrowsing && i == m.sessionCursor {
			hint := "Reuse topic"
			if s.Status == "in_progress" {
				hint = "Resume"
			}
			b.WriteString("  " + dimStyle.Render("["+hint+"]"))
		}
		b.WriteString("\n")
	}

	return b.String()
}

// renderInputView renders a clean, centered prompt for API key or topic input.
func (m Model) renderInputView() string {
	var content strings.Builder
	phase := m.phase()

	switch phase {
	case debate.PhaseAPIKeySetup:
		content.WriteString(renderBanner(m.Width))
		content.WriteString("\n\n")
		if m.APIKeyInput != nil {
			content.WriteString(dimStyle.Render("OpenRouter API key not found."))
			content.WriteString("\n\n")
			content.WriteString(m.APIKeyInput.View())
			content.WriteString("\n\n")
			content.WriteString(dimStyle.Render("Press Enter to save to Keychain. ctrl+c to quit."))
		}

	case debate.PhaseTopicInput:
		content.WriteString(renderBanner(m.Width))
		content.WriteString("\n\n")

		if m.Preset != nil {
			content.WriteString(m.renderModelLineup(m.Width))
			content.WriteString("\n\n")
		}

		content.WriteString("\n")
		content.WriteString(dimStyle.Render("Enter your mission or topic for the debate:"))
		content.WriteString("\n\n")

		if m.TopicInput != nil {
			content.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)).Render("\u203a ") + m.TopicInput.View())
		}
		content.WriteString("\n\n")

		helpParts := []string{"Enter: start", "q/ctrl+c: quit"}
		if len(m.recentSessions) > 0 {
			helpParts = append(helpParts, "Tab: recent sessions")
		}
		content.WriteString(dimStyle.Render(strings.Join(helpParts, " \u00b7 ")))

		if sessionList := m.renderSessionList(m.Width); sessionList != "" {
			content.WriteString("\n\n")
			content.WriteString(sessionList)
		}
	}

	content.WriteString("\n")
	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, content.String())
}

// renderOperatorInputView renders a centered composer for operator-injected messages.
func (m Model) renderOperatorInputView() string {
	var content strings.Builder
	content.WriteString(renderBanner(m.Width))
	content.WriteString("\n\n")
	content.WriteString(sectionLabelStyle.Render("OPERATOR MESSAGE"))
	content.WriteString("\n")
	content.WriteString(dimStyle.Render("Inject guidance, constraints, or corrections into the room transcript."))
	content.WriteString("\n\n")
	if m.OperatorInput != nil {
		content.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)).Render("\u203a ") + m.OperatorInput.View())
	}
	content.WriteString("\n\n")
	content.WriteString(dimStyle.Render("Enter: send message · Esc: cancel"))
	content.WriteString("\n")
	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, content.String())
}

// renderErrorView renders a centered error message.
func (m Model) renderErrorView() string {
	errMsg := "unknown error"
	if e := m.state().Err; e != nil {
		errMsg = e.Error()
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
	state := m.state()
	phase := m.phase()

	elapsed := m.elapsed()
	totalCost := m.totalCost()
	header := renderHeader(-1, "ASK USER", totalCost, elapsed, ps.TotalW, m.CheapMode)

	if phase == debate.PhaseAskUser && m.AskUser != nil {
		statusText := "Answering operator question"

		if ps.BodyH < 15 {
			askView := m.AskUser.View()
			status := renderStatusBar(statusText, ps.TotalW)
			return header + "\n" + askView + "\n" + status
		}

		feedH := ps.BodyH * 2 / 5
		if feedH < 3 {
			feedH = 3
		}
		askH := ps.BodyH - feedH - 1
		if askH < 5 {
			askH = 5
			feedH = ps.BodyH - askH - 1
		}

		feedContent := m.renderFeedContent(ps.TotalW)
		feedLines := strings.Split(feedContent, "\n")
		if len(feedLines) > feedH {
			feedLines = feedLines[len(feedLines)-feedH:]
		}
		for len(feedLines) < feedH {
			feedLines = append(feedLines, "")
		}
		feedSection := strings.Join(feedLines, "\n")

		sep := " " + ruleStyle.Render(strings.Repeat("─", ps.TotalW-2))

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

	showStats := ps.TotalW >= 70
	var body string
	if showStats {
		discFeedW := ps.TotalW - statsWidth - 3
		statsContent := m.renderStatsContent(statsWidth)
		feedCol := renderColumn("DISCOVERY", m.safeActivityFeedView(discFeedW), discFeedW, ps.BodyH)
		statsCol := renderColumn("STATS", statsContent, statsWidth, ps.BodyH)
		body = joinColumns([][]string{feedCol, statsCol}, ps.BodyH)
	} else {
		feedCol := renderColumn("DISCOVERY", m.safeActivityFeedView(ps.TotalW), ps.TotalW, ps.BodyH)
		body = strings.Join(feedCol, "\n")
	}

	status := renderStatusBar(state.StatusLine, ps.TotalW)
	return header + "\n" + body + "\n" + status
}

// renderDashboardView renders the full 3-column dashboard.
func (m Model) renderDashboardView() string {
	ps := computeLayout(m.Width, m.Height)
	state := m.state()

	roundName := "CHAT ROOM"
	if state.Phase == debate.PhaseVoting {
		roundName = "VOTING"
	}
	if state.CurrentSpeaker != "" {
		roundName += " — " + state.CurrentSpeaker
	}
	elapsed := m.elapsed()
	totalCost := m.totalCost()
	header := renderHeader(-1, roundName, totalCost, elapsed, ps.TotalW, m.CheapMode)

	feedCol := renderColumn("ACTIVITY", m.safeActivityFeedView(ps.FeedW), ps.FeedW, ps.BodyH)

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

	statusText := state.StatusLine
	if m.phase() == debate.PhaseComplete {
		statusText = "Debate complete. Press q or ctrl+c to exit."
	}
	status := renderStatusBar(statusText, ps.TotalW)

	return header + "\n" + body + "\n" + status
}

// renderRosterContent renders the model roster column content.
func (m Model) renderRosterContent(maxW int) string {
	var b strings.Builder
	agents := m.agents()
	if agents == nil {
		return dimStyle.Render(" Model roster unavailable")
	}
	state := m.state()
	order := agents.SpeakingOrderForRound(0)

	for i, key := range order {
		if i > 0 {
			b.WriteString("\n")
		}

		nameStyle := lipgloss.NewStyle().Foreground(modelColor(key))
		status := m.modelStatus(key)
		indicator := modelStatusIndicator(status, m.SpinnerFrame)

		codename := ""
		if state.Anon != nil {
			codename = state.Anon.GetCodename(key)
		}

		cost := m.modelCost(key)

		b.WriteString(fmt.Sprintf(" %s %s", indicator, nameStyle.Render(key)))
		if m.CheapMode {
			if cl := config.CheapLabelForKey(key); cl != "" {
				b.WriteString(" " + dimStyle.Render("("+cl+")"))
			}
		}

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
	entries := m.activities()
	if len(entries) == 0 {
		return m.renderLogLines(maxW)
	}

	state := m.state()
	var b strings.Builder
	currentRound := -2

	for _, entry := range entries {
		if entry.IsSystem {
			b.WriteString(dimStyle.Render(" "+entry.Label) + "\n")
			if entry.Excerpt != "" {
				for _, excLine := range strings.Split(entry.Excerpt, "\n") {
					b.WriteString("    " + excerptStyle.Render(excLine) + "\n")
				}
			}
			continue
		}

		if entry.Round != currentRound {
			if currentRound >= 0 {
				b.WriteString("\n")
			}
			currentRound = entry.Round

			headerText := fmt.Sprintf(" TURN %d", entry.Round+1)
			b.WriteString(roundHeaderStyle.Render(headerText))
			b.WriteString("\n")
			ruleW := maxW / 3
			if ruleW < 10 {
				ruleW = 10
			}
			b.WriteString(" " + ruleStyle.Render(strings.Repeat("─", ruleW)) + "\n")
		}

		nameStyle := lipgloss.NewStyle().Foreground(modelColor(entry.ModelKey))
		name := nameStyle.Render(entry.ModelKey)
		if m.CheapMode {
			if cl := config.CheapLabelForKey(entry.ModelKey); cl != "" {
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
			full := m.agentTurnContent(entry.Round, entry.ModelKey)
			if strings.TrimSpace(full) == "" {
				full = entry.Excerpt
			}
			if strings.TrimSpace(full) != "" {
				excW := maxW - 6
				if excW < 10 {
					excW = 10
				}
				for _, para := range strings.Split(full, "\n") {
					wrapped := wordWrap(strings.TrimSpace(para), excW)
					for _, wl := range wrapped {
						if strings.TrimSpace(wl) == "" {
							b.WriteString("\n")
							continue
						}
						b.WriteString("    " + excerptStyle.Render(wl) + "\n")
					}
				}
			}
		case "calling":
			frame := spinnerFrames[m.SpinnerFrame%len(spinnerFrames)]
			spinner := lipgloss.NewStyle().Foreground(lipgloss.Color(colorAccent)).Render(frame)
			pos := ""
			if state.CurrentSpeaker != "" {
				pos = fmt.Sprintf("(%s)", state.CurrentSpeaker)
			}
			elapsed := ""
			if !m.ModelCallStart.IsZero() && m.Env != nil && m.Env.Clock != nil {
				d := m.Env.Clock.Now().Sub(m.ModelCallStart)
				elapsed = " " + dimStyle.Render(formatCallElapsed(d))
			}
			if entry.HasPreview {
				b.WriteString(fmt.Sprintf("  %s%s: %s thinking... %s%s\n", name, codePart, spinner, dimStyle.Render(pos), elapsed))
				previewLines := previewLines(entry.Excerpt, maxW-6, 3)
				for _, pl := range previewLines {
					b.WriteString("    " + previewStyle.Render(pl) + "\n")
				}
			} else {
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
	wrapW := maxW - 2
	if wrapW < 20 {
		wrapW = 20
	}
	for _, line := range m.state().LogLines {
		if len(line) <= wrapW {
			b.WriteString(" " + line + "\n")
		} else {
			wrapped := wordWrap(line, wrapW)
			for i, wl := range wrapped {
				if i == 0 {
					b.WriteString(" " + wl + "\n")
				} else {
					b.WriteString("   " + wl + "\n")
				}
			}
		}
	}
	return b.String()
}

// renderStatsContent renders the stats column content.
func (m Model) renderStatsContent(maxW int) string {
	var b strings.Builder
	state := m.state()

	promptTok := 0
	completionTok := 0
	if state.Cost != nil {
		promptTok = state.Cost.PromptTokens()
		completionTok = state.Cost.CompletionTokens()
	}

	b.WriteString(panelTitleStyle.Render("Tokens") + "\n")
	b.WriteString(dimStyle.Render(" In:  ") + fmt.Sprintf("%s\n", formatNumber(promptTok)))
	b.WriteString(dimStyle.Render(" Out: ") + fmt.Sprintf("%s\n", formatNumber(completionTok)))
	b.WriteString("\n")

	totalCost := m.totalCost()
	b.WriteString(panelTitleStyle.Render("Cost") + "\n")
	b.WriteString(dimStyle.Render(" Total: ") + costStyle.Render(fmt.Sprintf("$%.4f", totalCost)) + "\n")
	b.WriteString("\n")

	b.WriteString(panelTitleStyle.Render("Room") + "\n")
	b.WriteString(dimStyle.Render(" Turn: ") + fmt.Sprintf("%d\n", state.CurrentTurn+1))
	if state.CurrentSpeaker != "" {
		b.WriteString(dimStyle.Render(" Speaker: ") + state.CurrentSpeaker + "\n")
	}
	b.WriteString(dimStyle.Render(" Vote intents: ") + fmt.Sprintf("%d/6\n", len(state.VoteIntents)))
	if state.VotingStarted {
		b.WriteString(successStyle.Render(" Voting: started") + "\n")
	}
	if state.FinalOutcome != "" {
		b.WriteString(successStyle.Render(" Outcome: "+state.FinalOutcome) + "\n")
	}

	return b.String()
}

// modelStatus returns the current status of a model in the active round.
func (m Model) modelStatus(key string) string {
	phase := m.phase()
	state := m.state()
	if phase == debate.PhaseComplete {
		return "done"
	}
	if phase != debate.PhaseChatRoom && phase != debate.PhaseAskUser && phase != debate.PhaseVoting {
		return "waiting"
	}
	for i := len(state.Activities) - 1; i >= 0; i-- {
		a := state.Activities[i]
		if a.ModelKey != key || a.IsSystem {
			continue
		}
		if a.Status == "calling" {
			return "calling"
		}
		if a.Status == "done" {
			return "done"
		}
	}
	return "waiting"
}

// modelCost returns the accumulated cost for a single model.
func (m Model) modelCost(key string) float64 {
	cost := m.state().Cost
	if cost == nil {
		return 0
	}
	agents := m.agents()
	if agents == nil {
		return 0
	}
	return cost.ModelCost(key, agents.ModelID)
}

// totalCost returns the total debate cost.
func (m Model) totalCost() float64 {
	cost := m.state().Cost
	if cost != nil {
		return cost.TotalCost()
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

// agentTurnContent returns the latest full agent message for a turn/actor from transcript.
func (m Model) agentTurnContent(turn int, actor string) string {
	state := m.state()
	for i := len(state.Transcript) - 1; i >= 0; i-- {
		ev := state.Transcript[i]
		if ev.Turn != turn || ev.Role != debate.TranscriptRoleAgent {
			continue
		}
		if ev.Actor == actor {
			return ev.Content
		}
	}
	return ""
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
