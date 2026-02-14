package sim

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"sync"

	"github.com/iota-uz/warroom/internal/openrouter"
	openai "github.com/sashabaranov/go-openai"
)

// ScriptedAPI implements openrouter.OpenRouterAPI with deterministic responses.
// Responses are pre-queued per model key. Discovery responses support tool calls.
type ScriptedAPI struct {
	mu sync.Mutex

	// CallResponses maps modelKey → response queue (FIFO).
	CallResponses map[string][]ScriptedResponse

	// DiscoveryResponses is a queue of discovery step results (FIFO).
	DiscoveryResponses []ScriptedDiscoveryResponse

	// CallWithToolsResponses maps modelKey → response queue (FIFO).
	CallWithToolsResponses map[string][]ScriptedResponse

	// FallbackContent is returned when queues are exhausted.
	FallbackContent string

	// CallCount tracks total calls for diagnostics.
	CallCount int

	// ToolPlan optionally provides scripted tool executions for CallWithTools.
	// If nil, CallWithTools returns the next queued response without tool execution.
	ToolPlan ToolPlan

	// Rng is used for deterministic variability in hooks/plans.
	// If nil, tool hooks should avoid randomness.
	Rng *rand.Rand
}

// ToolPlan can emulate the tool loop used by openrouter.CallWithTools.
// It decides which tool calls to execute (and with what args) for a given model/round.
// Returning an empty slice means "no tool calls" and the model should produce a final answer.
type ToolPlan func(modelKey string, roundN int, iter int, rng *rand.Rand) []ToolCallSpec

// ToolCallSpec describes one tool invocation to run through the real ToolExecutor.
type ToolCallSpec struct {
	Name string
	Args map[string]interface{}
	ID   string
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func (s *ScriptedAPI) nextSeed() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Rng == nil {
		return 1
	}
	return s.Rng.Int63()
}

func (s *ScriptedAPI) genModeratorResponse(messages []openrouter.Message) string {
	// Infer intent from the system prompt.
	if len(messages) > 0 {
		sys := strings.ToLower(messages[0].Content)
		switch {
		case strings.Contains(sys, "auto-moderator"):
			return "[AUTO-MODERATOR]: Round was productive. Continue."
		case strings.Contains(sys, "condense the following research"):
			return "Concise brief: (simulated)"
		case strings.Contains(sys, "debate historian"):
			return "[R0|gpt] (simulated excerpt)"
		}
	}
	return "OK"
}

// ScriptedResponse is a single queued response for Call or CallWithTools.
type ScriptedResponse struct {
	Content  string
	Prompt   int
	Complete int
	Err      error
}

// ScriptedDiscoveryResponse is a single queued response for CallDiscoveryStep.
type ScriptedDiscoveryResponse struct {
	Content   string
	ToolCalls []openai.ToolCall
	Prompt    int
	Complete  int
	Err       error
}

// NewScriptedAPI returns a ScriptedAPI ready to be configured.
func NewScriptedAPI() *ScriptedAPI {
	return &ScriptedAPI{
		CallResponses:          make(map[string][]ScriptedResponse),
		CallWithToolsResponses: make(map[string][]ScriptedResponse),
		FallbackContent:        "OK",
	}
}

func (s *ScriptedAPI) Call(modelKey string, messages []openrouter.Message, _ int) (string, int, int, error) {
	// Some model keys are used as internal services; respond based on prompt intent
	// to avoid queue coupling (e.g. moderator is used for both auto-mod and tool summaries).
	switch modelKey {
	case "moderator":
		s.mu.Lock()
		s.CallCount++
		s.mu.Unlock()
		return s.genModeratorResponse(messages), 20, 10, nil
	case "summarizer":
		s.mu.Lock()
		s.CallCount++
		s.mu.Unlock()
		return "Round summary: (simulated)", 50, 25, nil
	case "sonar":
		s.mu.Lock()
		s.CallCount++
		s.mu.Unlock()
		q := "(unknown)"
		for i := len(messages) - 1; i >= 0; i-- {
			if messages[i].Role == "user" {
				q = trunc(messages[i].Content, 140)
				break
			}
		}
		return "Raw research (simulated): " + q, 80, 40, nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.CallCount++

	q := s.CallResponses[modelKey]
	if len(q) > 0 {
		r := q[0]
		s.CallResponses[modelKey] = q[1:]
		return r.Content, r.Prompt, r.Complete, r.Err
	}
	return s.FallbackContent, 10, 10, nil
}

func (s *ScriptedAPI) CallWithResponseFormat(modelKey string, messages []openrouter.Message, maxTokens int, _ interface{}) (string, int, int, error) {
	return s.Call(modelKey, messages, maxTokens)
}

func (s *ScriptedAPI) CallDiscoveryStep(_ []openrouter.DiscoveryMessage, _ []openai.Tool, _ int) (string, []openai.ToolCall, int, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.CallCount++

	if len(s.DiscoveryResponses) > 0 {
		r := s.DiscoveryResponses[0]
		s.DiscoveryResponses = s.DiscoveryResponses[1:]
		return r.Content, r.ToolCalls, r.Prompt, r.Complete, r.Err
	}
	// Default: return text only (implicit termination)
	return "No more discovery responses.", nil, 10, 10, nil
}

func (s *ScriptedAPI) CallWithTools(modelKey string, messages []openrouter.Message, _ int, roundN int, exec openrouter.ToolExecutor, useTools bool, _ *openrouter.CostTracker, recordUsage func(int, string, int, int)) (string, string, error) {
	// Optionally emulate a single tool iteration by calling the real ToolExecutor.
	if useTools && exec != nil && s.ToolPlan != nil && roundN >= 0 && roundN <= 4 {
		seed := s.nextSeed()
		rng := rand.New(rand.NewSource(seed))
		specs := s.ToolPlan(modelKey, roundN, 0, rng)
		if len(specs) > 0 {
			if len(specs) > 3 {
				specs = specs[:3]
			}
			var toolNotes []string
			for _, spec := range specs {
				out, err := exec.ExecuteTool(spec.Name, spec.Args, modelKey, roundN)
				if err != nil {
					out = "Error: " + err.Error()
				}
				toolNotes = append(toolNotes, spec.Name+": "+trunc(strings.TrimSpace(out), 120))
			}
			// Provide minimal evidence tools executed, but keep content stable.
			_ = toolNotes
		}
	}

	// Produce final model output from queue (or fallback) without holding the lock while tools execute.
	s.mu.Lock()
	s.CallCount++
	q := s.CallWithToolsResponses[modelKey]
	var r ScriptedResponse
	var has bool
	if len(q) > 0 {
		r = q[0]
		s.CallWithToolsResponses[modelKey] = q[1:]
		has = true
	}
	s.mu.Unlock()

	if has {
		if recordUsage != nil {
			recordUsage(roundN, modelKey, r.Prompt, r.Complete)
		}
		return r.Content, "", r.Err
	}
	content := fmt.Sprintf("Response from %s", modelKey)
	if recordUsage != nil {
		recordUsage(roundN, modelKey, 10, 10)
	}
	_ = messages
	return content, "", nil
}

// --- Helpers for building scripted debate flows ---

// DefaultDebateResponses returns a ScriptedAPI pre-loaded with enough responses
// for a complete 6-round debate (smoke test + all models in all rounds + summaries + automod).
func DefaultDebateResponses(rng *rand.Rand) *ScriptedAPI {
	api := NewScriptedAPI()
	api.Rng = rng
	api.ToolPlan = DefaultToolPlan

	// Smoke test response (called on "opus")
	api.CallResponses["opus"] = append(api.CallResponses["opus"], ScriptedResponse{
		Content: "OK", Prompt: 5, Complete: 2,
	})

	// Summarizer and moderator responses (multiple rounds)
	for r := 0; r < 5; r++ {
		api.CallResponses["summarizer"] = append(api.CallResponses["summarizer"], ScriptedResponse{
			Content: fmt.Sprintf("Round %d summary: all models contributed.", r), Prompt: 100, Complete: 50,
		})
		api.CallResponses["moderator"] = append(api.CallResponses["moderator"], ScriptedResponse{
			Content: "[AUTO-MODERATOR]: Round was productive. Continue.", Prompt: 100, Complete: 20,
		})
	}

	// Round 0-4: responses for each model.
	// Populate both CallResponses and CallWithToolsResponses since the pipeline
	// may emit either CallLLMAction or CallLLMWithToolsAction depending on
	// whether tool schemas are provided.
	roundModels := [][]string{
		{"gemini", "deepseek", "kimi", "gpt", "opus", "grok"},
		{"kimi", "gpt", "opus", "gemini", "grok", "deepseek"},
		{"deepseek", "grok", "gemini", "kimi", "opus", "gpt"},
		{"opus", "gpt", "grok", "kimi", "gemini", "deepseek"},
		{"gpt", "opus"},
	}
	for r, models := range roundModels {
		for _, m := range models {
			resp := ScriptedResponse{
				Content:  fmt.Sprintf("[%s round %d] Analysis and proposal.", m, r),
				Prompt:   200,
				Complete: 100,
			}
			api.CallResponses[m] = append(api.CallResponses[m], resp)
			api.CallWithToolsResponses[m] = append(api.CallWithToolsResponses[m], resp)
		}
	}

	// Round 5: uses APICallCmd (not CallWithTools) — votes
	round5Models := []string{"gemini", "grok", "kimi", "gpt", "opus", "deepseek"}
	for _, m := range round5Models {
		vote := "YES"
		if rng != nil && rng.Float64() < 0.3 {
			vote = "NO"
		}
		voteJSON, _ := json.Marshal(map[string]interface{}{
			"vote":       vote,
			"confidence": 70 + rng.Intn(30),
			"reasoning":  "Simulated vote",
		})
		api.CallResponses[m] = append(api.CallResponses[m], ScriptedResponse{
			Content: string(voteJSON), Prompt: 100, Complete: 50,
		})
	}

	return api
}

// DefaultToolPlan is a lightweight tool-loop emulation for simulation.
// It runs at most one tool iteration (iter==0) and returns an empty slice afterwards.
func DefaultToolPlan(modelKey string, roundN int, iter int, _ *rand.Rand) []ToolCallSpec {
	if iter != 0 {
		return nil
	}
	var specs []ToolCallSpec
	specs = append(specs, ToolCallSpec{Name: "calculate", Args: map[string]interface{}{"expression": "2+2"}, ID: "tc_calc"})
	if roundN > 0 {
		specs = append(specs, ToolCallSpec{Name: "warroom_recall", Args: map[string]interface{}{"query": "What are the key points so far?"}, ID: "tc_recall"})
	}
	defaultOrder := [][]string{
		{"gemini", "deepseek", "kimi", "gpt", "opus", "grok"},
		{"kimi", "gpt", "opus", "gemini", "grok", "deepseek"},
		{"deepseek", "grok", "gemini", "kimi", "opus", "gpt"},
		{"opus", "gpt", "grok", "kimi", "gemini", "deepseek"},
		{"gpt", "opus"},
		{"gemini", "grok", "kimi", "gpt", "opus", "deepseek"},
	}
	if roundN >= 0 && roundN < len(defaultOrder) {
		order := defaultOrder[roundN]
		if len(order) > 0 && modelKey == order[0] {
			specs = append(specs, ToolCallSpec{Name: "warroom_search", Args: map[string]interface{}{"query": fmt.Sprintf("Round %d baseline data", roundN), "context": "simulation tool-loop"}, ID: "tc_search"})
		}
	}
	return specs
}

// DefaultDiscoveryResponses returns discovery responses that set a topic via update_topic
// then terminate (no more tool calls).
func DefaultDiscoveryResponses() []ScriptedDiscoveryResponse {
	return []ScriptedDiscoveryResponse{
		{
			// Turn 1: call update_topic to set the topic
			ToolCalls: []openai.ToolCall{
				{
					ID:   "tc_1",
					Type: openai.ToolTypeFunction,
					Function: openai.FunctionCall{
						Name:      "update_topic",
						Arguments: `{"old_text":"","new_text":"# Simulation Test Topic\n\nShould we adopt microservices?\n\n## Constraints\n- Budget: $100k\n- Timeline: 6 months"}`,
					},
				},
			},
			Prompt: 50, Complete: 30,
		},
		{
			// Turn 2: no tool calls → implicit termination
			Content: "The topic has been set. Let's begin the debate.",
			Prompt:  30, Complete: 20,
		},
	}
}
