package steps

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/iota-uz/warroom/debate"
)

// DiscoveryStep implements the multi-turn discovery phase where
// an LLM agent interviews the user to refine the debate topic.
// It supports two tools: ask_user (async, returns to TUI) and
// update_topic (sync, edits the topic brief).
type DiscoveryStep struct {
	ModelID   string
	Prompter  debate.PromptBuilder
	Tools     []debate.ToolSchema // discovery tool schemas (ask_user, update_topic)
	MaxTurns  int

	// Internal state
	pending      []debate.ToolCall    // tool calls awaiting results
	pendingReady map[string]string    // tool call ID -> result (for sync tools)
	askToolID    string               // non-empty when waiting for user answer
}

// NewDiscovery creates a DiscoveryStep.
func NewDiscovery(modelID string, prompter debate.PromptBuilder, tools []debate.ToolSchema, maxTurns int) *DiscoveryStep {
	if maxTurns <= 0 {
		maxTurns = 5
	}
	return &DiscoveryStep{
		ModelID:  modelID,
		Prompter: prompter,
		Tools:    tools,
		MaxTurns: maxTurns,
	}
}

func (s *DiscoveryStep) Name() string { return "discovery" }

func (s *DiscoveryStep) Init(state *debate.State) debate.Action {
	state.Phase = debate.PhaseDiscovery
	state.StatusLine = "Opus interviewing..."
	state.DiscoveryTurns = 0
	state.MaxDiscoveryTurns = s.MaxTurns

	sys := s.Prompter.DiscoverySystemPrompt()
	first := s.Prompter.DiscoveryFirstMessage(state.Topic)

	state.DiscoveryMessages = []debate.DiscoveryMessage{
		{Role: "system", Content: sys},
		{Role: "user", Content: first},
	}

	state.AddModelActivity(-1, "opus", "", "calling")

	return debate.CallDiscoveryAction{
		ModelID:   s.ModelID,
		Messages:  state.DiscoveryMessages,
		Tools:     s.Tools,
		MaxTokens: 2000,
	}
}

func (s *DiscoveryStep) Handle(state *debate.State, result debate.Result) debate.Action {
	switch r := result.(type) {
	case debate.DiscoveryResult:
		return s.handleDiscoveryResult(state, r)
	case debate.UserAnswerResult:
		return s.handleUserAnswer(state, r)
	default:
		state.SetError(errUnexpectedResult("DiscoveryStep", result))
		return debate.ErrorAction{Err: state.Err}
	}
}

func (s *DiscoveryStep) handleDiscoveryResult(state *debate.State, r debate.DiscoveryResult) debate.Action {
	if r.Err != nil {
		state.Log("Discovery error: " + r.Err.Error())
		state.SetError(r.Err)
		return debate.ErrorAction{Err: r.Err}
	}

	state.Cost.Record(0, "opus", r.PromptTokens, r.CompletionTokens)
	state.AddModelActivity(-1, "opus", r.Content, "done")

	if len(r.ToolCalls) == 0 {
		// No tool calls — implicit termination.
		return s.finishDiscovery(state, r.Content)
	}

	// Process tool calls.
	s.pending = r.ToolCalls
	s.pendingReady = make(map[string]string)
	s.askToolID = ""

	// Append assistant message with tool calls.
	state.DiscoveryMessages = append(state.DiscoveryMessages, debate.DiscoveryMessage{
		Role:      "assistant",
		Content:   r.Content,
		ToolCalls: r.ToolCalls,
	})

	return s.dispatchTools(state)
}

func (s *DiscoveryStep) dispatchTools(state *debate.State) debate.Action {
	var askAction *debate.AskUserAction

	for _, tc := range s.pending {
		switch tc.Name {
		case "ask_user":
			var raw struct {
				Questions []json.RawMessage `json:"questions"`
			}
			qCount := 0
			if json.Unmarshal([]byte(tc.Arguments), &raw) == nil {
				qCount = len(raw.Questions)
			}

			state.Phase = debate.PhaseAskUser
			state.StatusLine = "Opus has questions for you..."
			state.Log(fmt.Sprintf("Opus asked %d question(s) (turn %d/%d)", qCount, state.DiscoveryTurns+1, s.MaxTurns))
			state.AddSystemActivity(fmt.Sprintf("Opus asked %d question(s) — turn %d/%d", qCount, state.DiscoveryTurns+1, s.MaxTurns))

			s.askToolID = tc.ID
			askAction = &debate.AskUserAction{
				ToolCallID: tc.ID,
				ArgsJSON:   tc.Arguments,
			}

		case "update_topic":
			s.pendingReady[tc.ID] = s.executeUpdateTopic(state, tc.Arguments)

		default:
			s.pendingReady[tc.ID] = "Tool not supported during discovery: " + tc.Name
		}
	}

	if askAction != nil {
		// If all sync tools are done but we need user input, return the ask action.
		return *askAction
	}

	// All tools resolved synchronously — continue the loop.
	if s.allReady() {
		return s.continueLoop(state)
	}

	return debate.NoneAction{}
}

func (s *DiscoveryStep) handleUserAnswer(state *debate.State, r debate.UserAnswerResult) debate.Action {
	if r.Cancelled {
		state.Log("Discovery cancelled by user.")
		state.Phase = debate.PhaseDiscovery
		state.StatusLine = "Discovery cancelled. Using topic as-is."
		if state.Topic == "" {
			state.Topic = "(default)"
		}
		state.Log("Brief locked (fallback). Starting debate.")
		return debate.DoneAction{}
	}

	state.Log("User answered: " + debate.Trunc(r.Answer, 80))
	s.pendingReady[r.ToolCallID] = r.Answer

	if s.allReady() {
		return s.continueLoop(state)
	}
	return debate.NoneAction{}
}

func (s *DiscoveryStep) executeUpdateTopic(state *debate.State, argsJSON string) string {
	var args struct {
		OldText string `json:"old_text"`
		NewText string `json:"new_text"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return "Error parsing update_topic arguments: " + err.Error()
	}
	if args.OldText == "" {
		state.Topic = args.NewText
		state.Log(fmt.Sprintf("Topic set (%d chars)", len(args.NewText)))
		state.AddSystemActivity(fmt.Sprintf("Topic updated (%d chars)", len(args.NewText)))
		return "Topic updated successfully."
	}
	if !strings.Contains(state.Topic, args.OldText) {
		return "old_text not found in current brief. Current brief:\n\n" + state.Topic
	}
	state.Topic = strings.Replace(state.Topic, args.OldText, args.NewText, 1)
	state.Log(fmt.Sprintf("Topic edited (%d chars)", len(state.Topic)))
	state.AddSystemActivity(fmt.Sprintf("Topic updated (%d chars)", len(state.Topic)))
	return "Topic updated successfully."
}

func (s *DiscoveryStep) allReady() bool {
	for _, tc := range s.pending {
		if _, ok := s.pendingReady[tc.ID]; !ok {
			return false
		}
	}
	return true
}

func (s *DiscoveryStep) continueLoop(state *debate.State) debate.Action {
	// Append tool results to discovery messages.
	for _, tc := range s.pending {
		result := s.pendingReady[tc.ID]
		state.DiscoveryMessages = append(state.DiscoveryMessages, debate.DiscoveryMessage{
			Role:       "tool",
			Content:    result,
			ToolCallID: tc.ID,
		})
	}

	s.pending = nil
	s.pendingReady = nil
	s.askToolID = ""
	state.DiscoveryTurns++

	if state.DiscoveryTurns >= s.MaxTurns {
		state.Log("Discovery turn cap reached. Finalizing brief...")
		state.DiscoveryMessages = append(state.DiscoveryMessages, debate.DiscoveryMessage{
			Role:    "user",
			Content: "You've gathered enough information. Call update_topic now with the final debate brief, then stop.",
		})
		state.Phase = debate.PhaseDiscovery
		state.StatusLine = "Opus finalizing brief..."
		state.AddModelActivity(-1, "opus", "", "calling")
		return debate.CallDiscoveryAction{
			ModelID:   s.ModelID,
			Messages:  state.DiscoveryMessages,
			Tools:     nil, // no tools on final turn
			MaxTokens: 3000,
		}
	}

	state.Phase = debate.PhaseDiscovery
	state.StatusLine = "Opus thinking..."
	state.AddModelActivity(-1, "opus", "", "calling")
	return debate.CallDiscoveryAction{
		ModelID:   s.ModelID,
		Messages:  state.DiscoveryMessages,
		Tools:     s.Tools,
		MaxTokens: 2000,
	}
}

func (s *DiscoveryStep) finishDiscovery(state *debate.State, content string) debate.Action {
	if state.Topic == "" {
		state.Topic = strings.TrimSpace(content)
	}
	state.Log("Brief locked. Starting debate.")
	state.AddSystemActivity("Brief locked. Starting debate.")
	return debate.DoneAction{}
}
