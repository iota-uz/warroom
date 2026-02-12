package steps

import "github.com/iota-uz/warroom/debate"

// SmokeStep performs an API connectivity check by sending a trivial prompt
// to a single model and verifying the response.
type SmokeStep struct {
	ModelID string
}

// NewSmoke creates a SmokeStep that tests connectivity using the given model.
func NewSmoke(modelID string) *SmokeStep {
	return &SmokeStep{ModelID: modelID}
}

func (s *SmokeStep) Name() string { return "smoke" }

func (s *SmokeStep) Init(state *debate.State) debate.Action {
	state.Phase = debate.PhaseSmokeTest
	state.StatusLine = "Running smoke test..."
	return debate.CallLLMAction{
		ModelID:   s.ModelID,
		Messages:  []debate.Message{{Role: "user", Content: "Reply with exactly: OK"}},
		MaxTokens: 10,
		Tag:       "smoke",
	}
}

func (s *SmokeStep) Handle(state *debate.State, result debate.Result) debate.Action {
	r, ok := result.(debate.LLMResult)
	if !ok {
		state.SetError(errUnexpectedResult("SmokeStep", result))
		return debate.ErrorAction{Err: state.Err}
	}
	if r.Err != nil {
		state.SetError(r.Err)
		return debate.ErrorAction{Err: r.Err}
	}
	state.Log("Smoke test OK.")
	state.AddSystemActivity("Smoke test OK")
	return debate.DoneAction{}
}
