package jsonrpc

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/preset"
	"github.com/iota-uz/warroom/internal/prompt"
	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"
	"github.com/iota-uz/warroom/internal/web"
)

// SessionOpts configures the session behavior.
type SessionOpts struct {
	CheapMode bool
}

// configPricingAdapter implements debate.PricingProvider using config.ModelPricing.
type configPricingAdapter struct{}

func (configPricingAdapter) PriceForModel(modelID string) (float64, float64) {
	if p, ok := config.ModelPricing[modelID]; ok {
		return p[0], p[1]
	}
	return 2.0, 10.0
}

// Session manages a single debate session over JSON-RPC.
type Session struct {
	server *Server
	opts   SessionOpts

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{} // closed when eventLoop exits

	// Channels for communicating with the event loop.
	// Recreated on each Initialize call to avoid cross-session races.
	topicCh  chan string
	answerCh chan answerMsg
}

type answerMsg struct {
	ToolCallID string
	Answer     string
}

func newSession(server *Server, opts SessionOpts) *Session {
	return &Session{
		server: server,
		opts:   opts,
	}
}

// Initialize sets up the debate runner and starts the event loop.
func (s *Session) Initialize(ctx context.Context, topic, presetID string, noDiscovery, cheap bool) (web.StateSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Cancel and wait for any previous session goroutine to exit.
	if s.cancel != nil {
		s.cancel()
	}
	if s.done != nil {
		<-s.done
	}

	if cheap || s.opts.CheapMode {
		config.ApplyCheapMode()
	}

	provider := openrouter.NewProvider()

	pid := preset.PresetID(presetID)
	p := preset.Get(pid)
	if p == nil {
		p = preset.Get(preset.Strategy)
	}

	pipeline := prompt.BuildPipeline(prompt.PipelineOpts{
		Preset:       p,
		NoDiscovery:  noDiscovery,
		InitialTopic: topic,
	})
	agents := prompt.BuildAgentSet(p)

	basePath := web.SessionsBasePath()
	fs := sim.OSFS{}
	clock := sim.WallClock{}
	sw := session.NewWriter(fs, clock, basePath)

	state := debate.NewState()
	state.Cost.Pricing = configPricingAdapter{}
	state.Cost.ModelIDLookup = func(k string) string { return config.Models[k] }
	if topic != "" {
		state.Topic = topic
	}

	runner := debate.NewRunner(pipeline, debate.RunConfig{
		Provider: provider,
		Agents:   agents,
		Session:  sw,
		Loader: session.DefaultLoader{
			FS:     fs,
			Getenv: os.Getenv,
			Getwd:  os.Getwd,
		},
		Tools: nil,
		State: state,
	})

	// Build initial snapshot.
	state.Mu().RLock()
	snap := web.SnapshotFromState(state)
	state.Mu().RUnlock()

	// Recreate channels to ensure clean state (no stale data from previous session).
	s.topicCh = make(chan string, 1)
	s.answerCh = make(chan answerMsg, 1)

	// Start the event loop in a goroutine.
	// Capture runner as a local variable to avoid races on s.runner.
	loopCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.done = make(chan struct{})
	go func() {
		defer close(s.done)
		s.eventLoop(loopCtx, runner, topic)
	}()

	return snap, nil
}

// SubmitTopic sends a topic to the event loop.
// Returns an error if the event loop is not ready to receive.
func (s *Session) SubmitTopic(topic string) error {
	select {
	case s.topicCh <- strings.TrimSpace(topic):
		return nil
	default:
		return fmt.Errorf("topic already submitted or session not waiting for topic")
	}
}

// AnswerUser sends an answer to the event loop.
// Returns an error if the event loop is not ready to receive.
func (s *Session) AnswerUser(toolCallID, answer string) error {
	select {
	case s.answerCh <- answerMsg{ToolCallID: toolCallID, Answer: answer}:
		return nil
	default:
		return fmt.Errorf("answer not expected or already submitted")
	}
}

// GetConfig returns the configuration data.
func (s *Session) GetConfig() map[string]any {
	models := make([]map[string]string, 0, len(config.Models))
	keys := make([]string, 0, len(config.Models))
	for k := range config.Models {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		models = append(models, map[string]string{
			"key":     k,
			"modelID": config.Models[k],
		})
	}

	presets := make([]map[string]string, 0)
	for _, p := range preset.All() {
		presets = append(presets, map[string]string{
			"id":          string(p.ID),
			"name":        p.Name,
			"description": p.Description,
		})
	}

	hasKey := config.APIKey(os.Getenv) != ""
	return map[string]any{
		"models":    models,
		"presets":   presets,
		"hasAPIKey": hasKey,
	}
}

// ListSessions returns a list of available sessions.
func (s *Session) ListSessions() []map[string]string {
	basePath := web.SessionsBasePath()
	entries, err := os.ReadDir(basePath)
	if err != nil {
		return []map[string]string{}
	}

	fs := sim.OSFS{}
	sessions := make([]map[string]string, 0)
	for _, e := range entries {
		if !e.IsDir() || e.Name() == "latest" {
			continue
		}
		dir := filepath.Join(basePath, e.Name())

		if sd := session.LoadSessionData(dir, fs); sd != nil {
			sessions = append(sessions, map[string]string{
				"id":        sd.ID,
				"topic":     sd.Topic,
				"status":    sd.Status,
				"createdAt": sd.CreatedAt.Format("2006-01-02T15:04:05Z"),
			})
			continue
		}

		topic, _, _, _, _, resumeRound, loadErr := session.LoadState(dir, fs)
		status := "in_progress"
		if loadErr != nil {
			status = "error"
		} else if resumeRound >= 6 {
			status = "complete"
		}
		sessions = append(sessions, map[string]string{
			"id":     e.Name(),
			"topic":  topic,
			"status": status,
		})
	}

	sort.Slice(sessions, func(i, j int) bool {
		ci, cj := sessions[i]["createdAt"], sessions[j]["createdAt"]
		if ci != "" && cj != "" {
			return ci > cj
		}
		return sessions[i]["id"] > sessions[j]["id"]
	})
	return sessions
}

// GetSession returns session details by ID.
func (s *Session) GetSession(id string) (any, error) {
	if id == "" || strings.Contains(id, "/") || strings.Contains(id, "..") || id == "." {
		return nil, &Error{Code: CodeInvalidParams, Message: "invalid session id"}
	}
	basePath := web.SessionsBasePath()
	dir := filepath.Join(basePath, id)
	fs := sim.OSFS{}

	if sd := session.LoadSessionData(dir, fs); sd != nil {
		return sd, nil
	}

	topic, _, _, history, summaries, resumeRound, err := session.LoadState(dir, fs)
	if err != nil {
		return nil, &Error{Code: CodeInternalError, Message: err.Error()}
	}
	status := "in_progress"
	if resumeRound >= 6 {
		status = "complete"
	}
	return map[string]any{
		"id":        id,
		"topic":     topic,
		"status":    status,
		"rounds":    history,
		"summaries": summaries,
	}, nil
}

// Shutdown cancels the running debate session and waits for it to exit.
func (s *Session) Shutdown() {
	s.mu.Lock()
	cancel := s.cancel
	done := s.done
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

// eventLoop drives the debate, sending notifications to the client via JSON-RPC.
// runner is passed as a parameter (not read from s.runner) to avoid data races.
func (s *Session) eventLoop(ctx context.Context, runner *debate.Runner, topic string) {
	// Wait for topic if not provided.
	if topic == "" {
		select {
		case t := <-s.topicCh:
			runner.State().Topic = t
		case <-ctx.Done():
			return
		}
	}

	// Start the runner.
	startedAt := time.Now()
	action := runner.Init()
	s.sendState(runner, startedAt)

	// Main event loop.
	s.driveDebate(ctx, runner, action, startedAt)
}

// driveDebate processes actions from the runner, dispatching them and feeding results back.
func (s *Session) driveDebate(ctx context.Context, runner *debate.Runner, action debate.Action, startedAt time.Time) {
	var prevPhase debate.Phase

	for {
		if ctx.Err() != nil {
			return
		}

		state := runner.State()

		// Phase change notification.
		if state.Phase != prevPhase {
			s.server.sendNotification("phaseChange", map[string]string{
				"phase":      string(state.Phase),
				"statusLine": state.StatusLine,
			})
			s.sendState(runner, startedAt)
			prevPhase = state.Phase
		}

		// Terminal states.
		if state.Phase == debate.PhaseComplete {
			s.server.sendNotification("complete", map[string]any{
				"sessionDir": filepath.Base(state.SessionDir),
				"totalCost":  state.TotalCost(),
			})
			return
		}
		if state.Phase == debate.PhaseError {
			errMsg := "unknown error"
			if state.Err != nil {
				errMsg = state.Err.Error()
			}
			s.server.sendNotification("error", map[string]string{"message": errMsg})
			return
		}

		// Handle actions.
		switch a := action.(type) {
		case debate.NoneAction:
			// NoneAction means the runner is waiting for external input.
			// In the stdio case, just wait for context cancellation — the client
			// sends input via SubmitTopic/AnswerUser which goes through the runner.
			<-ctx.Done()
			return

		case debate.AskUserAction:
			s.server.sendNotification("askUser", web.AskUserData{
				ToolCallID: a.ToolCallID,
				ArgsJSON:   a.ArgsJSON,
			})
			answer := s.waitForAnswer(ctx, a.ToolCallID)
			if ctx.Err() != nil {
				return
			}
			action = runner.Handle(debate.UserAnswerResult{
				ToolCallID: a.ToolCallID,
				Answer:     answer,
				Cancelled:  answer == "",
			})
			continue

		default:
			// Dispatch asynchronously with streaming.
			resultCh := make(chan debate.Result, 1)
			eventCh := make(chan debate.StreamEvent, 32)
			go func() {
				result := web.DispatchAction(ctx, action, runner.Config(), runner.State(), eventCh)
				close(eventCh)
				resultCh <- result
			}()

			dispatching := true
			for dispatching {
				select {
				case ev, ok := <-eventCh:
					if !ok {
						eventCh = nil
						continue
					}
					switch ev.Type {
					case debate.StreamContentChunk:
						s.updateActivityExcerpt(runner, ev.ModelKey, ev.Content)
						s.server.sendNotification("stream", web.StreamData{
							ModelKey:   ev.ModelKey,
							Excerpt:    web.TruncateExcerpt(ev.Content, 200),
							CharCount:  len(ev.Content),
							StreamType: "content",
						})
					case debate.StreamToolStart:
						s.server.sendNotification("stream", web.StreamData{
							ModelKey:   ev.ModelKey,
							StreamType: "tool",
						})
					}

				case result := <-resultCh:
					prevRound := state.CurrentRound
					action = runner.Handle(result)
					s.sendState(runner, startedAt)

					newState := runner.State()
					if newState.CurrentRound > prevRound || (newState.Phase == debate.PhaseRoundSummary && prevPhase == debate.PhaseRound) {
						summary := ""
						if sm, ok := newState.RoundSummaries[prevRound]; ok {
							summary = sm
						}
						s.server.sendNotification("roundComplete", web.RoundCompleteData{
							Round:   prevRound,
							Results: newState.RoundResults[prevRound],
							Summary: summary,
						})
					}
					dispatching = false

				case <-ctx.Done():
					return
				}
			}
			continue
		}
	}
}

// sendState sends a full state snapshot notification.
func (s *Session) sendState(runner *debate.Runner, startedAt time.Time) {
	state := runner.State()
	state.Mu().RLock()
	snap := web.SnapshotFromState(state)
	snap.DiscoveryTurn = state.DiscoveryTurns
	snap.MaxDiscoveryTurns = state.MaxDiscoveryTurns

	cfg := runner.Config()
	snap.RoundCount = cfg.Agents.RoundCount()
	order := cfg.Agents.SpeakingOrderForRound(state.CurrentRound)
	snap.ModelsTotal = len(order)
	doneSet := make(map[string]struct{})
	for _, a := range state.Activities {
		if a.Round == state.CurrentRound && a.Status == "done" && !a.IsSystem {
			doneSet[a.ModelKey] = struct{}{}
		}
	}
	snap.ModelsDone = len(doneSet)
	state.Mu().RUnlock()

	if !startedAt.IsZero() {
		snap.StartedAtUnix = startedAt.UnixMilli()
	}

	modelKeys := cfg.Agents.SpeakingOrderForRound(0)
	if len(modelKeys) > 0 {
		costs := make(map[string]float64, len(modelKeys))
		lookup := func(k string) string { return config.Models[k] }
		for _, key := range modelKeys {
			c := state.Cost.ModelCost(key, lookup)
			if c > 0 {
				costs[key] = c
			}
		}
		if len(costs) > 0 {
			snap.ModelCosts = costs
		}
	}

	s.server.sendNotification("state", snap)
}

// waitForAnswer blocks until a matching answer arrives or context is cancelled.
func (s *Session) waitForAnswer(ctx context.Context, toolCallID string) string {
	timeout := time.After(5 * time.Minute)
	for {
		select {
		case msg := <-s.answerCh:
			if msg.ToolCallID == toolCallID {
				return msg.Answer
			}
		case <-timeout:
			return ""
		case <-ctx.Done():
			return ""
		}
	}
}

// updateActivityExcerpt finds the last "calling" activity for the given model key
// and updates its excerpt in-place.
func (s *Session) updateActivityExcerpt(runner *debate.Runner, modelKey, content string) {
	state := runner.State()
	state.Mu().Lock()
	defer state.Mu().Unlock()
	for i := len(state.Activities) - 1; i >= 0; i-- {
		a := &state.Activities[i]
		if a.ModelKey == modelKey && a.Status == "calling" {
			a.Excerpt = web.TruncateExcerpt(content, 200)
			a.CharCount = len(content)
			return
		}
	}
}
