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
	if r.Chat.SessionDir == "" {
		err := fmt.Errorf("invalid chat_v2 session snapshot")
		state.Log("Resume load: " + err.Error())
		state.SetError(err)
		return debate.ErrorAction{Err: err}
	}

	state.SessionDir = r.Chat.SessionDir
	state.Topic = r.Chat.Topic
	state.CurrentTurn = r.Chat.CurrentTurn
	state.CurrentSpeaker = r.Chat.CurrentSpeaker
	state.CurrentSpeakerIx = r.Chat.CurrentSpeakerIx
	state.Transcript = append([]debate.TranscriptEvent(nil), r.Chat.Transcript...)
	state.Anchor = r.Chat.Anchor
	state.VoteIntents = r.Chat.VoteIntents
	if state.VoteIntents == nil {
		state.VoteIntents = make(map[string]bool)
	}
	state.VotingStarted = r.Chat.VotingStarted
	state.VoteBallots = r.Chat.VoteBallots
	if state.VoteBallots == nil {
		state.VoteBallots = make(map[string]debate.VoteBallot)
	}
	state.FinalOutcome = r.Chat.FinalOutcome
	state.LogLines = append([]string(nil), r.Chat.LogLines...)
	if len(r.Chat.MasterMap) > 0 {
		state.Anon.MasterMap = r.Chat.MasterMap
		state.Anon.ReverseMap = r.Chat.ReverseMap
	}

	state.Log(fmt.Sprintf("Resumed chat session: %s (turn %d)", r.Chat.SessionDir, r.Chat.CurrentTurn))

	return debate.DoneAction{}
}
