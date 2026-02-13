package steps

import (
	"fmt"

	"github.com/iota-uz/warroom/debate"
)

// RoundConfig holds the configuration for a single debate round.
type RoundConfig struct {
	Round       int                // zero-based round index
	Name        string             // display name (e.g. "RESEARCH")
	Order       []string           // model keys in speaking order
	Tools       bool               // whether tools are enabled for this round
	ModelIDs    map[string]string   // model key -> LLM model ID
	MaxTokens   int                // max tokens for each model call
	Prompter    debate.PromptBuilder
	Agents      *debate.AgentSet
	ToolSchemas []debate.ToolSchema // tool schemas when Tools is true
	Parallel    bool               // true if all models can run concurrently (no same-round deps)
}

// RoundStep runs a single debate round where multiple models speak in order.
// For each model it builds prompts, issues an LLM call, stores the result,
// and persists the individual output. After all models have spoken, it persists
// the full round and signals completion.
type RoundStep struct {
	Config  RoundConfig
	modelIx int // index into Config.Order
	sub     roundSub
}

// roundSub tracks the internal sub-state within a single model turn.
type roundSub int

const (
	subWaitLLM          roundSub = iota // waiting for LLM result
	subWaitPersistModel                 // waiting for per-model persist
	subWaitPersistRound                 // waiting for full round persist
	subWaitBatchLLM                     // waiting for parallel LLM results
	subWaitBatchPersist                 // waiting for parallel per-model persists
)

// NewRound creates a RoundStep for the given configuration.
func NewRound(cfg RoundConfig) *RoundStep {
	return &RoundStep{Config: cfg}
}

func (s *RoundStep) Name() string {
	return fmt.Sprintf("round-%d", s.Config.Round)
}

func (s *RoundStep) Init(state *debate.State) debate.Action {
	state.Phase = debate.PhaseRound
	state.CurrentRound = s.Config.Round
	state.CurrentModelIx = 0
	state.StatusLine = fmt.Sprintf("Round %d: %s", s.Config.Round+1, s.Config.Name)

	// Ensure the round results map exists.
	if state.RoundResults[s.Config.Round] == nil {
		state.RoundResults[s.Config.Round] = make(map[string]string)
	}

	s.modelIx = 0
	s.sub = subWaitLLM
	return s.callModel(state)
}

func (s *RoundStep) Handle(state *debate.State, result debate.Result) debate.Action {
	switch s.sub {
	case subWaitLLM:
		return s.handleLLMResult(state, result)
	case subWaitPersistModel:
		return s.handlePersistModel(state, result)
	case subWaitPersistRound:
		return s.handlePersistRound(state, result)
	case subWaitBatchLLM:
		return s.handleBatchLLMResult(state, result)
	case subWaitBatchPersist:
		return s.handleBatchPersist(state, result)
	default:
		state.SetError(fmt.Errorf("RoundStep: unexpected sub-state %d", s.sub))
		return debate.ErrorAction{Err: state.Err}
	}
}

// callModel builds prompts and returns the appropriate LLM call action for the
// current model.
func (s *RoundStep) callModel(state *debate.State) debate.Action {
	if s.modelIx >= len(s.Config.Order) {
		// All models done; persist the full round.
		return s.persistRound(state)
	}

	// Parallel path: dispatch all models at once for eligible rounds.
	if s.modelIx == 0 && s.Config.Parallel {
		return s.callAllModels(state)
	}

	modelKey := s.Config.Order[s.modelIx]
	modelID := s.Config.ModelIDs[modelKey]

	state.CurrentModelIx = s.modelIx
	state.StatusLine = fmt.Sprintf("Round %d: %s (%d/%d) — %s",
		s.Config.Round+1, s.Config.Name, s.modelIx+1, len(s.Config.Order), modelKey)

	// Log a "calling" activity entry.
	state.AddModelActivity(s.Config.Round, modelKey, "", "calling")

	ctx := debate.PromptContext{
		Topic:          state.Topic,
		CurrentModelIx: s.modelIx,
		RoundResults:   state.RoundResults,
		RoundSummaries: state.RoundSummaries,
		Codenames:      state.Anon.MasterMap,
		Agents:         s.Config.Agents,
	}

	system := s.Config.Prompter.SystemPrompt(modelKey, s.Config.Round, ctx)
	user := s.Config.Prompter.RoundPrompt(modelKey, s.Config.Round, ctx)

	msgs := []debate.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}

	s.sub = subWaitLLM

	if s.Config.Tools && len(s.Config.ToolSchemas) > 0 {
		return debate.CallLLMWithToolsAction{
			ModelID:   modelID,
			Messages:  msgs,
			MaxTokens: s.Config.MaxTokens,
			Tools:     s.Config.ToolSchemas,
			Tag:       modelKey,
		}
	}
	return debate.CallLLMAction{
		ModelID:   modelID,
		Messages:  msgs,
		MaxTokens: s.Config.MaxTokens,
		Tag:       modelKey,
	}
}

func (s *RoundStep) handleLLMResult(state *debate.State, result debate.Result) debate.Action {
	var content, reasoning string
	var promptTokens, completionTokens int
	var err error

	switch r := result.(type) {
	case debate.LLMResult:
		content, reasoning = r.Content, r.Reasoning
		promptTokens, completionTokens = r.PromptTokens, r.CompletionTokens
		err = r.Err
	case debate.LLMWithToolsResult:
		content, reasoning = r.Content, r.Reasoning
		promptTokens, completionTokens = r.PromptTokens, r.CompletionTokens
		err = r.Err
	default:
		state.SetError(errUnexpectedResult("RoundStep", result))
		return debate.ErrorAction{Err: state.Err}
	}

	modelKey := s.Config.Order[s.modelIx]

	if err != nil {
		// Skip failed models — log the error and advance to the next model.
		state.Log(fmt.Sprintf("Round %d — %s: error (skipped): %v", s.Config.Round, modelKey, err))
		state.AddModelActivity(s.Config.Round, modelKey, err.Error(), "error")
		s.modelIx++
		return s.callModel(state)
	}

	// Store result.
	state.RoundResults[s.Config.Round][modelKey] = content
	state.AddModelActivity(s.Config.Round, modelKey, content, "done")

	// Track cost.
	state.Cost.Record(s.Config.Round, modelKey, promptTokens, completionTokens)
	state.Log(fmt.Sprintf("Round %d — %s: %d chars, %d+%d tokens",
		s.Config.Round, modelKey, len(content), promptTokens, completionTokens))

	// Persist individual model output.
	s.sub = subWaitPersistModel
	return debate.PersistAction{
		Op: debate.PersistRoundModel,
		Data: debate.PersistRoundModelData{
			Round:     s.Config.Round,
			ModelKey:  modelKey,
			Text:      content,
			Reasoning: reasoning,
		},
	}
}

func (s *RoundStep) handlePersistModel(state *debate.State, result debate.Result) debate.Action {
	r, ok := result.(debate.PersistResult)
	if !ok {
		state.SetError(errUnexpectedResult("RoundStep.persistModel", result))
		return debate.ErrorAction{Err: state.Err}
	}
	if r.Err != nil {
		// Log but don't fail — persistence errors are non-fatal for individual models.
		state.Log(fmt.Sprintf("Warning: failed to persist model output: %v", r.Err))
	}

	// Advance to the next model.
	s.modelIx++
	return s.callModel(state)
}

// persistRound emits a PersistRound action for the completed round.
func (s *RoundStep) persistRound(state *debate.State) debate.Action {
	s.sub = subWaitPersistRound
	results := state.RoundResults[s.Config.Round]
	return debate.PersistAction{
		Op: debate.PersistRound,
		Data: debate.PersistRoundData{
			Round:   s.Config.Round,
			Name:    s.Config.Name,
			Results: results,
		},
	}
}

func (s *RoundStep) handlePersistRound(state *debate.State, result debate.Result) debate.Action {
	r, ok := result.(debate.PersistResult)
	if !ok {
		state.SetError(errUnexpectedResult("RoundStep.persistRound", result))
		return debate.ErrorAction{Err: state.Err}
	}
	if r.Err != nil {
		state.Log(fmt.Sprintf("Warning: failed to persist round: %v", r.Err))
	}

	state.Log(fmt.Sprintf("Round %d (%s) complete.", s.Config.Round, s.Config.Name))
	state.AddSystemActivity(fmt.Sprintf("Round %d (%s) complete", s.Config.Round+1, s.Config.Name))
	return debate.DoneAction{}
}

// --- Parallel path ---

// callAllModels builds prompts for all models and returns a BatchAction
// with all LLM calls. Used when Config.Parallel is true.
func (s *RoundStep) callAllModels(state *debate.State) debate.Action {
	state.StatusLine = fmt.Sprintf("Round %d: %s — calling all %d models (parallel)",
		s.Config.Round+1, s.Config.Name, len(s.Config.Order))

	actions := make([]debate.Action, 0, len(s.Config.Order))
	for i, modelKey := range s.Config.Order {
		modelID := s.Config.ModelIDs[modelKey]

		state.AddModelActivity(s.Config.Round, modelKey, "", "calling")

		ctx := debate.PromptContext{
			Topic:          state.Topic,
			CurrentModelIx: i,
			RoundResults:   state.RoundResults,
			RoundSummaries: state.RoundSummaries,
			Codenames:      state.Anon.MasterMap,
			Agents:         s.Config.Agents,
		}

		system := s.Config.Prompter.SystemPrompt(modelKey, s.Config.Round, ctx)
		user := s.Config.Prompter.RoundPrompt(modelKey, s.Config.Round, ctx)

		msgs := []debate.Message{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		}

		if s.Config.Tools && len(s.Config.ToolSchemas) > 0 {
			actions = append(actions, debate.CallLLMWithToolsAction{
				ModelID:   modelID,
				Messages:  msgs,
				MaxTokens: s.Config.MaxTokens,
				Tools:     s.Config.ToolSchemas,
				Tag:       modelKey,
			})
		} else {
			actions = append(actions, debate.CallLLMAction{
				ModelID:   modelID,
				Messages:  msgs,
				MaxTokens: s.Config.MaxTokens,
				Tag:       modelKey,
			})
		}
	}

	s.sub = subWaitBatchLLM
	return debate.BatchAction{Actions: actions}
}

// handleBatchLLMResult processes the BatchResult from parallel LLM calls,
// stores results in state, tracks cost, and emits a batch of persist actions.
func (s *RoundStep) handleBatchLLMResult(state *debate.State, result debate.Result) debate.Action {
	br, ok := result.(debate.BatchResult)
	if !ok {
		state.SetError(errUnexpectedResult("RoundStep.batchLLM", result))
		return debate.ErrorAction{Err: state.Err}
	}

	// Update CurrentModelIx to match sequential behavior (last model index),
	// so the TUI view renders model status indicators correctly.
	if n := len(s.Config.Order); n > 0 {
		state.CurrentModelIx = n - 1
	}

	persistActions := make([]debate.Action, 0, len(s.Config.Order))

	for i, modelKey := range s.Config.Order {
		if i >= len(br.Results) {
			break
		}

		var content, reasoning string
		var promptTokens, completionTokens int
		var err error

		switch r := br.Results[i].(type) {
		case debate.LLMResult:
			content, reasoning = r.Content, r.Reasoning
			promptTokens, completionTokens = r.PromptTokens, r.CompletionTokens
			err = r.Err
		case debate.LLMWithToolsResult:
			content, reasoning = r.Content, r.Reasoning
			promptTokens, completionTokens = r.PromptTokens, r.CompletionTokens
			err = r.Err
		default:
			state.SetError(errUnexpectedResult("RoundStep.batchLLM.sub", br.Results[i]))
			return debate.ErrorAction{Err: state.Err}
		}

		if err != nil {
			state.Log(fmt.Sprintf("Round %d — %s: error (skipped): %v", s.Config.Round, modelKey, err))
			state.AddModelActivity(s.Config.Round, modelKey, err.Error(), "error")
			continue
		}

		state.RoundResults[s.Config.Round][modelKey] = content
		state.AddModelActivity(s.Config.Round, modelKey, content, "done")

		state.Cost.Record(s.Config.Round, modelKey, promptTokens, completionTokens)
		state.Log(fmt.Sprintf("Round %d — %s: %d chars, %d+%d tokens",
			s.Config.Round, modelKey, len(content), promptTokens, completionTokens))

		persistActions = append(persistActions, debate.PersistAction{
			Op: debate.PersistRoundModel,
			Data: debate.PersistRoundModelData{
				Round:     s.Config.Round,
				ModelKey:  modelKey,
				Text:      content,
				Reasoning: reasoning,
			},
		})
	}

	if len(persistActions) == 0 {
		// All models failed; skip to round persist.
		return s.persistRound(state)
	}

	s.sub = subWaitBatchPersist
	return debate.BatchAction{Actions: persistActions}
}

// handleBatchPersist processes the result of parallel per-model persist actions
// and emits the final round persist.
func (s *RoundStep) handleBatchPersist(state *debate.State, result debate.Result) debate.Action {
	if br, ok := result.(debate.BatchResult); ok {
		for _, r := range br.Results {
			if pr, ok := r.(debate.PersistResult); ok && pr.Err != nil {
				state.Log(fmt.Sprintf("Warning: failed to persist model output: %v", pr.Err))
			}
		}
	}
	return s.persistRound(state)
}
