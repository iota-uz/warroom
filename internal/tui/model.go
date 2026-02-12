package tui

import (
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
	"github.com/iota-uz/warroom/internal/engine"
	"github.com/iota-uz/warroom/internal/keychain"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/preset"
	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"
	openai "github.com/sashabaranov/go-openai"
)

type Model struct {
	Phase      engine.Phase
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
	Engine        *engine.Engine // always set by NewModel; drives all debate flow

	NoDiscovery   bool
	TopicFilePath string
	ResumeSession string
	CheapMode     bool

	// APIKeyInput is used when Phase == engine.PhaseAPIKeySetup to collect the key.
	APIKeyInput *textinput.Model
	// TopicInput is used when Phase == engine.PhaseTopicInput to collect the mission/topic.
	TopicInput *textinput.Model

	// Discovery multi-turn state
	DiscoveryMessages    []openrouter.DiscoveryMessage // accumulated conversation
	DiscoveryTurns       int                           // discovery turn counter
	MaxDiscoveryTurns    int                           // max discovery turns (from engine)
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

	// Streaming preview channel (nil in sim mode)
	streamCh chan openrouter.StreamEvent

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

	// In replay mode, inject a dummy API key so Init skips engine.PhaseAPIKeySetup.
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
	sessionLoader := session.SessionLoader(session.DefaultLoader{FS: env.FS, Getenv: env.Getenv, Getwd: env.Getwd})
	if opts.SessionLoader != nil {
		sessionLoader = opts.SessionLoader
	}
	basePath := env.Getenv("WARROOM_DIR")
	if basePath == "" {
		if cwd, err := env.Getwd(); err == nil && cwd != "" {
			basePath = filepath.Join(cwd, "sessions")
		} else {
			basePath = "sessions"
		}
	}
	sessionWriter := engine.NewDefaultSessionWriter(env.FS, env.Clock, basePath)
	format := engine.NewPresetFormatWithLabels(p, p.VerdictTitle, p.VerdictSynthesisLabel, p.VerdictVoteLabel)
	promptBuilder := engine.NewPresetPromptBuilder(p)
	preparer := func(round int, history map[int]map[string]string) {
		exec.DebateHistory = history
		exec.RoundForRecord = round
	}
	toolReg := engine.NewDefaultToolRegistry(exec, preparer)
	eng := engine.New(engine.Options{
		API:           api,
		Format:        format,
		PromptBuilder: promptBuilder,
		Session:       sessionWriter,
		SessionLoader: sessionLoader,
		Tools:         toolReg,
		Anon:          anon,
		Cost:          cost,
		CostDetail:    costDetail,
		KB:            kb,
		NoDiscovery:   opts.NoDiscovery,
		TopicFilePath: opts.TopicFile,
		ResumeSession: opts.ResumeSession,
		InitialTopic:  opts.InitialTopic,
	})
	return Model{
		Phase:          engine.PhaseInit,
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
		SessionLoader:  sessionLoader,
		NoDiscovery:    opts.NoDiscovery,
		TopicFilePath:  opts.TopicFile,
		ResumeSession:  opts.ResumeSession,
		CheapMode:      opts.CheapMode,
		Topic:          opts.InitialTopic,
		LiveTicks:      true,
		Preset:         p,
		Engine:         eng,
	}
}

// NewModelWithEnv creates a Model using the given sim.Env (e.g. for simulation or testing).
// The Engine is built with the same flow as NewModel but uses env for FS, Clock, Getenv, Getwd, and API.
func NewModelWithEnv(opts ModelOpts, env *sim.Env) Model {
	if opts.CheapMode {
		config.ApplyCheapMode()
	}
	api := opts.API
	if api == nil {
		api = env.API
	}
	cost := &openrouter.CostTracker{}
	costDetail := debate.NewCostTracker()
	kb := debate.NewKnowledgeBase()
	anon := debate.NewAnonymizer()
	exec := &debate.Executor{
		Caller:       openrouter.APICaller{API: api},
		KB:           kb,
		CostTracker:  costDetail,
	}
	p := preset.Get(opts.PresetID)
	if p == nil {
		p = preset.Get(preset.Strategy)
	}
	if p.ExtraDebateToolDefs != nil {
		exec.ExtraToolDefs = p.ExtraDebateToolDefs
		exec.ExtraToolHandler = p.ExtraDebateToolHandler
	}
	sessionLoader := session.SessionLoader(session.DefaultLoader{FS: env.FS, Getenv: env.Getenv, Getwd: env.Getwd})
	if opts.SessionLoader != nil {
		sessionLoader = opts.SessionLoader
	}
	basePath := env.Getenv("WARROOM_DIR")
	if basePath == "" {
		if cwd, err := env.Getwd(); err == nil && cwd != "" {
			basePath = filepath.Join(cwd, "sessions")
		} else {
			basePath = "sessions"
		}
	}
	sessionWriter := engine.NewDefaultSessionWriter(env.FS, env.Clock, basePath)
	format := engine.NewPresetFormatWithLabels(p, p.VerdictTitle, p.VerdictSynthesisLabel, p.VerdictVoteLabel)
	promptBuilder := engine.NewPresetPromptBuilder(p)
	preparer := func(round int, history map[int]map[string]string) {
		exec.DebateHistory = history
		exec.RoundForRecord = round
	}
	toolReg := engine.NewDefaultToolRegistry(exec, preparer)
	eng := engine.New(engine.Options{
		API:           api,
		Format:        format,
		PromptBuilder: promptBuilder,
		Session:       sessionWriter,
		SessionLoader: sessionLoader,
		Tools:         toolReg,
		Anon:          anon,
		Cost:          cost,
		CostDetail:    costDetail,
		KB:            kb,
		NoDiscovery:   opts.NoDiscovery,
		TopicFilePath: opts.TopicFile,
		ResumeSession: opts.ResumeSession,
		InitialTopic:  opts.InitialTopic,
	})
	return Model{
		Phase:          engine.PhaseInit,
		RoundResults:   make(map[int]map[string]string),
		RoundSummaries: make(map[int]string),
		StatusLine:     "Starting...",
		StartTime:      env.Clock.Now(),
		Cost:           cost,
		CostDetail:     costDetail,
		KB:             kb,
		Anon:           anon,
		Executor:       exec,
		Env:            env,
		API:            api,
		SessionLoader:  sessionLoader,
		NoDiscovery:    opts.NoDiscovery,
		TopicFilePath:  opts.TopicFile,
		ResumeSession:  opts.ResumeSession,
		Topic:          opts.InitialTopic,
		LiveTicks:      false,
		Preset:         p,
		Engine:         eng,
	}
}

type ModelOpts struct {
	NoDiscovery   bool
	TopicFile     string
	ResumeSession string
	CheapMode     bool
	PresetID      preset.PresetID

	// SessionLoader overrides the default session loader when non-nil (used for tests).
	SessionLoader session.SessionLoader
	// API overrides the default LiveAPI if non-nil (used for cassette replay/recording).
	API openrouter.OpenRouterAPI
	// SkipAPIKeyCheck bypasses the engine.PhaseAPIKeySetup check (replay mode).
	SkipAPIKeyCheck bool
	// InitialTopic pre-sets the topic directly, bypassing engine.PhaseTopicInput.
	InitialTopic string
}

// initMsg is sent by Init so initial setup runs in Update (mutations are applied).
type initMsg struct{}

func (m Model) Init() tea.Cmd {
	return func() tea.Msg { return initMsg{} }
}

// syncStateFromEngine copies the engine's state into the model for the view.
// Model.Engine is always set by NewModel.
func (m *Model) syncStateFromEngine() {
	s := m.Engine.State()
	m.Phase = s.Phase
	m.Topic = s.Topic
	m.SessionDir = s.SessionDir
	m.CurrentRound = s.CurrentRound
	m.CurrentModelIx = s.CurrentModelIx
	m.StatusLine = s.StatusLine
	m.Err = s.Err
	m.LogLines = s.LogLines
	m.RoundResults = s.RoundResults
	m.RoundSummaries = s.RoundSummaries
	m.DiscoveryTurns = s.DiscoveryTurns
	m.MaxDiscoveryTurns = s.MaxDiscoveryTurns
	m.Activities = make([]ActivityEntry, len(s.Activities))
	for i, a := range s.Activities {
		codename := a.ModelKey
		if m.Anon != nil {
			codename = m.Anon.GetCodename(a.ModelKey)
		}
		roundName := ""
		if m.Preset != nil {
			roundName = m.Preset.RoundNames[a.Round]
		}
		m.Activities[i] = ActivityEntry{
			Round:     a.Round,
			ModelKey:  a.ModelKey,
			Codename:  codename,
			RoundName: roundName,
			CharCount: a.CharCount,
			Excerpt:   a.Excerpt,
			Status:    a.Status,
			IsSystem:  a.IsSystem,
			Label:     a.Label,
		}
	}
}

// runAction converts an engine Action into a tea.Cmd that executes it and sends the result message.
func (m *Model) runAction(action engine.Action) tea.Cmd {
	if action == nil {
		return nil
	}
	switch a := action.(type) {
	case engine.NoneAction:
		return nil
	case engine.CallAPIAction:
		if m.LiveTicks && m.Phase == engine.PhaseRound {
			m.ModelCallStart = m.Env.Clock.Now()
		}
		return m.batchWithSpinner(APICallCmd(a.API, a.ModelKey, a.Messages, a.MaxTokens))
	case engine.CallWithToolsAction:
		if m.LiveTicks && m.Phase == engine.PhaseRound {
			m.ModelCallStart = m.Env.Clock.Now()
		}
		if m.LiveTicks {
			streamCh := make(chan openrouter.StreamEvent, 8)
			m.streamCh = streamCh
			return tea.Batch(
				spinnerTickCmd(),
				listenForStream(streamCh),
				CallWithToolsStreamingCmd(a.API, a.ModelKey, a.Messages, a.MaxTokens, a.Round, m.Executor, a.CostTracker, m.Engine.State().RoundResults, streamCh),
			)
		}
		return CallWithToolsCmd(a.API, a.ModelKey, a.Messages, a.MaxTokens, a.Round, m.Executor, a.CostTracker, m.Engine.State().RoundResults, nil)
	case engine.CallDiscoveryAction:
		if m.LiveTicks {
			m.ModelCallStart = m.Env.Clock.Now()
			streamCh := make(chan openrouter.StreamEvent, 8)
			m.streamCh = streamCh
			return tea.Batch(
				spinnerTickCmd(),
				listenForStream(streamCh),
				DiscoveryStepStreamingCmd(a.Messages, a.Tools, a.MaxTokens, streamCh),
			)
		}
		return DiscoveryStepCmd(a.API, a.Messages, a.Tools, a.MaxTokens)
	case engine.SummarizeRoundAction:
		return m.batchWithSpinner(RunSummaryFromMessagesCmd(a.API, a.Round, a.Messages, a.MaxTokens))
	case engine.RunAutoModAction:
		return m.batchWithSpinner(RunAutoModFromMessagesCmd(a.API, a.Round, a.Messages, a.MaxTokens))
	case engine.LoadSessionAction:
		return LoadResumeCmd(a.SessionID, a.Loader)
	case engine.LoadTopicFileAction:
		return loadTopicFileCmd(a.FilePath, m.Env.FS)
	case engine.ErrorAction:
		return nil
	default:
		return nil
	}
}

func (m *Model) startPhase() tea.Cmd {
	hasKey := m.Env.Getenv("OPENROUTER_API_KEY") != ""
	action := m.Engine.Init(hasKey)
	m.syncStateFromEngine()
	if ask, ok := action.(engine.AskUserAction); ok {
		m.handleEngineAskUser(ask)
		return nil
	}
	cmd := m.runAction(action)
	if cmd != nil {
		return cmd
	}
	// NoneAction: show API key or topic input when needed
	if m.Phase == engine.PhaseAPIKeySetup && m.APIKeyInput == nil {
		ti := textinput.New()
		ti.Placeholder = "Paste your OpenRouter API key (stored in Keychain)"
		ti.EchoMode = textinput.EchoPassword
		ti.EchoCharacter = '•'
		ti.Width = 50
		m.APIKeyInput = &ti
		return ti.Focus()
	}
	if m.Phase == engine.PhaseTopicInput && m.TopicInput == nil {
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
		return ti.Focus()
	}
	return nil
}

// handleEngineAskUser sets up the AskUser UI when the engine returns AskUserAction during discovery.
func (m *Model) handleEngineAskUser(ask engine.AskUserAction) {
	input, err := parseAskInput(ask.ArgsJSON)
	if err != nil {
		m.log("Parse ask_user: " + err.Error())
		return
	}
	m.DiscoveryAskToolID = ask.ToolCallID
	am := NewAskModel(input)
	m.AskUser = &am
}

func (m *Model) log(s string) {
	m.LogLines = append(m.LogLines, s)
	// Sync viewport when there are no structured activities (discovery/early phases).
	if len(m.Activities) == 0 {
		m.syncViewport()
	}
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

func maskKey(k string) string {
	if len(k) <= 12 {
		return "***"
	}
	return k[:8] + "..." + k[len(k)-4:]
}

func modelKeys() []string {
	keys := make([]string, 0, len(config.Models))
	for k := range config.Models {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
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
		// Keep ticking while any active phase is running.
		if isActivePhase(m.Phase) && m.LiveTicks {
			return m, spinnerTickCmd()
		}
		return m, nil

	case StreamPreviewMsg:
		// Update the last "calling" activity entry with streaming preview.
		if n := len(m.Activities); n > 0 {
			last := &m.Activities[n-1]
			if last.ModelKey == msg.ModelKey && last.Status == "calling" {
				switch msg.Type {
				case openrouter.StreamContentChunk:
					last.Excerpt = truncatePreview(msg.Content)
					last.HasPreview = true
				case openrouter.StreamToolStart:
					last.Excerpt = msg.Content
					last.HasPreview = false
				}
				m.syncViewport()
			}
		}
		// Keep listening for more stream events.
		if m.streamCh != nil {
			return m, listenForStream(m.streamCh)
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
			m.Phase = engine.PhaseAPIKeySetup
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
		if msg.String() == "q" && m.Phase != engine.PhaseAskUser && m.Phase != engine.PhaseAPIKeySetup && m.Phase != engine.PhaseTopicInput {
			return m, tea.Quit
		}
		if m.Phase == engine.PhaseComplete {
			return m, tea.Quit
		}
		// Delegate to AskModel during engine.PhaseAskUser
		if m.Phase == engine.PhaseAskUser && m.AskUser != nil {
			updated, cmd := m.AskUser.Update(msg)
			m.AskUser = &updated
			return m, cmd
		}
		if m.Phase == engine.PhaseAPIKeySetup && m.APIKeyInput != nil {
			switch msg.String() {
			case "enter":
				key := strings.TrimSpace(m.APIKeyInput.Value())
				if key == "" {
					m.StatusLine = "Key cannot be empty. Enter your OpenRouter API key:"
					return m, nil
				}
				if err := keychain.StoreOpenRouterAPIKey(key); err != nil {
					m.Phase = engine.PhaseError
					m.Err = fmt.Errorf("store key: %w", err)
					m.APIKeyInput = nil
					return m, nil
				}
				m.APIKeyInput = nil
				m.Engine.HandleAPIKeySet()
				m.syncStateFromEngine()
				return m, m.startPhase()
			}
			var cmd tea.Cmd
			*m.APIKeyInput, cmd = m.APIKeyInput.Update(msg)
			return m, cmd
		}
		if m.Phase == engine.PhaseTopicInput && m.TopicInput != nil {
			switch msg.String() {
			case "enter":
				m.Topic = strings.TrimSpace(m.TopicInput.Value())
				if m.Topic == "" {
					m.StatusLine = "Topic cannot be empty. Enter your mission or topic:"
					return m, nil
				}
				m.TopicInput = nil
				action := m.Engine.HandleTopicInput(m.Topic)
				m.syncStateFromEngine()
				if ask, ok := action.(engine.AskUserAction); ok {
					m.handleEngineAskUser(ask)
					return m, nil
				}
				return m, m.runAction(action)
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
		action := m.Engine.HandleSessionLoaded(msg.SessionDir, msg.Topic, msg.MasterMap, msg.ReverseMap, msg.History, msg.Summaries, msg.ResumeRound, msg.Err)
		m.syncStateFromEngine()
		resumedPresetID := session.ReadPreset(msg.SessionDir, m.Env.FS)
		if p := preset.Get(preset.PresetID(resumedPresetID)); p != nil {
			m.Preset = p
		}
		if ask, ok := action.(engine.AskUserAction); ok {
			m.handleEngineAskUser(ask)
			return m, nil
		}
		return m, m.runAction(action)

	case TopicLoadedMsg:
		action := m.Engine.HandleTopicLoaded(msg.Topic, msg.Err)
		m.syncStateFromEngine()
		if ask, ok := action.(engine.AskUserAction); ok {
			m.handleEngineAskUser(ask)
			return m, nil
		}
		return m, m.runAction(action)

	case DiscoveryStepResult:
		m.ModelCallStart = time.Time{} // clear call timer
		m.streamCh = nil               // done with stream channel
		action := m.Engine.HandleDiscoveryResult(msg.Content, msg.ToolCalls, msg.Prompt, msg.Complete, msg.Err)
		m.syncStateFromEngine()
		if ask, ok := action.(engine.AskUserAction); ok {
			m.handleEngineAskUser(ask)
			return m, nil
		}
		return m, m.runAction(action)

	case AskUserDoneMsg:
		toolID := m.DiscoveryAskToolID
		answerText := ""
		if m.AskUser != nil {
			answerText = FormatAnswers(m.AskUser.Input(), msg.Output)
		}
		m.AskUser = nil
		m.DiscoveryAskToolID = ""
		action := m.Engine.HandleUserAnswer(toolID, answerText, msg.Output.Cancelled)
		m.syncStateFromEngine()
		if ask, ok := action.(engine.AskUserAction); ok {
			m.handleEngineAskUser(ask)
			return m, nil
		}
		return m, m.runAction(action)

	case APICallResult:
		m.ModelCallStart = time.Time{} // clear call timer
		m.streamCh = nil               // done with stream channel
		content := msg.Content
		if m.Phase == engine.PhaseRound {
			content = debate.SanitizeResponse(content)
		}
		action := m.Engine.HandleAPIResult(msg.ModelKey, content, msg.Prompt, msg.Complete, msg.Err)
		m.syncStateFromEngine()
		// After smoke test the engine enters PhaseRound; persist preset ID for resume.
		if m.Phase == engine.PhaseRound && m.SessionDir != "" && m.Preset != nil {
			sd := session.Dir{Root: m.SessionDir, FS: m.Env.FS, Clock: m.Env.Clock}
			_ = sd.WritePreset(string(m.Preset.ID))
		}
		if ask, ok := action.(engine.AskUserAction); ok {
			m.handleEngineAskUser(ask)
			return m, nil
		}
		return m, m.runAction(action)

	case RoundSummaryDone:
		action := m.Engine.HandleSummaryDone(msg.Round, msg.Summary, msg.Err)
		m.syncStateFromEngine()
		return m, m.runAction(action)

	case AutoModDone:
		action := m.Engine.HandleAutoModDone(msg.Round, msg.Note, msg.Err)
		m.syncStateFromEngine()
		return m, m.runAction(action)
	}

	return m, nil
}

// View is defined in view.go.

// SetAPI replaces the model's API (used by cassette recording in main).
func (m *Model) SetAPI(api openrouter.OpenRouterAPI) {
	m.API = api
}

// isActivePhase returns true for phases where spinner should animate.
func isActivePhase(phase engine.Phase) bool {
	switch phase {
	case engine.PhaseDiscovery, engine.PhaseSmokeTest, engine.PhaseRound,
		engine.PhaseRoundSummary, engine.PhaseRoundAutoMod:
		return true
	}
	return false
}

// batchWithSpinner batches a cmd with spinnerTickCmd when LiveTicks is enabled.
func (m *Model) batchWithSpinner(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	if m.LiveTicks {
		return tea.Batch(spinnerTickCmd(), cmd)
	}
	return cmd
}

// GetState returns the current observable state for simulation property checking.
func (m Model) GetState() sim.ModelState {
	return sim.ModelState{
		Phase:          string(m.Phase),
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
