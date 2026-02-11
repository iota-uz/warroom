package tui

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/debate"
	"github.com/iota-uz/warroom/internal/keychain"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/preset"
	"github.com/iota-uz/warroom/internal/prompts"
	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"
	openai "github.com/sashabaranov/go-openai"
)

const (
	phaseInit          = "init"
	phaseAPIKeySetup   = "api_key_setup"
	phaseTopicInput    = "topic_input"
	phaseResumeLoading = "resume_loading"
	phaseLoadingTopic  = "loading_topic"
	phaseDiscovery     = "discovery"
	phaseAskUser       = "ask_user"
	phaseSmokeTest     = "smoke_test"
	phaseRound         = "round"
	phaseRoundSummary  = "round_summary"
	phaseRoundAutoMod  = "round_automod"
	phaseComplete      = "complete"
	phaseError         = "error"

	maxDiscoveryTurns = 5
)

type Model struct {
	Phase      string
	Topic      string
	SessionDir string

	CurrentRound   int
	CurrentModelIx int
	RoundResults   map[int]map[string]string
	RoundSummaries map[int]string

	LogLines   []string
	StatusLine string
	Err        error

	Cost       *openrouter.CostTracker
	CostDetail *debate.CostTracker
	KB         *debate.KnowledgeBase
	Anon       *debate.Anonymizer
	Executor   *debate.Executor

	Env           *sim.Env
	API           openrouter.OpenRouterAPI
	SessionLoader session.SessionLoader
	Preset        *preset.Preset

	// Optional overrides for tests (when non-nil, used instead of default behavior).
	SystemPromptFunc func(modelKey string, round int) string
	RoundPromptFunc  func(modelKey string, round int) string

	NoDiscovery   bool
	TopicFilePath string
	ResumeSession string
	CheapMode     bool

	// APIKeyInput is used when Phase == phaseAPIKeySetup to collect the key.
	APIKeyInput *textinput.Model
	// TopicInput is used when Phase == phaseTopicInput to collect the mission/topic.
	TopicInput *textinput.Model

	// Discovery multi-turn state
	DiscoveryMessages  []openrouter.DiscoveryMessage // accumulated conversation
	DiscoveryTurns     int                           // counter, cap at maxDiscoveryTurns
	DiscoveryPending   []openai.ToolCall             // all tool calls from current step
	DiscoveryResults   map[string]string             // tool call ID → result (collected incrementally)
	DiscoveryAskToolID string                        // tool call ID for the active ask_user (if any)
	AskUser            *AskModel                     // active AskUserQuestion component

	// Dashboard view state
	Width        int             // terminal width (from WindowSizeMsg)
	Height       int             // terminal height (from WindowSizeMsg)
	ActivityFeed viewport.Model  // scrollable activity feed
	Activities   []ActivityEntry // structured feed entries for dashboard rendering
	StartTime    time.Time       // debate start time (for elapsed display)

	// Spinner state
	SpinnerFrame  int       // current frame index into spinnerFrames
	LiveTicks     bool      // true in production, false in sim (avoids infinite tick chains)
	ModelCallStart time.Time // when the current model call started (for elapsed display)

	// Tool progress channel (nil in sim mode)
	progressCh chan ToolProgressMsg

	// ShortRetried tracks model+round combos already retried for short responses.
	ShortRetried map[string]bool
}

func NewModel(opts ModelOpts) Model {
	if opts.CheapMode {
		config.ApplyCheapMode()
	}

	api := opts.API
	if api == nil {
		api = openrouter.NewLiveAPI()
	}

	env := sim.NewLiveEnv(api)

	// In replay mode, inject a dummy API key so Init skips phaseAPIKeySetup.
	if opts.SkipAPIKeyCheck {
		realGetenv := env.Getenv
		env.Getenv = func(key string) string {
			if key == "OPENROUTER_API_KEY" {
				return "replay-mode"
			}
			return realGetenv(key)
		}
	}

	cost := &openrouter.CostTracker{}
	costDetail := debate.NewCostTracker()
	kb := debate.NewKnowledgeBase()
	anon := debate.NewAnonymizer()
	exec := &debate.Executor{Caller: openrouter.LiveCaller{}, KB: kb, CostTracker: costDetail}
	p := preset.Get(opts.PresetID)
	if p == nil {
		p = preset.Get(preset.Strategy) // default
	}
	if p.ExtraDebateToolDefs != nil {
		exec.ExtraToolDefs = p.ExtraDebateToolDefs
		exec.ExtraToolHandler = p.ExtraDebateToolHandler
	}
	return Model{
		Phase:          phaseInit,
		RoundResults:   make(map[int]map[string]string),
		RoundSummaries: make(map[int]string),
		LogLines:       nil,
		StatusLine:     "Starting...",
		StartTime:      env.Clock.Now(),
		Cost:           cost,
		CostDetail:     costDetail,
		KB:             kb,
		Anon:           anon,
		Executor:       exec,
		Env:            env,
		API:            api,
		SessionLoader:  session.DefaultLoader{FS: env.FS, Getenv: env.Getenv, Getwd: env.Getwd},
		NoDiscovery:    opts.NoDiscovery,
		TopicFilePath:  opts.TopicFile,
		ResumeSession:  opts.ResumeSession,
		CheapMode:      opts.CheapMode,
		Topic:          opts.InitialTopic,
		LiveTicks:      true,
		ShortRetried:   make(map[string]bool),
		Preset:         p,
	}
}

type ModelOpts struct {
	NoDiscovery   bool
	TopicFile     string
	ResumeSession string
	CheapMode     bool
	PresetID      preset.PresetID

	// API overrides the default LiveAPI if non-nil (used for cassette replay/recording).
	API openrouter.OpenRouterAPI
	// SkipAPIKeyCheck bypasses the phaseAPIKeySetup check (replay mode).
	SkipAPIKeyCheck bool
	// InitialTopic pre-sets the topic directly, bypassing phaseTopicInput.
	InitialTopic string
}

// initMsg is sent by Init so initial setup runs in Update (mutations are applied).
type initMsg struct{}

func (m Model) Init() tea.Cmd {
	return func() tea.Msg { return initMsg{} }
}

func (m *Model) startPhase() tea.Cmd {
	switch m.Phase {
	case phaseInit:
		if m.ResumeSession != "" {
			m.Phase = phaseResumeLoading
			m.StatusLine = "Loading session to resume..."
			return LoadResumeCmd(m.ResumeSession, m.SessionLoader)
		}
		if m.TopicFilePath != "" {
			m.Phase = phaseLoadingTopic
			m.StatusLine = "Loading topic from file..."
			return loadTopicFileCmd(m.TopicFilePath, m.Env.FS)
		}
		// InitialTopic set (e.g. cassette replay): use it directly.
		if m.Topic != "" {
			m.log("Topic: " + trunc(m.Topic, 80))
			if m.NoDiscovery {
				if err := m.ensureSessionDir(); err != nil {
					m.Phase = phaseError
					m.Err = err
					return nil
				}
				m.Phase = phaseSmokeTest
				m.StatusLine = "Running smoke test..."
				return m.smokeTestCmd()
			}
			m.Phase = phaseDiscovery
			m.StatusLine = "Opus interviewing..."
			return m.discoveryStartCmd(m.Topic)
		}
		// No topic from file, resume, or initial: ask in TUI
		ti := textinput.New()
		ti.Placeholder = "e.g. Should we adopt microservices or a monolith?"
		inputW := 80
		if m.Width > 20 {
			inputW = m.Width - 10
		}
		if inputW > 120 {
			inputW = 120
		}
		if inputW < 40 {
			inputW = 40
		}
		ti.Width = inputW
		m.TopicInput = &ti
		m.Phase = phaseTopicInput
		m.StatusLine = "Enter your mission or topic for the debate:"
		return ti.Focus()
	case phaseSmokeTest:
		return m.smokeTestCmd()
	case phaseRound:
		return m.runCurrentModelCmd()
	default:
		return nil
	}
}

func (m *Model) sessionDir() session.Dir {
	return session.Dir{Root: m.SessionDir, FS: m.Env.FS, Clock: m.Env.Clock}
}

func (m *Model) finalizeRoundAndAdvance() tea.Cmd {
	sd := m.sessionDir()
	topic := m.Topic
	if topic == "" {
		topic = "(default)"
	}
	if err := sd.WriteRound(m.CurrentRound, m.Preset.RoundNames[m.CurrentRound], topic, m.RoundResults[m.CurrentRound], m.Preset.SpeakingOrderByRound); err != nil {
		m.Phase = phaseError
		m.Err = err
		m.log("Write round: " + err.Error())
		return nil
	}
	m.log(fmt.Sprintf("Round %d complete.", m.CurrentRound))
	if m.CurrentRound >= 5 {
		r4 := m.RoundResults[4]
		// Clean garbage synthesis outputs in R4
		for name, resp := range r4 {
			if debate.IsSynthesisGarbage(resp) {
				m.log(fmt.Sprintf("SYNTHESIS GARBAGE: %s R4 output replaced with placeholder", name))
				r4[name] = fmt.Sprintf("[SYNTHESIS FAILED — %s produced malformed output. See debug logs for details.]", strings.ToUpper(name))
			}
		}
		r5 := m.RoundResults[5]
		yes, no, details := session.VoteTally(r5)
		posLabel, negLabel := "YES", "NO"
		if m.Preset.ID == preset.Polymarket {
			posLabel, negLabel = "BET", "PASS"
		}
		voteLines := []string{
			fmt.Sprintf("**%s weight: %.0f** | **%s weight: %.0f**", posLabel, yes, negLabel, no),
		}
		if yes+no > 0 {
			voteLines = append(voteLines, fmt.Sprintf("**Approval: %.1f%%**", yes/(yes+no)*100))
		}
		voteLines = append(voteLines, "### Vote Details:")
		voteLines = append(voteLines, details...)
		totalCost := m.Cost.TotalCost()
		if m.CostDetail != nil {
			totalCost = m.CostDetail.TotalCost()
		}
		if err := sd.WriteVerdict(m.Topic, m.Anon.GetMappingText(), r4, r5, totalCost, voteLines, m.Preset.VerdictTitle, m.Preset.VerdictSynthesisLabel, m.Preset.VerdictVoteLabel); err != nil {
			m.Phase = phaseError
			m.Err = err
			m.log("Write verdict: " + err.Error())
			return nil
		}
		if m.CostDetail != nil {
			if err := sd.WriteCostReport(m.CostDetail.GenerateReport()); err != nil {
				m.Phase = phaseError
				m.Err = err
				m.log("Write cost report: " + err.Error())
				return nil
			}
		}
		if m.KB != nil {
			kbJSON, _ := m.KB.ToJSON()
			if err := sd.WriteKnowledgeBase(kbJSON); err != nil {
				m.Phase = phaseError
				m.Err = err
				m.log("Write knowledge base: " + err.Error())
				return nil
			}
		}
		m.Phase = phaseComplete
		m.StatusLine = "Debate complete."
		m.log(fmt.Sprintf("Total cost: $%.4f", totalCost))
		return nil
	}
	m.Phase = phaseRoundSummary
	m.StatusLine = fmt.Sprintf("Generating round %d summary...", m.CurrentRound)
	return RoundSummaryCmd(m.API, m.CurrentRound, m.RoundResults[m.CurrentRound], m.Topic, m.Preset.SpeakingOrderByRound, m.Preset.SummarySystem)
}

func (m *Model) log(s string) {
	m.LogLines = append(m.LogLines, s)
	// Sync viewport when there are no structured activities (discovery/early phases).
	if len(m.Activities) == 0 {
		m.syncViewport()
	}
}

// addActivity appends a structured activity entry for the dashboard feed.
func (m *Model) addActivity(entry ActivityEntry) {
	m.Activities = append(m.Activities, entry)
	m.syncViewport()
}

// syncViewport updates the viewport content and auto-scrolls to bottom.
func (m *Model) syncViewport() {
	content := m.renderFeedContent(m.ActivityFeed.Width)
	if content == "" {
		content = m.renderLogLines(m.ActivityFeed.Width)
	}
	atBottom := m.ActivityFeed.AtBottom()
	m.ActivityFeed.SetContent(content)
	if atBottom || m.ActivityFeed.TotalLineCount() <= m.ActivityFeed.Height {
		m.ActivityFeed.GotoBottom()
	}
}

// addSystemActivity appends a system-level activity entry (summary, automod, etc.).
func (m *Model) addSystemActivity(label string) {
	m.addActivity(ActivityEntry{IsSystem: true, Label: label})
}

// addSystemActivityWithExcerpt appends a system entry with a preview excerpt.
func (m *Model) addSystemActivityWithExcerpt(label, excerpt string) {
	m.addActivity(ActivityEntry{IsSystem: true, Label: label, Excerpt: excerpt})
}

// addModelActivity appends a model response activity entry.
// If the last entry is a "calling" entry for the same model+round, it is replaced.
func (m *Model) addModelActivity(round int, modelKey, content, status string) {
	codename := ""
	if m.Anon != nil {
		codename = m.Anon.GetCodename(modelKey)
	}
	roundName := m.Preset.RoundNames[round]
	excerpt := firstNLines(content, 3, 120)
	entry := ActivityEntry{
		Round:     round,
		ModelKey:  modelKey,
		Codename:  codename,
		RoundName: roundName,
		CharCount: len(content),
		Excerpt:   excerpt,
		Status:    status,
	}
	// Replace existing "calling" entry for same model+round.
	if n := len(m.Activities); n > 0 {
		last := &m.Activities[n-1]
		if last.ModelKey == modelKey && last.Round == round && last.Status == "calling" {
			*last = entry
			m.syncViewport()
			return
		}
	}
	m.addActivity(entry)
}

// elapsed returns how long the debate has been running.
func (m Model) elapsed() time.Duration {
	if m.Env == nil || m.Env.Clock == nil || m.StartTime.IsZero() {
		return 0
	}
	now := m.Env.Clock.Now()
	if now.Before(m.StartTime) {
		return 0
	}
	return now.Sub(m.StartTime)
}

// firstLine extracts the first non-empty line from s, truncated to maxLen.
func firstLine(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if maxLen <= 0 {
		return ""
	}
	if maxLen <= 3 {
		if len(s) > maxLen {
			return strings.Repeat(".", maxLen)
		}
		return s
	}
	if len(s) > maxLen {
		s = s[:maxLen-3] + "..."
	}
	return s
}

// firstNLines extracts the first n non-empty lines from s, each truncated to maxLen.
// Lines are joined with newlines.
func firstNLines(s string, n, maxLen int) string {
	s = strings.TrimSpace(s)
	if s == "" || n <= 0 {
		return ""
	}
	raw := strings.Split(s, "\n")
	var lines []string
	for _, line := range raw {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) > maxLen {
			line = line[:maxLen-3] + "..."
		}
		lines = append(lines, line)
		if len(lines) >= n {
			break
		}
	}
	return strings.Join(lines, "\n")
}

func maskKey(k string) string {
	if len(k) <= 12 {
		return "***"
	}
	return k[:8] + "..." + k[len(k)-4:]
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func modelKeys() []string {
	keys := make([]string, 0, len(config.Models))
	for k := range config.Models {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// discoveryTools returns the base discovery tools plus any preset-specific extras.
func (m *Model) discoveryTools() []openai.Tool {
	tools := openrouter.DiscoveryTools
	if m.Preset != nil && m.Preset.ExtraDiscoveryToolDefs != nil {
		combined := make([]openai.Tool, len(tools), len(tools)+len(m.Preset.ExtraDiscoveryToolDefs))
		copy(combined, tools)
		tools = append(combined, m.Preset.ExtraDiscoveryToolDefs...)
	}
	return tools
}

func (m *Model) discoveryStartCmd(seedTopic string) tea.Cmd {
	userContent := "What's the mission? Tell me what you want to debate."
	if seedTopic != "" {
		userContent = seedTopic
	}
	sys := m.discoverySystemPrompt()
	firstMsg := prompts.BuildDiscoveryFirstMessage(userContent)
	m.DiscoveryMessages = openrouter.NewDiscoveryMessages(sys, firstMsg)
	m.DiscoveryTurns = 0
	return DiscoveryStepCmd(m.API, m.DiscoveryMessages, m.discoveryTools(), 2000)
}

// finishDiscovery processes implicit termination (no tool calls).
// If update_topic was already called, m.Topic is set — use it.
// Otherwise fall back to the raw text content.
func (m *Model) finishDiscovery(content string) tea.Cmd {
	if m.Topic == "" {
		m.Topic = strings.TrimSpace(content)
	}
	m.log("Brief locked. Starting debate.")
	if err := m.ensureSessionDir(); err != nil {
		m.Phase = phaseError
		m.Err = err
		return nil
	}
	m.Phase = phaseSmokeTest
	m.StatusLine = "Running smoke test..."
	return m.smokeTestCmd()
}

// dispatchDiscoveryTools iterates over DiscoveryPending and dispatches each tool.
// Sync tools get their result stored immediately. Async tools (ask_user) start
// a TUI sub-component; their result arrives later via a message.
// Returns a tea.Cmd for the first async tool encountered (or nil if all sync).
func (m *Model) dispatchDiscoveryTools() tea.Cmd {
	var asyncCmd tea.Cmd
	for _, tc := range m.DiscoveryPending {
		switch tc.Function.Name {
		case "ask_user":
			askInput, err := parseAskInput(tc.Function.Arguments)
			if err != nil {
				m.log("Failed to parse ask_user: " + err.Error())
				m.DiscoveryResults[tc.ID] = "Error parsing ask_user arguments: " + err.Error()
				continue
			}
			askModel := NewAskModel(askInput)
			m.AskUser = &askModel
			m.DiscoveryAskToolID = tc.ID
			m.Phase = phaseAskUser
			m.StatusLine = "Opus has questions for you..."
			m.log(fmt.Sprintf("Opus asked %d question(s) (turn %d/%d)", len(askInput.Questions), m.DiscoveryTurns+1, maxDiscoveryTurns))
			asyncCmd = m.AskUser.Init()
		case "update_topic":
			m.DiscoveryResults[tc.ID] = m.executeUpdateTopic(tc.Function.Arguments)
		default:
			if m.Preset != nil && m.Preset.ExtraDiscoveryToolHandler != nil {
				result, err := m.Preset.ExtraDiscoveryToolHandler(tc.Function.Name, json.RawMessage(tc.Function.Arguments))
				if err != nil {
					m.DiscoveryResults[tc.ID] = "Error: " + err.Error()
				} else {
					m.DiscoveryResults[tc.ID] = result
				}
			} else {
				m.DiscoveryResults[tc.ID] = "Tool not supported during discovery: " + tc.Function.Name
			}
		}
	}
	return asyncCmd
}

// executeUpdateTopic applies an update_topic tool call to m.Topic.
// Returns the tool result string for the LLM.
func (m *Model) executeUpdateTopic(argsJSON string) string {
	var args struct {
		OldText string `json:"old_text"`
		NewText string `json:"new_text"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return "Error parsing update_topic arguments: " + err.Error()
	}
	if args.OldText == "" {
		// Full overwrite
		m.Topic = args.NewText
		m.log("Topic set (" + fmt.Sprintf("%d", len(args.NewText)) + " chars)")
		return "Topic updated successfully."
	}
	// Find-and-replace
	if !strings.Contains(m.Topic, args.OldText) {
		return "old_text not found in current brief. Current brief:\n\n" + m.Topic
	}
	m.Topic = strings.Replace(m.Topic, args.OldText, args.NewText, 1)
	m.log("Topic edited (" + fmt.Sprintf("%d", len(m.Topic)) + " chars)")
	return "Topic updated successfully."
}

// allDiscoveryResultsReady returns true when every pending tool call has a result.
func (m *Model) allDiscoveryResultsReady() bool {
	for _, tc := range m.DiscoveryPending {
		if _, ok := m.DiscoveryResults[tc.ID]; !ok {
			return false
		}
	}
	return true
}

// continueDiscoveryLoop appends all tool results to the conversation,
// cleans up pending state, increments the turn counter, and either
// continues the loop or forces finalization if the turn cap is reached.
func (m *Model) continueDiscoveryLoop() tea.Cmd {
	m.DiscoveryMessages = openrouter.AppendToolResult(
		m.DiscoveryMessages,
		"", // assistant content alongside tool calls (usually empty)
		m.DiscoveryPending,
		m.DiscoveryResults,
	)

	m.DiscoveryPending = nil
	m.DiscoveryResults = nil
	m.DiscoveryTurns++

	if m.DiscoveryTurns >= maxDiscoveryTurns {
		m.log("Discovery turn cap reached. Finalizing brief...")
		m.DiscoveryMessages = append(m.DiscoveryMessages, openrouter.DiscoveryMessage{
			Role:    "user",
			Content: "You've gathered enough information. Call update_topic now with the final debate brief, then stop.",
		})
		m.Phase = phaseDiscovery
		m.StatusLine = "Opus finalizing brief..."
		return DiscoveryStepCmd(m.API, m.DiscoveryMessages, nil, 3000)
	}

	m.Phase = phaseDiscovery
	m.StatusLine = "Opus thinking..."
	return DiscoveryStepCmd(m.API, m.DiscoveryMessages, m.discoveryTools(), 2000)
}

func (m *Model) smokeTestCmd() tea.Cmd {
	// Simple smoke: call one model (e.g. opus) with one message
	msgs := []openrouter.Message{{Role: "user", Content: "Reply with exactly: OK"}}
	return APICallCmd(m.API, "opus", msgs, 10)
}

func (m *Model) runCurrentModelCmd() tea.Cmd {
	order := m.Preset.SpeakingOrderByRound[m.CurrentRound]
	if m.CurrentModelIx >= len(order) {
		return nil
	}
	modelKey := order[m.CurrentModelIx]
	m.addModelActivity(m.CurrentRound, modelKey, "", "calling")
	m.ModelCallStart = m.Env.Clock.Now()
	m.StatusLine = fmt.Sprintf("Round %d — %s — %s (%d/%d)",
		m.CurrentRound, m.Preset.RoundNames[m.CurrentRound],
		modelKey, m.CurrentModelIx+1, len(order))

	var sys, user string
	if m.SystemPromptFunc != nil {
		sys = m.SystemPromptFunc(modelKey, m.CurrentRound)
	} else {
		sys = m.systemPrompt(modelKey, m.CurrentRound)
	}
	if m.RoundPromptFunc != nil {
		user = m.RoundPromptFunc(modelKey, m.CurrentRound)
	} else {
		user = m.roundPrompt(modelKey, m.CurrentRound)
	}

	// Context safety truncation for DeepSeek/Kimi (prevent 400K+ token prompts)
	if debate.NeedsContextSafety(modelKey) {
		totalLen := len(sys) + len(user)
		if totalLen > debate.MaxContextChars {
			maxUser := debate.MaxContextChars - len(sys)
			if maxUser < 1000 {
				maxUser = 1000
			}
			user = debate.TruncateContext(user, maxUser)
			m.log(fmt.Sprintf("Context safety: %s truncated from %d to %d chars", modelKey, totalLen, len(sys)+len(user)))
		}
	}

	msgs := []openrouter.Message{
		{Role: "system", Content: sys},
		{Role: "user", Content: user},
	}
	maxTok := 16000
	if m.CurrentRound == 5 {
		maxTok = 4000
	}

	// Collect Cmds to batch: API call + optional spinner tick + optional progress listener.
	var cmds []tea.Cmd

	// Rounds 0-4: use tools (warroom_search, calculate, warroom_recall)
	if m.Executor != nil && m.CurrentRound >= 0 && m.CurrentRound <= 4 {
		var progressCh chan ToolProgressMsg
		if m.LiveTicks {
			progressCh = make(chan ToolProgressMsg, 4)
			m.progressCh = progressCh
			cmds = append(cmds, listenForProgress(progressCh))
		}
		cmds = append(cmds, CallWithToolsCmd(m.API, modelKey, msgs, maxTok, m.CurrentRound, m.Executor, m.CostDetail, m.RoundResults, progressCh))
	} else {
		m.progressCh = nil
		cmds = append(cmds, APICallCmd(m.API, modelKey, msgs, maxTok))
	}

	if m.LiveTicks {
		cmds = append(cmds, spinnerTickCmd())
	}

	return tea.Batch(cmds...)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height
		ps := computeLayout(m.Width, m.Height)
		// Resize viewport to fit column body (minus title line).
		vpH := ps.BodyH - 1 // -1 for title
		if vpH < 1 {
			vpH = 1
		}
		m.ActivityFeed.Width = ps.FeedW
		m.ActivityFeed.Height = vpH
		m.syncViewport()
		return m, nil

	case SpinnerTickMsg:
		m.SpinnerFrame++
		m.syncViewport()
		// Keep ticking only while a model is actively calling.
		if m.Phase == phaseRound && m.LiveTicks {
			return m, spinnerTickCmd()
		}
		return m, nil

	case ToolProgressMsg:
		// Update the last "calling" activity entry to show the tool name.
		if n := len(m.Activities); n > 0 {
			last := &m.Activities[n-1]
			if last.ModelKey == msg.ModelKey && last.Status == "calling" {
				last.Excerpt = msg.ToolName
				m.syncViewport()
			}
		}
		// Keep listening for more progress.
		if m.progressCh != nil {
			return m, listenForProgress(m.progressCh)
		}
		return m, nil

	case initMsg:
		// Some tests/simulations construct Model directly (not via NewModel).
		// Ensure StartTime is initialized so elapsed display is stable/deterministic.
		if m.StartTime.IsZero() && m.Env != nil && m.Env.Clock != nil {
			m.StartTime = m.Env.Clock.Now()
		}
		if config.APIKey(m.Env.Getenv) == "" {
			ti := textinput.New()
			ti.Placeholder = "Paste your OpenRouter API key (stored in Keychain)"
			ti.EchoMode = textinput.EchoPassword
			ti.EchoCharacter = '•'
			ti.Width = 50
			m.APIKeyInput = &ti
			m.Phase = phaseAPIKeySetup
			m.StatusLine = "OpenRouter API key not set. Enter key below (stored in macOS Keychain):"
			return m, ti.Focus()
		}
		m.log("Key: " + maskKey(config.APIKey(m.Env.Getenv)))
		m.log("Models: " + strings.Join(modelKeys(), ", "))
		m.log("Moderator: " + config.ModeratorModel)
		return m, m.startPhase()

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if msg.String() == "q" && m.Phase != phaseAskUser && m.Phase != phaseAPIKeySetup && m.Phase != phaseTopicInput {
			return m, tea.Quit
		}
		if m.Phase == phaseComplete {
			return m, tea.Quit
		}
		// Delegate to AskModel during phaseAskUser
		if m.Phase == phaseAskUser && m.AskUser != nil {
			updated, cmd := m.AskUser.Update(msg)
			m.AskUser = &updated
			return m, cmd
		}
		if m.Phase == phaseAPIKeySetup && m.APIKeyInput != nil {
			switch msg.String() {
			case "enter":
				key := strings.TrimSpace(m.APIKeyInput.Value())
				if key == "" {
					m.StatusLine = "Key cannot be empty. Enter your OpenRouter API key:"
					return m, nil
				}
				if err := keychain.StoreOpenRouterAPIKey(key); err != nil {
					m.Phase = phaseError
					m.Err = fmt.Errorf("store key: %w", err)
					m.APIKeyInput = nil
					return m, nil
				}
				m.log("API key stored in Keychain.")
				m.APIKeyInput = nil
				m.Phase = phaseInit
				m.StatusLine = "Starting..."
				m.log("Key: " + maskKey(config.APIKey(m.Env.Getenv)))
				m.log("Models: " + strings.Join(modelKeys(), ", "))
				m.log("Moderator: " + config.ModeratorModel)
				return m, m.startPhase()
			}
			var cmd tea.Cmd
			*m.APIKeyInput, cmd = m.APIKeyInput.Update(msg)
			return m, cmd
		}
		if m.Phase == phaseTopicInput && m.TopicInput != nil {
			switch msg.String() {
			case "enter":
				m.Topic = strings.TrimSpace(m.TopicInput.Value())
				if m.Topic == "" {
					m.StatusLine = "Topic cannot be empty. Enter your mission or topic:"
					return m, nil
				}
				m.TopicInput = nil
				m.log("Topic: " + trunc(m.Topic, 80))
				if m.NoDiscovery {
					if err := m.ensureSessionDir(); err != nil {
						m.Phase = phaseError
						m.Err = err
						return m, nil
					}
					m.Phase = phaseSmokeTest
					m.StatusLine = "Running smoke test..."
					return m, m.smokeTestCmd()
				}
				m.Phase = phaseDiscovery
				m.StatusLine = "Opus interviewing..."
				return m, m.discoveryStartCmd(m.Topic)
			}
			var cmd tea.Cmd
			*m.TopicInput, cmd = m.TopicInput.Update(msg)
			return m, cmd
		}
		// Delegate scroll keys to viewport in dashboard phases.
		switch msg.String() {
		case "up", "down", "pgup", "pgdown":
			var cmd tea.Cmd
			m.ActivityFeed, cmd = m.ActivityFeed.Update(msg)
			return m, cmd
		}

	case SessionLoadedMsg:
		if msg.Err != nil {
			m.Phase = phaseError
			m.Err = msg.Err
			m.log("Resume load: " + msg.Err.Error())
			return m, nil
		}
		m.SessionDir = msg.SessionDir
		m.Topic = msg.Topic
		// Load preset from session dir (defaults to "strategy" for old sessions)
		resumedPresetID := session.ReadPreset(msg.SessionDir, m.Env.FS)
		if p := preset.Get(preset.PresetID(resumedPresetID)); p != nil {
			m.Preset = p
		}
		if len(msg.MasterMap) > 0 {
			m.Anon.MasterMap = msg.MasterMap
			m.Anon.ReverseMap = msg.ReverseMap
		}
		m.RoundResults = msg.History
		m.RoundSummaries = msg.Summaries
		m.CurrentRound = msg.ResumeRound
		m.log("Resumed session: " + m.SessionDir)
		if msg.ResumeRound >= 6 {
			m.Phase = phaseComplete
			m.StatusLine = "Session already complete."
			return m, nil
		}
		existingResults := m.RoundResults[m.CurrentRound]
		if existingResults == nil {
			m.RoundResults[m.CurrentRound] = make(map[string]string)
			m.CurrentModelIx = 0
		} else {
			m.CurrentModelIx = len(existingResults)
		}
		m.Phase = phaseRound
		m.StatusLine = fmt.Sprintf("Round %d — %s (resumed)", m.CurrentRound, m.Preset.RoundNames[m.CurrentRound])
		return m, m.runCurrentModelCmd()

	case TopicLoadedMsg:
		if msg.Err != nil {
			m.Phase = phaseError
			m.Err = msg.Err
			m.log("Load topic file: " + msg.Err.Error())
			return m, nil
		}
		m.Topic = msg.Topic
		m.log("Topic loaded from file: " + trunc(m.Topic, 80))
		if m.NoDiscovery {
			if err := m.ensureSessionDir(); err != nil {
				m.Phase = phaseError
				m.Err = err
				return m, nil
			}
			m.Phase = phaseSmokeTest
			m.StatusLine = "Running smoke test..."
			return m, m.smokeTestCmd()
		}
		m.Phase = phaseDiscovery
		m.StatusLine = "Opus interviewing..."
		return m, m.discoveryStartCmd(m.Topic)

	case DiscoveryStepResult:
		if msg.Err != nil {
			m.Phase = phaseError
			m.Err = msg.Err
			m.log("Discovery error: " + msg.Err.Error())
			return m, nil
		}
		m.Cost.Record(msg.Prompt, msg.Complete)
		if m.CostDetail != nil {
			m.CostDetail.Record(0, "opus", msg.Prompt, msg.Complete)
		}

		if len(msg.ToolCalls) > 0 {
			m.DiscoveryPending = msg.ToolCalls
			m.DiscoveryResults = make(map[string]string)
			cmd := m.dispatchDiscoveryTools()
			if m.allDiscoveryResultsReady() {
				return m, m.continueDiscoveryLoop()
			}
			return m, cmd
		}

		// No tool calls — implicit termination
		return m, m.finishDiscovery(msg.Content)

	case AskUserDoneMsg:
		if msg.Output.Cancelled {
			m.log("Discovery cancelled by user.")
			m.AskUser = nil
			m.DiscoveryPending = nil
			m.DiscoveryResults = nil
			m.DiscoveryAskToolID = ""
			m.Phase = phaseDiscovery
			m.StatusLine = "Discovery cancelled. Using topic as-is."
			if m.Topic == "" {
				m.Topic = prompts.DefaultTopic
			}
			m.log("Brief locked (fallback). Starting debate.")
			if err := m.ensureSessionDir(); err != nil {
				m.Phase = phaseError
				m.Err = err
				return m, nil
			}
			m.Phase = phaseSmokeTest
			m.StatusLine = "Running smoke test..."
			return m, m.smokeTestCmd()
		}

		// Store result for the ask_user tool call
		answerText := FormatAnswers(m.AskUser.Input(), msg.Output)
		m.log("User answered: " + trunc(answerText, 80))
		m.DiscoveryResults[m.DiscoveryAskToolID] = answerText
		m.AskUser = nil
		m.DiscoveryAskToolID = ""

		if m.allDiscoveryResultsReady() {
			return m, m.continueDiscoveryLoop()
		}
		// Still waiting for other async tools (future extension)
		return m, nil

	case APICallResult:
		if msg.Err != nil {
			// In debate rounds, tolerate per-model failures and keep progressing.
			if m.Phase == phaseRound {
				order := m.Preset.SpeakingOrderByRound[m.CurrentRound]
				modelKey := msg.ModelKey
				if modelKey == "" && m.CurrentModelIx < len(order) {
					modelKey = order[m.CurrentModelIx]
				}
				if modelKey == "" {
					m.Phase = phaseError
					m.Err = msg.Err
					m.log("API error (missing model key): " + msg.Err.Error())
					return m, nil
				}
				placeholder := "[MODEL ERROR] " + msg.Err.Error()
				m.log("API error (continuing): " + modelKey + ": " + msg.Err.Error())
				m.addModelActivity(m.CurrentRound, modelKey, msg.Err.Error(), "error")
				m.RoundResults[m.CurrentRound][modelKey] = placeholder
				// Write per-model output (placeholder)
				sd := m.sessionDir()
				if err := sd.WriteRoundModel(m.CurrentRound, modelKey, placeholder, ""); err != nil {
					m.Phase = phaseError
					m.Err = err
					m.log("Write round model: " + err.Error())
					return m, nil
				}
				// Debug log
				m.appendDebugLog(m.CurrentRound, modelKey, placeholder, msg.Prompt, msg.Complete, "error")
				m.CurrentModelIx++
				if m.CurrentModelIx >= len(order) {
					return m, m.finalizeRoundAndAdvance()
				}
				m.StatusLine = fmt.Sprintf("Round %d — %s", m.CurrentRound, order[m.CurrentModelIx])
				return m, m.runCurrentModelCmd()
			}

			// Other phases: treat API errors as fatal.
			m.Phase = phaseError
			m.Err = msg.Err
			m.log("API error: " + msg.Err.Error())
			return m, nil
		}
		m.Cost.Record(msg.Prompt, msg.Complete)
		if m.CostDetail != nil && m.Phase == phaseRound {
			m.CostDetail.Record(m.CurrentRound, msg.ModelKey, msg.Prompt, msg.Complete)
		}

		// ── Sanitize + validate response for debate rounds ──
		content := msg.Content
		reasoning := msg.Reasoning
		if m.Phase == phaseRound {
			content = debate.SanitizeResponse(content)

			// Detect tool-call garbage (GPT failure mode)
			if debate.IsToolCallGarbage(content) {
				order := m.Preset.SpeakingOrderByRound[m.CurrentRound]
				modelKey := order[m.CurrentModelIx]
				m.log(fmt.Sprintf("GARBAGE DETECTED: %s (%d chars), retrying without tools...", modelKey, len(content)))
				m.addModelActivity(m.CurrentRound, modelKey, "retrying (garbage detected)", "calling")
				m.appendDebugLog(m.CurrentRound, modelKey, content, msg.Prompt, msg.Complete, "garbage_retry")
				return m, m.retryWithoutToolsCmd(modelKey)
			}

			// Retry short responses once for reasoning models (DeepSeek etc.)
			// that can exhaust tokens on chain-of-thought.
			// R5 (final vote) uses structured JSON and is expected to be shorter.
			order := m.Preset.SpeakingOrderByRound[m.CurrentRound]
			modelKey := order[m.CurrentModelIx]
			if m.CurrentRound < 5 && len(strings.TrimSpace(content)) < debate.MinRetryChars && debate.ReasoningModels[modelKey] {
				retryKey := fmt.Sprintf("%d:%s", m.CurrentRound, modelKey)
				if !m.ShortRetried[retryKey] {
					if m.ShortRetried == nil {
						m.ShortRetried = make(map[string]bool)
					}
					m.ShortRetried[retryKey] = true
					m.log(fmt.Sprintf("SHORT RESPONSE: %s (%d chars), retrying...", modelKey, len(strings.TrimSpace(content))))
					m.addModelActivity(m.CurrentRound, modelKey, "retrying (short response)", "calling")
					m.appendDebugLog(m.CurrentRound, modelKey, content, msg.Prompt, msg.Complete, "short_retry")
					return m, m.retryWithoutToolsCmd(modelKey)
				}
				m.log(fmt.Sprintf("SHORT RESPONSE (accepted): %s (%d chars)", modelKey, len(strings.TrimSpace(content))))
			}
		}

		m.log(fmt.Sprintf("%s: %d chars", msg.ModelKey, len(content)))
		if m.Phase == phaseRound {
			m.addModelActivity(m.CurrentRound, msg.ModelKey, content, "done")
		}

		switch m.Phase {
		case phaseSmokeTest:
			m.log("Smoke test OK.")
			m.addSystemActivity("Smoke test OK")
			// Write topic, preset, and assign anonymizer
			sd := m.sessionDir()
			if err := sd.WritePreset(string(m.Preset.ID)); err != nil {
				m.Phase = phaseError
				m.Err = err
				m.log("Write preset: " + err.Error())
				return m, nil
			}
			if err := sd.WriteTopic(m.Topic); err != nil {
				m.Phase = phaseError
				m.Err = err
				m.log("Write topic: " + err.Error())
				return m, nil
			}
			modelNames := []string{"deepseek", "kimi", "gpt", "opus", "gemini", "grok"}
			m.Anon.Assign(modelNames)
			if err := sd.WriteAnonymization(m.Anon.MasterMap, m.Anon.ReverseMap, m.Anon.GetMappingText()); err != nil {
				m.Phase = phaseError
				m.Err = err
				m.log("Write anonymization: " + err.Error())
				return m, nil
			}
			m.log("Anonymization assigned.")
			m.Phase = phaseRound
			m.CurrentRound = 0
			m.CurrentModelIx = 0
			m.RoundResults[0] = make(map[string]string)
			m.StatusLine = fmt.Sprintf("Round 0 — %s", m.Preset.RoundNames[0])
			return m, m.runCurrentModelCmd()

		case phaseRound:
			order := m.Preset.SpeakingOrderByRound[m.CurrentRound]
			modelKey := order[m.CurrentModelIx]
			m.RoundResults[m.CurrentRound][modelKey] = content
			// Write per-model output with reasoning
			sd := m.sessionDir()
			if err := sd.WriteRoundModel(m.CurrentRound, modelKey, content, reasoning); err != nil {
				m.Phase = phaseError
				m.Err = err
				m.log("Write round model: " + err.Error())
				return m, nil
			}
			// Debug log
			m.appendDebugLog(m.CurrentRound, modelKey, content, msg.Prompt, msg.Complete, "ok")
			m.CurrentModelIx++
			if m.CurrentModelIx >= len(order) {
				return m, m.finalizeRoundAndAdvance()
			}
			m.StatusLine = fmt.Sprintf("Round %d — %s", m.CurrentRound, order[m.CurrentModelIx])
			return m, m.runCurrentModelCmd()
		}

	case RoundSummaryDone:
		if msg.Err != nil {
			m.log("Summary error: " + msg.Err.Error())
		} else {
			m.RoundSummaries[msg.Round] = msg.Summary
			sd := m.sessionDir()
			if err := sd.WriteRoundSummary(msg.Round, msg.Summary); err != nil {
				m.Phase = phaseError
				m.Err = err
				m.log("Write summary: " + err.Error())
				return m, nil
			}
			m.log(fmt.Sprintf("Round %d summary saved.", msg.Round))
			m.addSystemActivityWithExcerpt(
				fmt.Sprintf("Round %d summary", msg.Round),
				firstNLines(msg.Summary, 2, 120),
			)
		}
		m.Phase = phaseRoundAutoMod
		m.StatusLine = fmt.Sprintf("Auto-moderator for round %d...", msg.Round)
		return m, AutoModCmd(m.API, msg.Round, m.RoundResults[msg.Round], m.Preset.SpeakingOrderByRound, m.Preset.AutoModSystem)

	case AutoModDone:
		if msg.Err != nil {
			m.log("Auto-mod error: " + msg.Err.Error())
		} else if msg.Note != "" {
			m.log("Auto-mod: " + trunc(msg.Note, 80))
		}
		m.CurrentRound++
		m.CurrentModelIx = 0
		m.RoundResults[m.CurrentRound] = make(map[string]string)
		m.Phase = phaseRound
		m.StatusLine = fmt.Sprintf("Round %d — %s", m.CurrentRound, m.Preset.RoundNames[m.CurrentRound])
		return m, m.runCurrentModelCmd()
	}

	return m, nil
}

// View is defined in view.go.

func (m Model) discoverySystemPrompt() string {
	return fmt.Sprintf(m.Preset.DiscoverySystem, m.Preset.InfraBlock)
}

func (m Model) systemPrompt(modelKey string, round int) string {
	setup := prompts.BuildSetupBlock(m.Topic, m.Preset.InfraBlock, m.Preset.ToolsBlock, round)
	persona := m.Preset.GetPersonaBlock(modelKey)
	archetype := m.Preset.GetArchetype(modelKey)
	assignment := m.Preset.GetResearchAssignment(modelKey)

	switch round {
	case 0:
		return fmt.Sprintf(m.Preset.SystemR0, modelKey, archetype, assignment, setup, persona)
	case 1:
		r0 := m.RoundResults[0]
		dossier := BuildResearchDossier(r0, m.Preset.ResearchAssignments, 3000)
		priorCtx := "You are the first to speak."
		if m.CurrentModelIx > 0 {
			priorCtx = "Proposals have already been made — see the user message. Acknowledge and respond to them."
		}
		return fmt.Sprintf(m.Preset.SystemR1, modelKey, archetype, priorCtx, setup, persona, dossier)
	case 2:
		return fmt.Sprintf(m.Preset.SystemR2, modelKey, archetype, setup, persona)
	case 3:
		return fmt.Sprintf(m.Preset.SystemR3, modelKey, archetype, setup, persona)
	case 4:
		return fmt.Sprintf(m.Preset.SystemR4, modelKey, archetype, setup, persona)
	case 5:
		return fmt.Sprintf(m.Preset.SystemR5, modelKey, archetype, setup, persona)
	default:
		return fmt.Sprintf("%s\n\nYOUR PERSONA:\n%s\n\nRound %d: %s. Respond with your analysis.", setup, persona, round, m.Preset.RoundNames[round])
	}
}

func (m Model) roundPrompt(modelKey string, round int) string {
	switch round {
	case 0:
		assignment := m.Preset.GetResearchAssignment(modelKey)
		return fmt.Sprintf(m.Preset.UserR0, assignment)
	case 1:
		if m.CurrentModelIx > 0 {
			order := m.Preset.SpeakingOrderByRound[1]
			prior := BuildR1PriorPitches(order, m.RoundResults[1], m.Anon.GetCodename, m.CurrentModelIx)
			return fmt.Sprintf(m.Preset.UserR1Prior, prior)
		}
		return m.Preset.UserR1
	case 2:
		order := m.Preset.SpeakingOrderByRound[1]
		return fmt.Sprintf(m.Preset.UserR2, BuildPriorRoundContent(1, order, m.RoundResults[1], m.Anon.GetCodename))
	case 3:
		order := m.Preset.SpeakingOrderByRound[2]
		return fmt.Sprintf(m.Preset.UserR3, BuildPriorRoundContent(2, order, m.RoundResults[2], m.Anon.GetCodename))
	case 4:
		priorDebate := BuildR4PriorDebate(m.RoundResults, m.Preset.SpeakingOrderByRound, m.Anon.GetCodename)
		return fmt.Sprintf(m.Preset.UserR4, priorDebate)
	case 5:
		synth := ""
		for _, t := range m.RoundResults[4] {
			synth += "\n### Synthesis Plan:\n" + t + "\n\n---\n"
		}
		order5 := m.Preset.SpeakingOrderByRound[5]
		priorVotes := BuildR5PriorVotes(order5, m.RoundResults[5], m.Anon.GetCodename, m.CurrentModelIx)
		return fmt.Sprintf(m.Preset.UserR5, synth, priorVotes)
	default:
		return "Provide your response for this round based on the debate so far."
	}
}

func (m *Model) ensureSessionDir() error {
	if m.SessionDir != "" {
		return nil
	}
	base := m.Env.Getenv("WARROOM_DIR")
	if base == "" {
		cwd, err := m.Env.Getwd()
		if err != nil {
			m.log("Session dir (getwd): " + err.Error())
			return err
		}
		base = filepath.Join(cwd, "sessions")
	}
	id := m.Env.Clock.Now().Format("20060102_150405")
	m.SessionDir = filepath.Join(base, id)
	if err := m.Env.FS.MkdirAll(m.SessionDir, 0755); err != nil {
		m.log("Session dir (mkdir): " + err.Error())
		return err
	}
	m.log("Session: " + m.SessionDir)
	return nil
}

// retryWithoutToolsCmd re-sends the current model's prompt without tools (garbage recovery).
func (m *Model) retryWithoutToolsCmd(modelKey string) tea.Cmd {
	var sys, user string
	if m.SystemPromptFunc != nil {
		sys = m.SystemPromptFunc(modelKey, m.CurrentRound)
	} else {
		sys = m.systemPrompt(modelKey, m.CurrentRound)
	}
	if m.RoundPromptFunc != nil {
		user = m.RoundPromptFunc(modelKey, m.CurrentRound)
	} else {
		user = m.roundPrompt(modelKey, m.CurrentRound)
	}
	msgs := []openrouter.Message{
		{Role: "system", Content: sys},
		{Role: "user", Content: user},
	}
	maxTok := 16000
	if m.CurrentRound == 5 {
		maxTok = 4000
	}
	return RetryWithoutToolsCmd(m.API, modelKey, msgs, maxTok)
}

// appendDebugLog writes a debug JSONL entry for a model call.
func (m *Model) appendDebugLog(round int, modelKey, content string, promptTokens, completionTokens int, status string) {
	if m.SessionDir == "" {
		return
	}
	sd := m.sessionDir()
	entry := fmt.Sprintf(`{"model":"%s","round":%d,"status":"%s","prompt_tokens":%d,"completion_tokens":%d,"content_len":%d,"timestamp":"%s"}`,
		modelKey, round, status, promptTokens, completionTokens, len(content),
		m.Env.Clock.Now().UTC().Format("2006-01-02T15:04:05Z"))
	_ = sd.AppendDebugLog(round, entry)
}

// GetState returns the current observable state for simulation property checking.
func (m Model) GetState() sim.ModelState {
	return sim.ModelState{
		Phase:          m.Phase,
		CurrentRound:   m.CurrentRound,
		CurrentModelIx: m.CurrentModelIx,
		RoundResults:   m.RoundResults,
		RoundSummaries: m.RoundSummaries,
		DiscoveryTurns: m.DiscoveryTurns,
		SessionDir:     m.SessionDir,
		Topic:          m.Topic,
		Err:            m.Err,
	}
}
