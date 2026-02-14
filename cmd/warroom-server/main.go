package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/keychain"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/preset"
	"github.com/iota-uz/warroom/internal/prompt"
	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"

	"golang.org/x/net/websocket"
)

// --- WebSocket message protocol ---

// ClientMessage is a message from the Electron frontend.
type ClientMessage struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data,omitempty"`
}

// ServerMessage is a message to the Electron frontend.
type ServerMessage struct {
	Type string      `json:"type"`
	Data interface{} `json:"data,omitempty"`
}

// StateSnapshot is the full state sent to the frontend on each update.
type StateSnapshot struct {
	Phase          string            `json:"phase"`
	Topic          string            `json:"topic"`
	SessionDir     string            `json:"sessionDir"`
	CurrentRound   int               `json:"currentRound"`
	CurrentModelIx int               `json:"currentModelIx"`
	StatusLine     string            `json:"statusLine"`
	Error          string            `json:"error,omitempty"`
	Activities     []ActivityJSON    `json:"activities"`
	LogLines       []string          `json:"logLines"`
	TotalCost      float64           `json:"totalCost"`
	PromptTokens   int               `json:"promptTokens"`
	CompletionTok  int               `json:"completionTokens"`
	Elapsed        float64           `json:"elapsed"`
	CheapMode      bool              `json:"cheapMode"`
	Models         []ModelStatusJSON `json:"models"`
	Rounds         []RoundStatusJSON `json:"rounds"`
	DiscoveryTurns int               `json:"discoveryTurns"`
	MaxDiscTurns   int               `json:"maxDiscoveryTurns"`
}

// ActivityJSON is a JSON-safe activity entry.
type ActivityJSON struct {
	Round     int    `json:"round"`
	ModelKey  string `json:"modelKey"`
	Codename  string `json:"codename"`
	RoundName string `json:"roundName"`
	CharCount int    `json:"charCount"`
	Excerpt   string `json:"excerpt"`
	Status    string `json:"status"`
	IsSystem  bool   `json:"isSystem"`
	Label     string `json:"label"`
}

// ModelStatusJSON is per-model status.
type ModelStatusJSON struct {
	Key      string  `json:"key"`
	ModelID  string  `json:"modelId"`
	Color    string  `json:"color"`
	Codename string  `json:"codename"`
	Status   string  `json:"status"`
	Cost     float64 `json:"cost"`
}

// RoundStatusJSON is per-round status.
type RoundStatusJSON struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// AskUserJSON is sent when discovery needs user input.
type AskUserJSON struct {
	ToolCallID string     `json:"toolCallId"`
	Questions  []AskQJSON `json:"questions"`
}

type AskQJSON struct {
	Question    string       `json:"question"`
	Header      string       `json:"header"`
	Options     []AskOptJSON `json:"options"`
	MultiSelect bool         `json:"multiSelect"`
}

type AskOptJSON struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

// --- Server ---

type server struct {
	mu        sync.Mutex
	runner    *debate.Runner
	agents    *debate.AgentSet
	env       *sim.Env
	cheapMode bool
	presetObj *preset.Preset
	startTime time.Time
	sw        *session.Writer
	conn      *websocket.Conn

	// Pending ask_user state.
	askToolID string
}

func main() {
	port := os.Getenv("WARROOM_PORT")
	if port == "" {
		port = "0" // auto-assign
	}

	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	actualPort := ln.Addr().(*net.TCPAddr).Port
	// Print the port for Electron to read from stdout.
	fmt.Println(actualPort)

	mux := http.NewServeMux()
	mux.Handle("/ws", websocket.Handler(handleWS))

	httpServer := &http.Server{Handler: mux}

	go func() {
		if err := httpServer.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatalf("serve: %v", err)
		}
	}()

	// Wait for interrupt.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}

func handleWS(ws *websocket.Conn) {
	s := &server{
		conn:      ws,
		startTime: time.Now(),
	}

	// Send initial handshake.
	s.send(ServerMessage{Type: "hello", Data: map[string]interface{}{
		"version": "1.0",
		"models":  modelList(),
		"presets": presetList(),
	}})

	// Read messages from frontend.
	for {
		var raw string
		if err := websocket.Message.Receive(ws, &raw); err != nil {
			return // connection closed
		}

		var msg ClientMessage
		if err := json.Unmarshal([]byte(raw), &msg); err != nil {
			s.send(ServerMessage{Type: "error", Data: "invalid JSON"})
			continue
		}

		s.handleMessage(msg)
	}
}

func (s *server) handleMessage(msg ClientMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch msg.Type {
	case "start":
		s.handleStart(msg.Data)
	case "set_api_key":
		s.handleSetAPIKey(msg.Data)
	case "set_topic":
		s.handleSetTopic(msg.Data)
	case "ask_answer":
		s.handleAskAnswer(msg.Data)
	case "get_state":
		s.sendState()
	}
}

func (s *server) handleStart(data json.RawMessage) {
	var opts struct {
		Preset      string `json:"preset"`
		CheapMode   bool   `json:"cheapMode"`
		NoDiscovery bool   `json:"noDiscovery"`
		TopicFile   string `json:"topicFile"`
		Resume      string `json:"resume"`
		Topic       string `json:"topic"`
	}
	if data != nil {
		_ = json.Unmarshal(data, &opts)
	}

	if opts.CheapMode {
		config.ApplyCheapMode()
	}
	s.cheapMode = opts.CheapMode

	api := openrouter.NewLiveAPI()
	provider := openrouter.NewAPIBridge(api)
	s.env = sim.NewLiveEnv(api, provider)

	p := preset.Get(preset.PresetID(opts.Preset))
	if p == nil {
		p = preset.Get(preset.Strategy)
	}
	s.presetObj = p

	// Check API key.
	if config.APIKey(s.env.Getenv) == "" {
		s.send(ServerMessage{Type: "need_api_key"})
		return
	}

	s.initRunner(opts.NoDiscovery, opts.TopicFile, opts.Resume, opts.Topic)
}

func (s *server) handleSetAPIKey(data json.RawMessage) {
	var payload struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || payload.Key == "" {
		s.send(ServerMessage{Type: "error", Data: "invalid API key"})
		return
	}

	if err := keychain.StoreOpenRouterAPIKey(payload.Key); err != nil {
		s.send(ServerMessage{Type: "error", Data: fmt.Sprintf("store key: %v", err)})
		return
	}

	s.send(ServerMessage{Type: "api_key_stored"})

	// If runner not started, start now.
	if s.runner == nil {
		s.initRunner(false, "", "", "")
	}
}

func (s *server) handleSetTopic(data json.RawMessage) {
	var payload struct {
		Topic string `json:"topic"`
	}
	if err := json.Unmarshal(data, &payload); err != nil || payload.Topic == "" {
		s.send(ServerMessage{Type: "error", Data: "invalid topic"})
		return
	}

	if s.runner == nil {
		return
	}

	s.runner.State().Topic = strings.TrimSpace(payload.Topic)
	action := s.runner.Init()
	s.dispatchAction(action)
}

func (s *server) handleAskAnswer(data json.RawMessage) {
	var payload struct {
		Answers   []AskAnswerJSON `json:"answers"`
		Cancelled bool            `json:"cancelled"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		s.send(ServerMessage{Type: "error", Data: "invalid answer"})
		return
	}

	if s.runner == nil || s.askToolID == "" {
		return
	}

	answerText := formatAnswersFromJSON(payload.Answers)
	toolID := s.askToolID
	s.askToolID = ""

	action := s.runner.Handle(debate.UserAnswerResult{
		ToolCallID: toolID,
		Answer:     answerText,
		Cancelled:  payload.Cancelled,
	})
	s.dispatchAction(action)
}

type AskAnswerJSON struct {
	Selected []int   `json:"selected"`
	Custom   *string `json:"custom,omitempty"`
}

func formatAnswersFromJSON(answers []AskAnswerJSON) string {
	var parts []string
	for _, ans := range answers {
		var p []string
		for _, idx := range ans.Selected {
			p = append(p, fmt.Sprintf("option_%d", idx))
		}
		if ans.Custom != nil && *ans.Custom != "" {
			p = append(p, *ans.Custom)
		}
		parts = append(parts, strings.Join(p, ", "))
	}
	return strings.Join(parts, "\n")
}

func (s *server) initRunner(noDiscovery bool, topicFile, resumeSession, initialTopic string) {
	pipeline := prompt.BuildPipeline(prompt.PipelineOpts{
		Preset:        s.presetObj,
		NoDiscovery:   noDiscovery,
		TopicFilePath: topicFile,
		ResumeSession: resumeSession,
		InitialTopic:  initialTopic,
	})
	agents := prompt.BuildAgentSet(s.presetObj)
	s.agents = agents

	basePath := s.env.Getenv("WARROOM_DIR")
	if basePath == "" {
		if cwd, err := s.env.Getwd(); err == nil && cwd != "" {
			basePath = filepath.Join(cwd, "sessions")
		} else {
			basePath = "sessions"
		}
	}
	s.sw = session.NewWriter(s.env.FS, s.env.Clock, basePath)

	state := debate.NewState()
	if initialTopic != "" {
		state.Topic = initialTopic
	}

	s.runner = debate.NewRunner(pipeline, debate.RunConfig{
		Provider: s.env.Provider,
		Agents:   agents,
		Session:  s.sw,
		Loader:   session.DefaultLoader{FS: s.env.FS, Getenv: s.env.Getenv, Getwd: s.env.Getwd},
		State:    state,
	})

	s.startTime = time.Now()

	// Check if topic is needed.
	if state.Topic == "" && topicFile == "" && resumeSession == "" {
		s.send(ServerMessage{Type: "need_topic"})
		s.sendState()
		return
	}

	action := s.runner.Init()
	s.dispatchAction(action)
}

func (s *server) dispatchAction(action debate.Action) {
	// Check for ask_user intercept.
	if ask, ok := action.(debate.AskUserAction); ok {
		s.askToolID = ask.ToolCallID
		var input struct {
			Questions []AskQJSON `json:"questions"`
		}
		_ = json.Unmarshal([]byte(ask.ArgsJSON), &input)
		s.send(ServerMessage{Type: "ask_user", Data: AskUserJSON{
			ToolCallID: ask.ToolCallID,
			Questions:  input.Questions,
		}})
		s.sendState()
		return
	}

	// Dispatch async.
	go func() {
		result := s.executeAction(action)
		if result == nil {
			return
		}

		s.mu.Lock()
		defer s.mu.Unlock()

		nextAction := s.runner.Handle(result)
		s.sendState()
		s.dispatchAction(nextAction)
	}()

	s.sendState()
}

func (s *server) executeAction(action debate.Action) debate.Result {
	switch a := action.(type) {
	case debate.NoneAction:
		return nil
	case debate.CallLLMAction:
		provider := s.runner.Config().Provider
		cr, err := provider.Call(context.Background(), a.ModelID, a.Messages, a.MaxTokens)
		return debate.LLMResult{
			Content:          cr.Content,
			Reasoning:        cr.Reasoning,
			PromptTokens:     cr.PromptTokens,
			CompletionTokens: cr.CompletionTokens,
			Err:              err,
		}
	case debate.CallLLMWithToolsAction:
		cfg := s.runner.Config()
		state := s.runner.State()
		return debate.ExecuteToolLoop(context.Background(), cfg.Provider, a, cfg.Tools, state)
	case debate.CallDiscoveryAction:
		provider := s.runner.Config().Provider
		tcr, err := provider.CallDiscovery(context.Background(), a.ModelID, a.Messages, a.MaxTokens, a.Tools)
		return debate.DiscoveryResult{
			Content:          tcr.Content,
			ToolCalls:        tcr.ToolCalls,
			PromptTokens:     tcr.PromptTokens,
			CompletionTokens: tcr.CompletionTokens,
			Err:              err,
		}
	case debate.PersistAction:
		cfg := s.runner.Config()
		state := s.runner.State()
		return debate.ExecutePersist(a, cfg.Session, state, cfg.Agents)
	case debate.LoadFileAction:
		b, err := s.env.FS.ReadFile(a.FilePath)
		var content string
		if err == nil {
			content = strings.TrimSpace(string(b))
		}
		return debate.FileResult{Content: content, Err: err}
	case debate.LoadSessionAction:
		loader := s.runner.Config().Loader
		if loader == nil {
			return debate.SessionResult{Err: fmt.Errorf("no session loader")}
		}
		dir, topic, master, reverse, hist, sums, resumeRound, err := loader.Load(a.SessionID)
		return debate.SessionResult{
			SessionDir:  dir,
			Topic:       topic,
			MasterMap:   master,
			ReverseMap:  reverse,
			History:     hist,
			Summaries:   sums,
			ResumeRound: resumeRound,
			Err:         err,
		}
	case debate.BatchAction:
		cfg := s.runner.Config()
		state := s.runner.State()
		results := make([]debate.Result, len(a.Actions))
		var wg sync.WaitGroup
		for i, sub := range a.Actions {
			wg.Add(1)
			go func(idx int, act debate.Action) {
				defer wg.Done()
				results[idx] = s.executeAction(act)
			}(i, sub)
		}
		wg.Wait()
		_ = cfg  // suppress unused warning
		_ = state
		return debate.BatchResult{Results: results}
	case debate.ErrorAction:
		s.runner.State().SetError(a.Err)
		return debate.PersistResult{}
	default:
		return nil
	}
}

func (s *server) sendState() {
	if s.runner == nil {
		s.send(ServerMessage{Type: "state", Data: StateSnapshot{
			Phase:      "init",
			StatusLine: "Waiting for configuration...",
		}})
		return
	}

	state := s.runner.State()
	snap := StateSnapshot{
		Phase:          string(state.Phase),
		Topic:          state.Topic,
		SessionDir:     state.SessionDir,
		CurrentRound:   state.CurrentRound,
		CurrentModelIx: state.CurrentModelIx,
		StatusLine:     state.StatusLine,
		CheapMode:      s.cheapMode,
		LogLines:       state.LogLines,
		Elapsed:        time.Since(s.startTime).Seconds(),
		DiscoveryTurns: state.DiscoveryTurns,
		MaxDiscTurns:   state.MaxDiscoveryTurns,
	}

	if state.Err != nil {
		snap.Error = state.Err.Error()
	}

	if state.Cost != nil {
		snap.TotalCost = state.Cost.TotalCost()
		snap.PromptTokens = state.Cost.PromptTokens()
		snap.CompletionTok = state.Cost.CompletionTokens()
	}

	// Activities.
	for _, a := range state.Activities {
		codename := a.ModelKey
		if state.Anon != nil {
			codename = state.Anon.GetCodename(a.ModelKey)
		}
		roundName := ""
		if s.agents != nil {
			roundName = s.agents.RoundName(a.Round)
		}
		snap.Activities = append(snap.Activities, ActivityJSON{
			Round:     a.Round,
			ModelKey:  a.ModelKey,
			Codename:  codename,
			RoundName: roundName,
			CharCount: a.CharCount,
			Excerpt:   a.Excerpt,
			Status:    a.Status,
			IsSystem:  a.IsSystem,
			Label:     a.Label,
		})
	}

	// Models.
	if s.agents != nil {
		order := s.agents.SpeakingOrderForRound(0)
		for _, key := range order {
			codename := key
			if state.Anon != nil {
				codename = state.Anon.GetCodename(key)
			}
			modelID := ""
			if s.agents != nil {
				modelID = s.agents.ModelID(key)
			}
			snap.Models = append(snap.Models, ModelStatusJSON{
				Key:      key,
				ModelID:  modelID,
				Color:    config.ModelColors[key],
				Codename: codename,
				Status:   modelStatus(state, s.agents, key),
				Cost:     modelCost(state, s.agents, key),
			})
		}
	}

	// Rounds.
	if s.agents != nil {
		for r := 0; r < s.agents.RoundCount(); r++ {
			status := "pending"
			if r < state.CurrentRound {
				status = "done"
			} else if r == state.CurrentRound && (state.Phase == debate.PhaseRound || state.Phase == debate.PhaseRoundSummary || state.Phase == debate.PhaseRoundAutoMod) {
				status = "active"
			}
			snap.Rounds = append(snap.Rounds, RoundStatusJSON{
				Index:  r,
				Name:   s.agents.RoundName(r),
				Status: status,
			})
		}
	}

	s.send(ServerMessage{Type: "state", Data: snap})
}

func (s *server) send(msg ServerMessage) {
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	_ = websocket.Message.Send(s.conn, string(data))
}

// --- Helpers ---

func modelStatus(state *debate.State, agents *debate.AgentSet, key string) string {
	phase := state.Phase
	if phase == debate.PhaseComplete {
		return "done"
	}
	if phase != debate.PhaseRound && phase != debate.PhaseRoundSummary && phase != debate.PhaseRoundAutoMod {
		return "waiting"
	}
	if agents != nil {
		order := agents.SpeakingOrderForRound(state.CurrentRound)
		for i, k := range order {
			if k == key {
				if i < state.CurrentModelIx {
					return "done"
				}
				if i == state.CurrentModelIx && phase == debate.PhaseRound {
					return "calling"
				}
				return "waiting"
			}
		}
	}
	return "skip"
}

func modelCost(state *debate.State, agents *debate.AgentSet, key string) float64 {
	if state.Cost == nil || agents == nil {
		return 0
	}
	return state.Cost.ModelCost(key, agents.ModelID)
}

func modelList() []map[string]string {
	var list []map[string]string
	for key, id := range config.Models {
		if key == "sonar" || key == "moderator" || key == "summarizer" {
			continue
		}
		list = append(list, map[string]string{
			"key":   key,
			"id":    id,
			"color": config.ModelColors[key],
		})
	}
	return list
}

func presetList() []map[string]string {
	return []map[string]string{
		{"id": "strategy", "name": "Strategy"},
		{"id": "creative", "name": "Creative"},
		{"id": "lifestyle", "name": "Lifestyle"},
		{"id": "polymarket", "name": "Polymarket"},
	}
}
