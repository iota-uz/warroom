package steps

import (
	"fmt"

	"github.com/iota-uz/warroom/debate"
)

// AutoModStep runs the auto-moderator analysis for a round.
// The moderator reviews debate outputs and optionally produces a nudge note.
// This is fire-and-forget — errors are logged but don't stop the debate.
type AutoModStep struct {
	Round    int
	ModelID  string // moderator model ID
	Prompter debate.PromptBuilder
	Agents   *debate.AgentSet
}

// NewAutoMod creates an AutoModStep for the given round.
func NewAutoMod(round int, modelID string, prompter debate.PromptBuilder, agents *debate.AgentSet) *AutoModStep {
	return &AutoModStep{
		Round:    round,
		ModelID:  modelID,
		Prompter: prompter,
		Agents:   agents,
	}
}

func (s *AutoModStep) Name() string {
	return fmt.Sprintf("automod-%d", s.Round)
}

func (s *AutoModStep) Init(state *debate.State) debate.Action {
	state.Phase = debate.PhaseRoundAutoMod
	state.StatusLine = fmt.Sprintf("Auto-moderator for round %d...", s.Round)

	order := s.Agents.SpeakingOrderForRound(s.Round)
	msgs := s.Prompter.AutoModMessages(s.Round, state.RoundResults[s.Round], order)

	return debate.CallLLMAction{
		ModelID:   s.ModelID,
		Messages:  msgs,
		MaxTokens: 500,
		Tag:       "moderator",
	}
}

func (s *AutoModStep) Handle(state *debate.State, result debate.Result) debate.Action {
	r, ok := result.(debate.LLMResult)
	if !ok {
		state.SetError(errUnexpectedResult("AutoModStep", result))
		return debate.ErrorAction{Err: state.Err}
	}
	if r.Err != nil {
		state.Log(fmt.Sprintf("Auto-mod error for round %d: %v", s.Round, r.Err))
	} else if r.Content != "" {
		state.Log(fmt.Sprintf("Auto-mod round %d: %s", s.Round, debate.Trunc(r.Content, 80)))
	}

	state.Cost.Record(0, "moderator", r.PromptTokens, r.CompletionTokens)
	return debate.DoneAction{}
}
