package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/keychain"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/preset"
	"github.com/iota-uz/warroom/internal/prompt"
	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"
)

// Model is the Bubble Tea model for the War Room TUI.
// All debate state is read from Runner.State(); the Model only holds TUI-specific fields.
type Model struct {
	Runner     *debate.Runner
	inputPhase debate.Phase // non-empty = pre-runner (api_key_setup, topic_input)

	// TUI components
	APIKeyInput         *textinput.Model
	TopicInput          *textinput.Model
	OperatorInput       *textinput.Model
	OperatorInputActive bool
	AskUser             *AskModel
	askToolID           string

	// Dashboard view state
	Width        int
	Height       int
	ActivityFeed viewport.Model
	StartTime    time.Time

	// Spinner state
	SpinnerFrame   int
	LiveTicks      bool
	ModelCallStart time.Time

	// Streaming preview channel (nil in sim mode)
	streamCh         chan openrouter.StreamEvent
	streamHasPreview bool // true when last activity has streaming content

	// Config
	CheapMode      bool
	Env            *sim.Env
	Preset         *preset.Preset
	sessionWriter  *session.Writer
	hasTopicSource bool // true if pipeline provides topic (file, resume)
	presetWritten  bool // true if preset persisted to session dir

	// Recent sessions (landing page)
	recentSessions  []session.SessionSummary
	sessionCursor   int
	sessionBrowsing bool // true = session list has focus
	modelOpts       ModelOpts
}

// ModelOpts configures TUI model construction.
type ModelOpts struct {
	TopicFile       string
	ResumeSession   string
	CheapMode       bool
	PresetID        preset.PresetID
	API             openrouter.OpenRouterAPI
	SkipAPIKeyCheck bool
	InitialTopic    string
}

// NewModel creates a Model wired to live I/O for production use.
func NewModel(opts ModelOpts) Model {
	if opts.CheapMode {
		config.ApplyCheapMode()
	}

	api := opts.API
	if api == nil {
		api = openrouter.NewLiveAPI()
	}
	provider := openrouter.NewAPIBridge(api)
	env := sim.NewLiveEnv(api, provider)

	if opts.SkipAPIKeyCheck {
		realGetenv := env.Getenv
		env.Getenv = func(key string) string {
			if key == "OPENROUTER_API_KEY" {
				return "replay-mode"
			}
			return realGetenv(key)
		}
	}

	return newModel(opts, env, provider, true)
}

// NewModelWithEnv creates a Model using the given sim.Env (for simulation or testing).
func NewModelWithEnv(opts ModelOpts, env *sim.Env) Model {
	if opts.CheapMode {
		config.ApplyCheapMode()
	}
	provider := env.Provider
	if provider == nil {
		api := opts.API
		if api == nil {
			api = env.API
		}
		provider = openrouter.NewAPIBridge(api)
	}
	return newModel(opts, env, provider, false)
}

func newModel(opts ModelOpts, env *sim.Env, provider debate.Provider, live bool) Model {
	p := preset.Get(opts.PresetID)
	if p == nil {
		p = preset.Get(preset.Strategy)
	}

	pipeline := prompt.BuildPipeline(prompt.PipelineOpts{
		Preset:        p,
		TopicFilePath: opts.TopicFile,
		ResumeSession: opts.ResumeSession,
		InitialTopic:  opts.InitialTopic,
		ToolSchemas:   openrouter.ToolSchemasFromOpenAI(openrouter.DebateTools),
	})
	agents := prompt.BuildAgentSet(p)

	basePath := env.Getenv("WARROOM_DIR")
	if basePath == "" {
		if cwd, err := env.Getwd(); err == nil && cwd != "" {
			basePath = filepath.Join(cwd, "sessions")
		} else {
			basePath = "sessions"
		}
	}
	sw := session.NewWriter(env.FS, env.Clock, basePath)

	state := debate.NewState()
	state.Cost.Pricing = config.PricingAdapter{}
	state.Cost.ModelIDLookup = config.ModelIDForKey
	if opts.InitialTopic != "" {
		state.Topic = opts.InitialTopic
	}
	if env.Rand != nil {
		state.Anon.Rand = env.Rand
	}

	runner := debate.NewRunner(pipeline, debate.RunConfig{
		Provider: provider,
		Agents:   agents,
		Session:  sw,
		Loader:   session.DefaultLoader{FS: env.FS, Getenv: env.Getenv, Getwd: env.Getwd},
		Tools:    nil, // debate tools deferred to follow-up PR
		State:    state,
	})

	return Model{
		Runner:         runner,
		inputPhase:     debate.PhaseInit,
		StartTime:      env.Clock.Now(),
		CheapMode:      opts.CheapMode,
		Env:            env,
		Preset:         p,
		LiveTicks:      live,
		sessionWriter:  sw,
		hasTopicSource: opts.TopicFile != "" || opts.ResumeSession != "",
		modelOpts:      opts,
	}
}

func (m Model) Init() tea.Cmd {
	return func() tea.Msg { return initMsg{} }
}

// phase returns the current effective phase.
func (m Model) phase() debate.Phase {
	if m.inputPhase != "" {
		return m.inputPhase
	}
	return m.Runner.State().Phase
}

// state returns the Runner's State pointer.
func (m Model) state() *debate.State {
	return m.Runner.State()
}

// agents returns the Runner's AgentSet.
func (m Model) agents() *debate.AgentSet {
	return m.Runner.Config().Agents
}

// activities converts debate.Activity entries to TUI ActivityEntry with codenames and round names.
func (m Model) activities() []ActivityEntry {
	state := m.state()
	entries := make([]ActivityEntry, len(state.Activities))
	agents := m.agents()
	for i, a := range state.Activities {
		codename := a.ModelKey
		if state.Anon != nil {
			codename = state.Anon.GetCodename(a.ModelKey)
		}
		roundName := ""
		if agents != nil {
			roundName = agents.RoundName(a.Round)
		}
		entries[i] = ActivityEntry{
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
	// Mark last entry with streaming preview if applicable.
	if n := len(entries); n > 0 && entries[n-1].Status == "calling" && m.streamHasPreview {
		entries[n-1].HasPreview = true
	}
	return entries
}

// toCmd converts a debate.Action into a tea.Cmd that executes it and sends ActionResultMsg.
func (m *Model) toCmd(action debate.Action) tea.Cmd {
	switch a := action.(type) {
	case debate.NoneAction:
		return nil
	case debate.CallLLMAction:
		if m.LiveTicks {
			m.ModelCallStart = m.Env.Clock.Now()
		}
		provider := m.Runner.Config().Provider
		return m.batchWithSpinner(func() tea.Msg {
			cr, err := provider.Call(context.Background(), a.ModelID, a.Messages, a.MaxTokens)
			return ActionResultMsg{Result: debate.LLMResult{
				Content:          cr.Content,
				Reasoning:        cr.Reasoning,
				PromptTokens:     cr.PromptTokens,
				CompletionTokens: cr.CompletionTokens,
				Err:              err,
			}}
		})
	case debate.CallLLMWithToolsAction:
		if m.LiveTicks {
			m.ModelCallStart = m.Env.Clock.Now()
		}
		cfg := m.Runner.Config()
		state := m.Runner.State()
		return m.batchWithSpinner(func() tea.Msg {
			result := debate.ExecuteToolLoop(context.Background(), cfg.Provider, a, cfg.Tools, state)
			return ActionResultMsg{Result: result}
		})
	case debate.CallModelTurnAction:
		if m.LiveTicks {
			m.ModelCallStart = m.Env.Clock.Now()
		}
		provider := m.Runner.Config().Provider
		return m.batchWithSpinner(func() tea.Msg {
			tcr, err := provider.CallWithTools(context.Background(), a.ModelID, a.Messages, a.MaxTokens, a.Tools)
			return ActionResultMsg{Result: debate.LLMWithToolsResult{
				Content:          tcr.Content,
				Reasoning:        tcr.Reasoning,
				ToolCalls:        tcr.ToolCalls,
				PromptTokens:     tcr.PromptTokens,
				CompletionTokens: tcr.CompletionTokens,
				Err:              err,
			}}
		})
	case debate.CallDiscoveryAction:
		if m.LiveTicks {
			m.ModelCallStart = m.Env.Clock.Now()
		}
		provider := m.Runner.Config().Provider
		return m.batchWithSpinner(func() tea.Msg {
			tcr, err := provider.CallDiscovery(context.Background(), a.ModelID, a.Messages, a.MaxTokens, a.Tools)
			return ActionResultMsg{Result: debate.DiscoveryResult{
				Content:          tcr.Content,
				ToolCalls:        tcr.ToolCalls,
				PromptTokens:     tcr.PromptTokens,
				CompletionTokens: tcr.CompletionTokens,
				Err:              err,
			}}
		})
	case debate.PersistAction:
		cfg := m.Runner.Config()
		state := m.Runner.State()
		return func() tea.Msg {
			return ActionResultMsg{Result: debate.ExecutePersist(a, cfg.Session, state, cfg.Agents)}
		}
	case debate.LoadFileAction:
		fs := m.Env.FS
		return func() tea.Msg {
			b, err := fs.ReadFile(a.FilePath)
			var content string
			if err == nil {
				content = strings.TrimSpace(string(b))
			}
			return ActionResultMsg{Result: debate.FileResult{Content: content, Err: err}}
		}
	case debate.LoadSessionAction:
		loader := m.Runner.Config().Loader
		return func() tea.Msg {
			if loader == nil {
				return ActionResultMsg{Result: debate.SessionResult{Err: fmt.Errorf("no session loader configured")}}
			}
			chat, err := loader.LoadChat(a.SessionID)
			if err != nil {
				return ActionResultMsg{Result: debate.SessionResult{Err: err}}
			}
			return ActionResultMsg{Result: debate.SessionResult{SessionDir: chat.SessionDir, Topic: chat.Topic, Chat: chat}}
		}
	case debate.BatchAction:
		cfg := m.Runner.Config()
		state := m.Runner.State()
		return m.batchWithSpinner(func() tea.Msg {
			results := make([]debate.Result, len(a.Actions))
			var wg sync.WaitGroup
			for i, sub := range a.Actions {
				wg.Add(1)
				go func(idx int, act debate.Action) {
					defer wg.Done()
					results[idx] = dispatchTUIAction(act, cfg, state)
				}(i, sub)
			}
			wg.Wait()
			return ActionResultMsg{Result: debate.BatchResult{Results: results}}
		})
	case debate.ErrorAction:
		return nil
	default:
		return nil
	}
}

// handleAction checks for AskUserAction (intercepted by TUI) and delegates to toCmd.
func (m *Model) handleAction(action debate.Action) tea.Cmd {
	if ask, ok := action.(debate.AskUserAction); ok {
		input, err := parseAskInput(ask.ArgsJSON)
		if err != nil {
			m.Runner.State().Log("Parse ask_user: " + err.Error())
			return nil
		}
		m.askToolID = ask.ToolCallID
		am := NewAskModel(input)
		m.AskUser = &am
		return nil
	}
	return m.toCmd(action)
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
	return config.RuntimeModelKeys()
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height
		ps := computeLayout(m.Width, m.Height)
		vpH := ps.BodyH - 1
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
		if isActivePhase(m.phase()) && m.LiveTicks {
			return m, spinnerTickCmd()
		}
		return m, nil

	case StreamPreviewMsg:
		state := m.Runner.State()
		if n := len(state.Activities); n > 0 {
			last := &state.Activities[n-1]
			if last.ModelKey == msg.ModelKey && last.Status == "calling" {
				switch msg.Type {
				case openrouter.StreamContentChunk:
					last.Excerpt = truncatePreview(msg.Content)
					m.streamHasPreview = true
				case openrouter.StreamToolStart:
					last.Excerpt = msg.Content
					m.streamHasPreview = false
				}
				m.syncViewport()
			}
		}
		if m.streamCh != nil {
			return m, listenForStream(m.streamCh)
		}
		return m, nil

	case initMsg:
		if m.StartTime.IsZero() && m.Env != nil && m.Env.Clock != nil {
			m.StartTime = m.Env.Clock.Now()
		}
		state := m.Runner.State()
		if config.APIKey(m.Env.Getenv) == "" {
			ti := textinput.New()
			ti.Placeholder = "Paste your OpenRouter API key (stored in Keychain)"
			ti.EchoMode = textinput.EchoPassword
			ti.EchoCharacter = '•'
			ti.Width = 50
			m.APIKeyInput = &ti
			m.inputPhase = debate.PhaseAPIKeySetup
			state.StatusLine = "OpenRouter API key not set. Enter key below (stored in macOS Keychain):"
			return m, ti.Focus()
		}
		state.Log("Key: " + maskKey(config.APIKey(m.Env.Getenv)))
		state.Log("Models: " + strings.Join(modelKeys(), ", "))
		state.Log("Moderator: " + config.MustModelByKey("moderator").ID)

		if state.Topic == "" && !m.hasTopicSource {
			return m, m.showTopicInput()
		}

		m.inputPhase = ""
		action := m.Runner.Init()
		return m, m.handleAction(action)

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		phase := m.phase()
		if msg.String() == "q" && phase != debate.PhaseAskUser && phase != debate.PhaseAPIKeySetup && phase != debate.PhaseTopicInput {
			return m, tea.Quit
		}
		if phase == debate.PhaseComplete {
			return m, tea.Quit
		}
		if msg.String() == "v" && (phase == debate.PhaseChatRoom || phase == debate.PhaseAskUser || phase == debate.PhaseVoting) {
			action := m.Runner.Handle(debate.ForceVoteResult{ByUser: true})
			return m, m.handleAction(action)
		}
		if m.OperatorInputActive && m.OperatorInput != nil {
			switch msg.String() {
			case "esc":
				m.OperatorInput = nil
				m.OperatorInputActive = false
				m.Runner.State().StatusLine = "Operator message cancelled."
				return m, nil
			case "enter":
				text := strings.TrimSpace(m.OperatorInput.Value())
				m.OperatorInput = nil
				m.OperatorInputActive = false
				if text == "" {
					m.Runner.State().StatusLine = "Operator message is empty."
					return m, nil
				}
				action := m.Runner.Handle(debate.OperatorMessageResult{Message: text})
				return m, m.handleAction(action)
			}
			var cmd tea.Cmd
			*m.OperatorInput, cmd = m.OperatorInput.Update(msg)
			return m, cmd
		}
		if phase == debate.PhaseAskUser && m.AskUser != nil {
			updated, cmd := m.AskUser.Update(msg)
			m.AskUser = &updated
			return m, cmd
		}
		if m.inputPhase == debate.PhaseAPIKeySetup && m.APIKeyInput != nil {
			switch msg.String() {
			case "enter":
				key := strings.TrimSpace(m.APIKeyInput.Value())
				if key == "" {
					m.Runner.State().StatusLine = "Key cannot be empty. Enter your OpenRouter API key:"
					return m, nil
				}
				if err := keychain.StoreOpenRouterAPIKey(key); err != nil {
					m.Runner.State().SetError(fmt.Errorf("store key: %w", err))
					m.inputPhase = ""
					m.APIKeyInput = nil
					return m, nil
				}
				m.APIKeyInput = nil
				state := m.Runner.State()
				state.Log("Key: " + maskKey(key))
				state.Log("Models: " + strings.Join(modelKeys(), ", "))
				state.Log("Moderator: " + config.MustModelByKey("moderator").ID)

				if state.Topic == "" && !m.hasTopicSource {
					return m, m.showTopicInput()
				}
				m.inputPhase = ""
				action := m.Runner.Init()
				return m, m.handleAction(action)
			}
			var cmd tea.Cmd
			*m.APIKeyInput, cmd = m.APIKeyInput.Update(msg)
			return m, cmd
		}
		if m.inputPhase == debate.PhaseTopicInput && m.TopicInput != nil {
			// Session browsing mode: navigate and select sessions
			if m.sessionBrowsing && len(m.recentSessions) > 0 {
				switch msg.String() {
				case "up", "k":
					if m.sessionCursor > 0 {
						m.sessionCursor--
					}
					return m, nil
				case "down", "j":
					if m.sessionCursor < len(m.recentSessions)-1 {
						m.sessionCursor++
					}
					return m, nil
				case "enter":
					s := m.recentSessions[m.sessionCursor]
					if s.Status == "in_progress" {
						// Resume: recreate model with ResumeSession
						resumeOpts := m.modelOpts
						resumeOpts.ResumeSession = s.ID
						newM := NewModel(resumeOpts)
						newM.Width = m.Width
						newM.Height = m.Height
						return newM, newM.Init()
					}
					// Completed/error: reuse topic text
					m.TopicInput.SetValue(s.Topic)
					m.sessionBrowsing = false
					return m, m.TopicInput.Focus()
				case "esc":
					m.sessionBrowsing = false
					return m, m.TopicInput.Focus()
				case "tab":
					m.sessionBrowsing = false
					return m, m.TopicInput.Focus()
				}
				return m, nil
			}

			switch msg.String() {
			case "enter":
				topic := strings.TrimSpace(m.TopicInput.Value())
				if topic == "" {
					m.Runner.State().StatusLine = "Topic cannot be empty. Enter your mission or topic:"
					return m, nil
				}
				m.TopicInput = nil
				m.Runner.State().Topic = topic
				m.inputPhase = ""
				action := m.Runner.Init()
				return m, m.handleAction(action)
			case "tab":
				if len(m.recentSessions) > 0 {
					m.sessionBrowsing = true
					m.TopicInput.Blur()
					return m, nil
				}
			}
			var cmd tea.Cmd
			*m.TopicInput, cmd = m.TopicInput.Update(msg)
			return m, cmd
		}
		switch msg.String() {
		case "m":
			if phase == debate.PhaseChatRoom || phase == debate.PhaseVoting {
				return m, m.showOperatorInput()
			}
		case "up", "k":
			m.ActivityFeed.ScrollUp(1)
			return m, nil
		case "down", "j":
			m.ActivityFeed.ScrollDown(1)
			return m, nil
		case "pgup", "u", "ctrl+u":
			m.ActivityFeed.HalfPageUp()
			return m, nil
		case "pgdown", "d", "ctrl+d":
			m.ActivityFeed.HalfPageDown()
			return m, nil
		case "g", "home":
			m.ActivityFeed.GotoTop()
			return m, nil
		case "G", "end":
			m.ActivityFeed.GotoBottom()
			return m, nil
		case "left", "right":
			var cmd tea.Cmd
			m.ActivityFeed, cmd = m.ActivityFeed.Update(msg)
			return m, cmd
		}

	case tea.MouseMsg:
		switch {
		case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonWheelUp:
			m.ActivityFeed.ScrollUp(3)
			return m, nil
		case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonWheelDown:
			m.ActivityFeed.ScrollDown(3)
			return m, nil
		}

	case sessionsLoadedMsg:
		m.recentSessions = msg.Sessions
		return m, nil

	case AskUserDoneMsg:
		toolID := m.askToolID
		answerText := ""
		if m.AskUser != nil {
			answerText = FormatAnswers(m.AskUser.Input(), msg.Output)
		}
		m.AskUser = nil
		m.askToolID = ""
		action := m.Runner.Handle(debate.UserAnswerResult{
			ToolCallID: toolID,
			Answer:     answerText,
			Cancelled:  msg.Output.Cancelled,
		})
		return m, m.handleAction(action)

	case ActionResultMsg:
		m.ModelCallStart = time.Time{}
		m.streamCh = nil
		m.streamHasPreview = false

		// Intercept SessionResult for preset loading + session writer dir.
		if sr, ok := msg.Result.(debate.SessionResult); ok && sr.Err == nil && sr.SessionDir != "" {
			if resumedPresetID := session.ReadPreset(sr.SessionDir, m.Env.FS); resumedPresetID != "" {
				if p := preset.Get(preset.PresetID(resumedPresetID)); p != nil {
					m.Preset = p
				}
			}
			m.sessionWriter.SetDir(sr.SessionDir)
		}

		action := m.Runner.Handle(msg.Result)

		// Write preset after session starts.
		state := m.Runner.State()
		if state.Phase == debate.PhaseChatRoom && state.SessionDir != "" && m.Preset != nil && !m.presetWritten {
			_ = m.sessionWriter.WritePreset(string(m.Preset.ID))
			m.presetWritten = true
		}

		return m, m.handleAction(action)
	}

	return m, nil
}

// View is defined in view.go.

// showTopicInput sets up the topic input text field and returns the focus command.
func (m *Model) showTopicInput() tea.Cmd {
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
	m.inputPhase = debate.PhaseTopicInput
	m.sessionBrowsing = false
	m.sessionCursor = 0
	return tea.Batch(ti.Focus(), m.loadRecentSessionsCmd())
}

// loadRecentSessionsCmd returns a Cmd that asynchronously loads recent sessions.
func (m *Model) loadRecentSessionsCmd() tea.Cmd {
	getenv := m.Env.Getenv
	getwd := m.Env.Getwd
	return func() tea.Msg {
		basePath := getenv("WARROOM_DIR")
		if basePath == "" {
			if cwd, err := getwd(); err == nil && cwd != "" {
				basePath = filepath.Join(cwd, "sessions")
			} else {
				basePath = "sessions"
			}
		}
		return sessionsLoadedMsg{Sessions: session.ListRecent(basePath, 5)}
	}
}

// showOperatorInput opens a composer for injecting an operator message into the room transcript.
func (m *Model) showOperatorInput() tea.Cmd {
	ti := textinput.New()
	ti.Placeholder = "Type a message to inject into the room..."
	ti.CharLimit = 4000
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
	m.OperatorInput = &ti
	m.OperatorInputActive = true
	m.Runner.State().StatusLine = "Compose operator message (Enter to send, Esc to cancel)"
	return ti.Focus()
}

// isActivePhase returns true for phases where spinner should animate.
func isActivePhase(phase debate.Phase) bool {
	switch phase {
	case debate.PhaseChatRoom, debate.PhaseAskUser, debate.PhaseVoting:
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

// dispatchTUIAction synchronously executes a single action in the TUI context.
// Used by the parallel BatchAction handler.
func dispatchTUIAction(action debate.Action, cfg debate.RunConfig, state *debate.State) debate.Result {
	switch a := action.(type) {
	case debate.CallLLMAction:
		if cfg.Provider == nil {
			return debate.LLMResult{Err: fmt.Errorf("no provider configured")}
		}
		cr, err := cfg.Provider.Call(context.Background(), a.ModelID, a.Messages, a.MaxTokens)
		return debate.LLMResult{
			Content:          cr.Content,
			Reasoning:        cr.Reasoning,
			PromptTokens:     cr.PromptTokens,
			CompletionTokens: cr.CompletionTokens,
			Err:              err,
		}
	case debate.CallLLMWithToolsAction:
		if cfg.Provider == nil {
			return debate.LLMWithToolsResult{Err: fmt.Errorf("no provider configured")}
		}
		return debate.ExecuteToolLoop(context.Background(), cfg.Provider, a, cfg.Tools, state)
	case debate.CallModelTurnAction:
		if cfg.Provider == nil {
			return debate.LLMWithToolsResult{Err: fmt.Errorf("no provider configured")}
		}
		tcr, err := cfg.Provider.CallWithTools(context.Background(), a.ModelID, a.Messages, a.MaxTokens, a.Tools)
		return debate.LLMWithToolsResult{
			Content:          tcr.Content,
			Reasoning:        tcr.Reasoning,
			ToolCalls:        tcr.ToolCalls,
			PromptTokens:     tcr.PromptTokens,
			CompletionTokens: tcr.CompletionTokens,
			Err:              err,
		}
	case debate.PersistAction:
		return debate.ExecutePersist(a, cfg.Session, state, cfg.Agents)
	default:
		return debate.PersistResult{Err: fmt.Errorf("unsupported batch sub-action: %T", action)}
	}
}

// GetState returns the current observable state for simulation property checking.
func (m Model) GetState() sim.ModelState {
	s := m.Runner.State()
	return sim.ModelState{
		Phase:          string(m.phase()),
		CurrentRound:   s.CurrentRound,
		CurrentModelIx: s.CurrentModelIx,
		RoundResults:   s.RoundResults,
		RoundSummaries: s.RoundSummaries,
		DiscoveryTurns: s.DiscoveryTurns,
		SessionDir:     s.SessionDir,
		Topic:          s.Topic,
		Err:            s.Err,
	}
}
