package steps

import (
	"fmt"

	"github.com/iota-uz/warroom/debate"
)

// LoadSessionStep loads a previous session for resume.
type LoadSessionStep struct {
	SessionID string
}

// NewLoadSession creates a LoadSessionStep for the given session ID.
func NewLoadSession(sessionID string) *LoadSessionStep {
	return &LoadSessionStep{SessionID: sessionID}
}

func (s *LoadSessionStep) Name() string { return "load-session" }

func (s *LoadSessionStep) Init(state *debate.State) debate.Action {
	state.Phase = debate.PhaseResumeLoad
	state.StatusLine = "Loading session to resume..."
	return debate.LoadSessionAction{SessionID: s.SessionID}
}

func (s *LoadSessionStep) Handle(state *debate.State, result debate.Result) debate.Action {
	r, ok := result.(debate.SessionResult)
	if !ok {
		state.SetError(errUnexpectedResult("LoadSessionStep", result))
		return debate.ErrorAction{Err: state.Err}
	}
	if r.Err != nil {
		state.Log("Resume load: " + r.Err.Error())
		state.SetError(r.Err)
		return debate.ErrorAction{Err: r.Err}
	}

	state.SessionDir = r.SessionDir
	state.Topic = r.Topic

	if len(r.MasterMap) > 0 {
		state.Anon.MasterMap = r.MasterMap
		state.Anon.ReverseMap = r.ReverseMap
	}

	state.RoundResults = r.History
	if state.RoundResults == nil {
		state.RoundResults = make(map[int]map[string]string)
	}

	state.RoundSummaries = r.Summaries
	if state.RoundSummaries == nil {
		state.RoundSummaries = make(map[int]string)
	}

	state.CurrentRound = r.ResumeRound
	state.Log(fmt.Sprintf("Resumed session: %s (round %d)", r.SessionDir, r.ResumeRound))

	return debate.DoneAction{}
}
