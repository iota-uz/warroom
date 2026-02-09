package sim

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"sync"

	"github.com/iota-uz/warroom2/internal/openrouter"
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

func (s *ScriptedAPI) Call(modelKey string, _ []openrouter.Message, _ int) (string, int, int, error) {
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

func (s *ScriptedAPI) CallWithTools(modelKey string, _ []openrouter.Message, _ int, _ int, _ openrouter.ToolExecutor, _ bool, _ *openrouter.CostTracker, recordUsage func(int, string, int, int)) (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.CallCount++

	q := s.CallWithToolsResponses[modelKey]
	if len(q) > 0 {
		r := q[0]
		s.CallWithToolsResponses[modelKey] = q[1:]
		if recordUsage != nil {
			recordUsage(0, modelKey, r.Prompt, r.Complete)
		}
		return r.Content, "", r.Err
	}
	content := fmt.Sprintf("Response from %s", modelKey)
	if recordUsage != nil {
		recordUsage(0, modelKey, 10, 10)
	}
	return content, "", nil
}

// --- Helpers for building scripted debate flows ---

// DefaultDebateResponses returns a ScriptedAPI pre-loaded with enough responses
// for a complete 6-round debate (smoke test + all models in all rounds + summaries + automod).
func DefaultDebateResponses(rng *rand.Rand) *ScriptedAPI {
	api := NewScriptedAPI()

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

	// Round 0-4: use CallWithTools for each model
	roundModels := [][]string{
		{"gemini", "deepseek", "kimi", "gpt", "opus", "grok"},
		{"kimi", "gpt", "opus", "gemini", "grok", "deepseek"},
		{"deepseek", "grok", "gemini", "kimi", "opus", "gpt"},
		{"opus", "gpt", "grok", "kimi", "gemini", "deepseek"},
		{"gpt", "opus"},
	}
	for r, models := range roundModels {
		for _, m := range models {
			api.CallWithToolsResponses[m] = append(api.CallWithToolsResponses[m], ScriptedResponse{
				Content:  fmt.Sprintf("[%s round %d] Analysis and proposal.", m, r),
				Prompt:   200,
				Complete: 100,
			})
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
