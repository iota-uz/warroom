package steps

import "github.com/iota-uz/warroom/debate"

// SetupStep persists the topic, assigns anonymization codenames, and persists
// the anonymization mapping. It bridges the smoke test and the first debate round.
type SetupStep struct {
	DebaterKeys []string
	phase       int // 0 = persist topic, 1 = persist anonymization
}

// NewSetup creates a SetupStep for the given debater keys.
func NewSetup(debaterKeys []string) *SetupStep {
	return &SetupStep{DebaterKeys: debaterKeys}
}

func (s *SetupStep) Name() string { return "setup" }

func (s *SetupStep) Init(state *debate.State) debate.Action {
	state.StatusLine = "Setting up session..."

	// Assign anonymization codenames (synchronous, modifies state).
	state.Anon.Assign(s.DebaterKeys)

	// Persist the topic first.
	s.phase = 0
	return debate.PersistAction{Op: debate.PersistTopic}
}

func (s *SetupStep) Handle(state *debate.State, result debate.Result) debate.Action {
	r, ok := result.(debate.PersistResult)
	if !ok {
		state.SetError(errUnexpectedResult("SetupStep", result))
		return debate.ErrorAction{Err: state.Err}
	}
	if r.Err != nil {
		state.SetError(r.Err)
		return debate.ErrorAction(r)
	}

	switch s.phase {
	case 0:
		// Topic persisted; now persist anonymization mapping.
		s.phase = 1
		return debate.PersistAction{Op: debate.PersistAnonymization}
	default:
		// Anonymization persisted; setup complete.
		state.Log("Session setup complete.")
		state.AddSystemActivity("Session ready")
		return debate.DoneAction{}
	}
}
