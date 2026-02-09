package tui

import (
	"path/filepath"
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
	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"
)


// Model is the Bubble Tea TUI model. It serves as a thin frontend adapter:
// all business logic is delegated to the embedded Engine. The Model owns
// only UI-specific state (viewport, text inputs, spinner, layout).
type Model struct {
	// Engine holds all business logic and debate state.
	Engine *engine.Engine

	// Env for filesystem/time access.
	Env *sim.Env

	// UI-only state
	Width          int
	Height         int
	ActivityFeed   viewport.Model
	SpinnerFrame   int
	LiveTicks      bool
	ModelCallStart time.Time
	StartTime      time.Time
	CheapMode      bool

	// Input components (TUI-specific)
	APIKeyInput *textinput.Model
	TopicInput  *textinput.Model
	AskUser     *AskModel

	// Discovery AskUser tracking
	DiscoveryAskToolID string

	// Tool progress channel (nil in sim mode)
	progressCh chan ToolProgressMsg
}

// ModelOpts configures a new Model.
type ModelOpts struct {
	NoDiscovery   bool
	TopicFile     string
	ResumeSession string
	CheapMode     bool

	// API overrides the default LiveAPI (used for cassette replay/recording).
	API openrouter.OpenRouterAPI
	// SkipAPIKeyCheck bypasses engine.PhaseAPIKeySetup (replay mode).
	SkipAPIKeyCheck bool
	// InitialTopic pre-sets the topic directly, bypassing engine.PhaseTopicInput.
	InitialTopic string

	// Engine allows injecting a pre-built engine (for testing/sim).
	// When nil, NewModel creates one from the other options.
	Engine *engine.Engine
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

	if opts.SkipAPIKeyCheck {
		realGetenv := env.Getenv
		env.Getenv = func(key string) string {
			if key == "OPENROUTER_API_KEY" {
				return "replay-mode"
			}
			return realGetenv(key)
		}
	}

	eng := opts.Engine
	if eng == nil {
		eng = buildEngine(api, env, opts)
	}

	return Model{
		Engine:    eng,
		Env:       env,
		StartTime: env.Clock.Now(),
		CheapMode: opts.CheapMode,
		LiveTicks: true,
	}
}

// buildEngine creates an Engine from ModelOpts and Env.
func buildEngine(api openrouter.OpenRouterAPI, env *sim.Env, opts ModelOpts) *engine.Engine {
	basePath := env.Getenv("WARROOM_DIR")
	if basePath == "" {
		cwd, err := env.Getwd()
		if err == nil {
			basePath = filepath.Join(cwd, "sessions")
		} else {
			basePath = "sessions"
		}
	}
	sw := engine.NewDefaultSessionWriter(env.FS, env.Clock, basePath)

	costDetail := debate.NewCostTracker()
	kb := debate.NewKnowledgeBase()
	exec := &debate.Executor{Caller: openrouter.LiveCaller{}, KB: kb, CostTracker: costDetail}
	tools := engine.NewDefaultToolRegistry(exec, func(round int, history map[int]map[string]string) {
		exec.DebateHistory = history
		exec.RoundForRecord = round
	})

	return engine.New(engine.Options{
		API:           api,
		Format:        engine.DefaultFormat{},
		PromptBuilder: engine.DefaultPromptBuilder{},
		Session:       sw,
		SessionLoader: session.DefaultLoader{FS: env.FS, Getenv: env.Getenv, Getwd: env.Getwd},
		Tools:         tools,
		Anon:          debate.NewAnonymizer(),
		Cost:          &openrouter.CostTracker{},
		CostDetail:    costDetail,
		KB:            kb,
		NoDiscovery:   opts.NoDiscovery,
		TopicFilePath: opts.TopicFile,
		ResumeSession: opts.ResumeSession,
		InitialTopic:  opts.InitialTopic,
	})
}

// --- Convenience accessors ---

func (m Model) phase() engine.Phase { return m.Engine.Phase() }

// initMsg is sent by Init so initial setup runs in Update.
type initMsg struct{}

func (m Model) Init() tea.Cmd {
	return func() tea.Msg { return initMsg{} }
}

// --- actionToCmd converts an engine Action to a tea.Cmd ---

func (m *Model) actionToCmd(action engine.Action) tea.Cmd {
	switch a := action.(type) {
	case engine.NoneAction, engine.ErrorAction:
		return nil
	case engine.CallAPIAction:
		return APICallCmd(a.API, a.ModelKey, a.Messages, a.MaxTokens)
	case engine.CallDiscoveryAction:
		return DiscoveryStepCmd(a.API, a.Messages, a.Tools, a.MaxTokens)
	case engine.CallWithToolsAction:
		var cmds []tea.Cmd
		var progressCh chan ToolProgressMsg
		if m.LiveTicks {
			progressCh = make(chan ToolProgressMsg, 4)
			m.progressCh = progressCh
			cmds = append(cmds, listenForProgress(progressCh))
		}
		cmds = append(cmds, CallWithToolsCmd(
			a.API, a.ModelKey, a.Messages, a.MaxTokens, a.Round,
			a.Executor, a.CostTracker, progressCh,
		))
		if m.LiveTicks {
			cmds = append(cmds, spinnerTickCmd())
		}
		return tea.Batch(cmds...)
	case engine.SummarizeRoundAction:
		return summarizeRoundCmd(a.API, a.Round, a.Messages, a.MaxTokens)
	case engine.RunAutoModAction:
		return autoModCmd(a.API, a.Round, a.Messages, a.MaxTokens)
	case engine.LoadSessionAction:
		return LoadResumeCmd(a.SessionID, a.Loader)
	case engine.LoadTopicFileAction:
		return loadTopicFileCmd(a.FilePath, m.Env.FS)
	case engine.AskUserAction:
		askInput, err := parseAskInput(a.ArgsJSON)
		if err != nil {
			m.Engine.SetDiscoveryResult(a.ToolCallID, "Error parsing ask_user arguments: "+err.Error())
			return nil
		}
		askModel := NewAskModel(askInput)
		m.AskUser = &askModel
		m.DiscoveryAskToolID = a.ToolCallID
		return m.AskUser.Init()
	case engine.BatchAction:
		var cmds []tea.Cmd
		for _, sub := range a.Actions {
			if cmd := m.actionToCmd(sub); cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
		return tea.Batch(cmds...)
	}
	return nil
}

// --- Update (thin event adapter) ---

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
		if m.phase() == engine.PhaseRound && m.LiveTicks {
			return m, spinnerTickCmd()
		}
		return m, nil

	case ToolProgressMsg:
		// Update the last "calling" activity entry excerpt.
		activities := m.Engine.Activities()
		if n := len(activities); n > 0 {
			last := &activities[n-1]
			if last.ModelKey == msg.ModelKey && last.Status == "calling" {
				last.Excerpt = msg.ToolName
				m.syncViewport()
			}
		}
		if m.progressCh != nil {
			return m, listenForProgress(m.progressCh)
		}
		return m, nil

	case initMsg:
		if m.StartTime.IsZero() && m.Env != nil && m.Env.Clock != nil {
			m.StartTime = m.Env.Clock.Now()
		}
		hasAPIKey := config.APIKey(m.Env.Getenv) != ""
		action := m.Engine.Init(hasAPIKey)
		if m.Engine.Phase() == engine.PhaseAPIKeySetup {
			ti := textinput.New()
			ti.Placeholder = "Paste your OpenRouter API key (stored in Keychain)"
			ti.EchoMode = textinput.EchoPassword
			ti.EchoCharacter = '•'
			ti.Width = 50
			m.APIKeyInput = &ti
			return m, ti.Focus()
		}
		if m.Engine.Phase() == engine.PhaseTopicInput {
			ti := textinput.New()
			ti.Placeholder = "e.g. Should we adopt microservices or a monolith?"
			ti.Width = 60
			m.TopicInput = &ti
			return m, ti.Focus()
		}
		return m, m.actionToCmd(action)

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if msg.String() == "q" && m.phase() != engine.PhaseAskUser && m.phase() != engine.PhaseAPIKeySetup && m.phase() != engine.PhaseTopicInput {
			return m, tea.Quit
		}
		if m.phase() == engine.PhaseComplete {
			return m, tea.Quit
		}
		if m.phase() == engine.PhaseAskUser && m.AskUser != nil {
			updated, cmd := m.AskUser.Update(msg)
			m.AskUser = &updated
			return m, cmd
		}
		if m.phase() == engine.PhaseAPIKeySetup && m.APIKeyInput != nil {
			switch msg.String() {
			case "enter":
				key := strings.TrimSpace(m.APIKeyInput.Value())
				if key == "" {
					return m, nil
				}
				if err := keychain.StoreOpenRouterAPIKey(key); err != nil {
					// Engine stays in api_key_setup phase
					return m, nil
				}
				m.APIKeyInput = nil
				action := m.Engine.Init(true)
				if m.Engine.Phase() == engine.PhaseTopicInput {
					ti := textinput.New()
					ti.Placeholder = "e.g. Should we adopt microservices or a monolith?"
					ti.Width = 60
					m.TopicInput = &ti
					cmd := m.actionToCmd(action)
					return m, tea.Batch(ti.Focus(), cmd)
				}
				return m, m.actionToCmd(action)
			}
			var cmd tea.Cmd
			*m.APIKeyInput, cmd = m.APIKeyInput.Update(msg)
			return m, cmd
		}
		if m.phase() == engine.PhaseTopicInput && m.TopicInput != nil {
			switch msg.String() {
			case "enter":
				topic := strings.TrimSpace(m.TopicInput.Value())
				if topic == "" {
					return m, nil
				}
				m.TopicInput = nil
				action := m.Engine.HandleTopicInput(topic)
				return m, m.actionToCmd(action)
			}
			var cmd tea.Cmd
			*m.TopicInput, cmd = m.TopicInput.Update(msg)
			return m, cmd
		}
		switch msg.String() {
		case "up", "down", "pgup", "pgdown":
			var cmd tea.Cmd
			m.ActivityFeed, cmd = m.ActivityFeed.Update(msg)
			return m, cmd
		}

	case SessionLoadedMsg:
		action := m.Engine.HandleSessionLoaded(
			msg.SessionDir, msg.Topic, msg.MasterMap, msg.ReverseMap,
			msg.History, msg.Summaries, msg.ResumeRound, msg.Err,
		)
		m.syncViewport()
		return m, m.actionToCmd(action)

	case TopicLoadedMsg:
		action := m.Engine.HandleTopicLoaded(msg.Topic, msg.Err)
		m.syncViewport()
		return m, m.actionToCmd(action)

	case DiscoveryStepResult:
		action := m.Engine.HandleDiscoveryResult(
			msg.Content, msg.ToolCalls, msg.Prompt, msg.Complete, msg.Err,
		)
		m.syncViewport()
		return m, m.actionToCmd(action)

	case AskUserDoneMsg:
		if msg.Output.Cancelled {
			m.AskUser = nil
			m.DiscoveryAskToolID = ""
			action := m.Engine.HandleUserAnswer("", "", true)
			m.syncViewport()
			return m, m.actionToCmd(action)
		}
		answerText := FormatAnswers(m.AskUser.Input(), msg.Output)
		toolID := m.DiscoveryAskToolID
		m.AskUser = nil
		m.DiscoveryAskToolID = ""
		action := m.Engine.HandleUserAnswer(toolID, answerText, false)
		m.syncViewport()
		return m, m.actionToCmd(action)

	case APICallResult:
		if m.phase() == engine.PhaseRound {
			m.ModelCallStart = m.Env.Clock.Now()
		}
		action := m.Engine.HandleAPIResult(msg.ModelKey, msg.Content, msg.Prompt, msg.Complete, msg.Err)
		m.syncViewport()
		return m, m.actionToCmd(action)

	case RoundSummaryDone:
		action := m.Engine.HandleSummaryDone(msg.Round, msg.Summary, msg.Err)
		m.syncViewport()
		return m, m.actionToCmd(action)

	case AutoModDone:
		action := m.Engine.HandleAutoModDone(msg.Round, msg.Note, msg.Err)
		m.syncViewport()
		return m, m.actionToCmd(action)
	}

	return m, nil
}

// View is defined in view.go.

// GetState returns the current observable state for simulation property checking.
func (m Model) GetState() sim.ModelState {
	s := m.Engine.State()
	return sim.ModelState{
		Phase:          string(s.Phase),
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

// --- Helpers ---

// syncViewport updates the viewport content and auto-scrolls to bottom.
func (m *Model) syncViewport() {
	activities := m.Engine.Activities()
	var content string
	if len(activities) > 0 {
		content = m.renderFeedContentFromActivities(m.ActivityFeed.Width, activities)
	} else {
		content = m.renderLogLinesFromEngine(m.ActivityFeed.Width)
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
