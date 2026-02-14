package web

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/preset"
	"github.com/iota-uz/warroom/internal/prompt"
	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(_ *http.Request) bool { return true },
}

// configPricingAdapter implements debate.PricingProvider using config.ModelPricing.
type configPricingAdapter struct{}

func (configPricingAdapter) PriceForModel(modelID string) (float64, float64) {
	if p, ok := config.ModelPricing[modelID]; ok {
		return p[0], p[1]
	}
	return 2.0, 10.0
}

// debateSession holds all state for a single WebSocket debate.
type debateSession struct {
	runner    *debate.Runner
	conn      *websocket.Conn
	cancel    context.CancelFunc
	opts      Options
	startedAt time.Time

	// Channels for the event loop
	recvCh chan ClientMsg
	sendCh chan ServerMsg
}

// handleWS upgrades to WebSocket and runs a debate session.
func handleWS(w http.ResponseWriter, r *http.Request, opts Options) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade: %v", err)
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	ds := &debateSession{
		conn:   conn,
		cancel: cancel,
		opts:   opts,
		recvCh: make(chan ClientMsg, 16),
		sendCh: make(chan ServerMsg, 64),
	}

	// Parse query params for initial config.
	query := r.URL.Query()
	topic := query.Get("topic")
	presetID := query.Get("preset")
	noDiscovery := query.Get("noDiscovery") == "true" || opts.NoDiscovery

	// Start pumps.
	go ds.readPump(ctx)
	go ds.writePump(ctx)

	// Run the event loop (blocks until done).
	ds.eventLoop(ctx, topic, presetID, noDiscovery)
}

// readPump reads messages from the WebSocket and sends them to recvCh.
func (ds *debateSession) readPump(ctx context.Context) {
	defer ds.cancel()
	defer close(ds.recvCh)
	for {
		_, message, err := ds.conn.ReadMessage()
		if err != nil {
			if !websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				log.Printf("ws read: %v", err)
			}
			return
		}
		var msg ClientMsg
		if err := json.Unmarshal(message, &msg); err != nil {
			log.Printf("ws unmarshal: %v", err)
			continue
		}
		select {
		case ds.recvCh <- msg:
		case <-ctx.Done():
			return
		}
	}
}

// writePump reads messages from sendCh and writes them to the WebSocket.
func (ds *debateSession) writePump(ctx context.Context) {
	defer func() { _ = ds.conn.Close() }()
	for {
		select {
		case msg, ok := <-ds.sendCh:
			if !ok {
				_ = ds.conn.WriteMessage(websocket.CloseMessage, nil)
				return
			}
			data, err := json.Marshal(msg)
			if err != nil {
				log.Printf("ws marshal: %v", err)
				continue
			}
			if err := ds.conn.WriteMessage(websocket.TextMessage, data); err != nil {
				log.Printf("ws write: %v", err)
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

// send queues a server message. Non-blocking: drops if buffer is full.
func (ds *debateSession) send(msg ServerMsg) {
	select {
	case ds.sendCh <- msg:
	default:
		log.Printf("ws send buffer full, dropping message type=%s", msg.Type)
	}
}

// sendState sends a full state snapshot.
func (ds *debateSession) sendState() {
	state := ds.runner.State()

	// Hold read lock while building the snapshot from state fields.
	state.Mu().RLock()
	snap := SnapshotFromState(state)

	// Discovery progress
	snap.DiscoveryTurn = state.DiscoveryTurns
	snap.MaxDiscoveryTurns = state.MaxDiscoveryTurns

	// Round progress
	cfg := ds.runner.Config()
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

	// Timing
	if !ds.startedAt.IsZero() {
		snap.StartedAtUnix = ds.startedAt.UnixMilli()
	}

	// Per-model costs (CostTracker has its own mutex, no state lock needed)
	modelKeys := cfg.Agents.SpeakingOrderForRound(0) // all agent keys from round 0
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

	ds.send(ServerMsg{Type: "state", Data: snap})
}

// eventLoop is the single-threaded event loop that drives the debate.
func (ds *debateSession) eventLoop(ctx context.Context, topic, presetID string, noDiscovery bool) {
	defer close(ds.sendCh)

	// Build the runner.
	if ds.opts.CheapMode {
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

	basePath := SessionsBasePath()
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
	ds.runner = runner

	// Send initial state.
	ds.sendState()

	// If no topic provided, wait for client to submit one.
	if topic == "" {
		ds.waitForTopic(ctx)
		if ctx.Err() != nil {
			return
		}
	}

	// Start the runner.
	ds.startedAt = time.Now()
	action := runner.Init()
	ds.sendState()

	// Main event loop.
	ds.driveDebate(ctx, action)
}

// waitForTopic blocks until the client sends a submit_topic message.
func (ds *debateSession) waitForTopic(ctx context.Context) {
	for {
		select {
		case msg, ok := <-ds.recvCh:
			if !ok {
				return
			}
			if msg.Type == "submit_topic" && strings.TrimSpace(msg.Topic) != "" {
				ds.runner.State().Topic = strings.TrimSpace(msg.Topic)
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

// driveDebate processes actions from the runner, dispatching them and feeding results back.
func (ds *debateSession) driveDebate(ctx context.Context, action debate.Action) {
	var prevPhase debate.Phase

	for {
		if ctx.Err() != nil {
			return
		}

		state := ds.runner.State()

		// Send phase change notifications.
		if state.Phase != prevPhase {
			ds.send(ServerMsg{Type: "phase_change", Data: map[string]string{
				"phase":      string(state.Phase),
				"statusLine": state.StatusLine,
			}})
			ds.sendState()
			prevPhase = state.Phase
		}

		// Terminal states.
		if state.Phase == debate.PhaseComplete {
			ds.send(ServerMsg{Type: "complete", Data: CompleteData{
				SessionDir: filepath.Base(state.SessionDir),
				TotalCost:  state.TotalCost(),
			}})
			return
		}
		if state.Phase == debate.PhaseError {
			errMsg := "unknown error"
			if state.Err != nil {
				errMsg = state.Err.Error()
			}
			ds.send(ServerMsg{Type: "error", Data: ErrorData{Message: errMsg}})
			return
		}

		// Handle special actions.
		switch a := action.(type) {
		case debate.NoneAction:
			// Runner is waiting for external input (e.g., topic).
			// This shouldn't happen in the main loop if we handled topic.
			// Wait for any client message.
			select {
			case _, ok := <-ds.recvCh:
				if !ok {
					return
				}
				// Ignore unexpected messages during NoneAction.
				continue
			case <-ctx.Done():
				return
			}

		case debate.AskUserAction:
			// Send ask_user to client and wait for response.
			ds.send(ServerMsg{Type: "ask_user", Data: AskUserData{
				ToolCallID: a.ToolCallID,
				ArgsJSON:   a.ArgsJSON,
			}})
			// Wait for answer.
			answer := ds.waitForAnswer(ctx, a.ToolCallID)
			if ctx.Err() != nil {
				return
			}
			result := debate.UserAnswerResult{
				ToolCallID: a.ToolCallID,
				Answer:     answer,
				Cancelled:  answer == "",
			}
			action = ds.runner.Handle(result)
			continue

		default:
			// Dispatch the action asynchronously with streaming support.
			resultCh := make(chan debate.Result, 1)
			eventCh := make(chan debate.StreamEvent, 32)
			go func() {
				result := DispatchAction(ctx, action, ds.runner.Config(), ds.runner.State(), eventCh)
				close(eventCh)
				resultCh <- result
			}()

			// Wait for result, stream events, or client messages.
			dispatching := true
			for dispatching {
				select {
				case ev, ok := <-eventCh:
					if !ok {
						// eventCh closed — result will arrive on resultCh next.
						eventCh = nil
						continue
					}
					switch ev.Type {
					case debate.StreamContentChunk:
						// Update activity excerpt in state for consistency.
						ds.updateActivityExcerpt(ev.ModelKey, ev.Content)
						// Send lightweight stream message.
						ds.send(ServerMsg{Type: "stream", Data: StreamData{
							ModelKey:   ev.ModelKey,
							Excerpt:    TruncateExcerpt(ev.Content, 200),
							CharCount:  len(ev.Content),
							StreamType: "content",
						}})
					case debate.StreamToolStart:
						ds.send(ServerMsg{Type: "stream", Data: StreamData{
							ModelKey:   ev.ModelKey,
							StreamType: "tool",
						}})
					}

				case result := <-resultCh:
					// Feed result back to runner.
					prevRound := state.CurrentRound
					action = ds.runner.Handle(result)

					// Send activity updates.
					ds.sendState()

					// Check for round completion.
					newState := ds.runner.State()
					if newState.CurrentRound > prevRound || (newState.Phase == debate.PhaseRoundSummary && prevPhase == debate.PhaseRound) {
						summary := ""
						if s, ok := newState.RoundSummaries[prevRound]; ok {
							summary = s
						}
						ds.send(ServerMsg{Type: "round_complete", Data: RoundCompleteData{
							Round:   prevRound,
							Results: newState.RoundResults[prevRound],
							Summary: summary,
						}})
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

// waitForAnswer blocks until the client sends an answer_user message for the given tool call.
func (ds *debateSession) waitForAnswer(ctx context.Context, toolCallID string) string {
	timeout := time.After(5 * time.Minute)
	for {
		select {
		case msg, ok := <-ds.recvCh:
			if !ok {
				return ""
			}
			if msg.Type == "answer_user" && msg.ToolCallID == toolCallID {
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
// and updates its excerpt in-place. This keeps server-side state consistent with
// what the client sees via stream messages.
func (ds *debateSession) updateActivityExcerpt(modelKey, content string) {
	state := ds.runner.State()
	state.Mu().Lock()
	defer state.Mu().Unlock()
	for i := len(state.Activities) - 1; i >= 0; i-- {
		a := &state.Activities[i]
		if a.ModelKey == modelKey && a.Status == "calling" {
			a.Excerpt = TruncateExcerpt(content, 200)
			a.CharCount = len(content)
			return
		}
	}
}

// TruncateExcerpt returns the last n characters of s, prepended with "…" if truncated.
func TruncateExcerpt(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}
