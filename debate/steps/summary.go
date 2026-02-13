package steps

import (
	"fmt"

	"github.com/iota-uz/warroom/debate"
)

// SummaryStep generates a summary of the current round's results
// by calling the moderator/summarizer LLM, then persists the summary.
type SummaryStep struct {
	Round     int
	ModelID   string // summarizer model ID
	Prompter  debate.PromptBuilder
	Agents    *debate.AgentSet
	sub       summarySub
}

type summarySub int

const (
	summaryWaitLLM     summarySub = iota // waiting for LLM result
	summaryWaitPersist                   // waiting for persist result
)

// NewSummary creates a SummaryStep for the given round.
func NewSummary(round int, modelID string, prompter debate.PromptBuilder, agents *debate.AgentSet) *SummaryStep {
	return &SummaryStep{
		Round:    round,
		ModelID:  modelID,
		Prompter: prompter,
		Agents:   agents,
	}
}

func (s *SummaryStep) Name() string {
	return fmt.Sprintf("summary-%d", s.Round)
}

func (s *SummaryStep) Init(state *debate.State) debate.Action {
	state.Phase = debate.PhaseRoundSummary
	state.StatusLine = fmt.Sprintf("Generating round %d summary...", s.Round)

	order := s.Agents.SpeakingOrderForRound(s.Round)
	msgs := s.Prompter.SummaryMessages(s.Round, state.RoundResults[s.Round], order)

	s.sub = summaryWaitLLM
	return debate.CallLLMAction{
		ModelID:   s.ModelID,
		Messages:  msgs,
		MaxTokens: 5000,
		Tag:       "summarizer",
	}
}

func (s *SummaryStep) Handle(state *debate.State, result debate.Result) debate.Action {
	switch s.sub {
	case summaryWaitLLM:
		return s.handleLLMResult(state, result)
	case summaryWaitPersist:
		return s.handlePersistResult(state, result)
	default:
		state.SetError(fmt.Errorf("SummaryStep: unexpected sub-state %d", s.sub))
		return debate.ErrorAction{Err: state.Err}
	}
}

func (s *SummaryStep) handleLLMResult(state *debate.State, result debate.Result) debate.Action {
	r, ok := result.(debate.LLMResult)
	if !ok {
		state.SetError(errUnexpectedResult("SummaryStep", result))
		return debate.ErrorAction{Err: state.Err}
	}
	if r.Err != nil {
		// Summaries are non-fatal — log and move on.
		state.Log(fmt.Sprintf("Summary error for round %d: %v", s.Round, r.Err))
		return debate.DoneAction{}
	}

	state.Cost.Record(0, "summarizer", r.PromptTokens, r.CompletionTokens)
	state.RoundSummaries[s.Round] = r.Content
	state.Log(fmt.Sprintf("Round %d summary: %d chars", s.Round, len(r.Content)))
	state.AddSystemActivity(fmt.Sprintf("Round %d summary saved", s.Round))

	s.sub = summaryWaitPersist
	return debate.PersistAction{
		Op: debate.PersistRoundSummary,
		Data: debate.PersistRoundSummaryData{
			Round:   s.Round,
			Summary: r.Content,
		},
	}
}

func (s *SummaryStep) handlePersistResult(state *debate.State, result debate.Result) debate.Action {
	r, ok := result.(debate.PersistResult)
	if !ok {
		state.SetError(errUnexpectedResult("SummaryStep.persist", result))
		return debate.ErrorAction{Err: state.Err}
	}
	if r.Err != nil {
		state.Log(fmt.Sprintf("Warning: failed to persist round %d summary: %v", s.Round, r.Err))
	}
	return debate.DoneAction{}
}
