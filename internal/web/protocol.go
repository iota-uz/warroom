package web

import (
	"path/filepath"

	"github.com/iota-uz/warroom/debate"
)

// --- Client → Server messages ---

// ClientMsg is a message sent from the browser to the server over WebSocket.
type ClientMsg struct {
	Type string `json:"type"`
	// submit_topic
	Topic string `json:"topic,omitempty"`
	// answer_user
	ToolCallID string `json:"toolCallID,omitempty"`
	Answer     string `json:"answer,omitempty"`
	// force_vote
	Reason string `json:"reason,omitempty"`
}

// --- Server → Client messages ---

// ServerMsg is a message sent from the server to the browser over WebSocket.
type ServerMsg struct {
	Type string      `json:"type"`
	Data interface{} `json:"data,omitempty"`
}

// StateSnapshot is the full state sent on connect and phase changes.
type StateSnapshot struct {
	Phase           string                       `json:"phase"`
	StatusLine      string                       `json:"statusLine"`
	Topic           string                       `json:"topic"`
	SessionDir      string                       `json:"sessionDir"`
	Activities      []ActivityJSON               `json:"activities"`
	Transcript      []debate.TranscriptEvent     `json:"transcript,omitempty"`
	TurnIndex       int                          `json:"turnIndex"`
	CurrentSpeaker  string                       `json:"currentSpeaker,omitempty"`
	VoteIntentCount int                          `json:"voteIntentCount"`
	AgentCount      int                          `json:"agentCount"`
	VotingStarted   bool                         `json:"votingStarted"`
	ForceVote       bool                         `json:"forceVote"`
	VoteBallots     map[string]debate.VoteBallot `json:"voteBallots,omitempty"`
	FinalOutcome    string                       `json:"finalOutcome,omitempty"`
	TotalCost       float64                      `json:"totalCost"`
	LogLines        []string                     `json:"logLines,omitempty"`
	StartedAtUnix   int64                        `json:"startedAtUnix,omitempty"`
	ModelCosts      map[string]float64           `json:"modelCosts,omitempty"`
}

// ActivityJSON is the JSON representation of a debate activity.
type ActivityJSON struct {
	Round     int    `json:"round"`
	ModelKey  string `json:"modelKey"`
	CharCount int    `json:"charCount"`
	Excerpt   string `json:"excerpt"`
	Status    string `json:"status"`
	IsSystem  bool   `json:"isSystem"`
	Label     string `json:"label,omitempty"`
}

// AskUserData is sent when the debate needs user input.
type AskUserData struct {
	ToolCallID string `json:"toolCallID"`
	ArgsJSON   string `json:"argsJSON"`
}

// CompleteData is sent when the debate finishes.
type CompleteData struct {
	SessionDir string  `json:"sessionDir"`
	TotalCost  float64 `json:"totalCost"`
}

// ErrorData is sent on fatal errors.
type ErrorData struct {
	Message string `json:"message"`
}

// StreamData is sent for each streaming content chunk during LLM calls.
type StreamData struct {
	ModelKey   string `json:"modelKey"`
	Excerpt    string `json:"excerpt"`
	CharCount  int    `json:"charCount"`
	StreamType string `json:"streamType,omitempty"`
}

// SnapshotFromState builds a StateSnapshot from runner state.
// The caller must hold state.Mu().RLock() (or Lock()) before calling.
func SnapshotFromState(state *debate.State) StateSnapshot {
	activities := make([]ActivityJSON, len(state.Activities))
	for i, a := range state.Activities {
		activities[i] = ActivityJSON{
			Round:     a.Round,
			ModelKey:  a.ModelKey,
			CharCount: a.CharCount,
			Excerpt:   a.Excerpt,
			Status:    a.Status,
			IsSystem:  a.IsSystem,
			Label:     a.Label,
		}
	}
	// Only expose the session directory basename, not the full path.
	sessionID := filepath.Base(state.SessionDir)
	if sessionID == "." || sessionID == "/" {
		sessionID = ""
	}
	return StateSnapshot{
		Phase:           string(state.Phase),
		StatusLine:      state.StatusLine,
		Topic:           state.Topic,
		SessionDir:      sessionID,
		Activities:      activities,
		Transcript:      append([]debate.TranscriptEvent(nil), state.Transcript...),
		TurnIndex:       state.CurrentTurn,
		CurrentSpeaker:  state.CurrentSpeaker,
		VoteIntentCount: len(activeVoteIntents(state.VoteIntents)),
		VotingStarted:   state.VotingStarted,
		ForceVote:       state.ForceVote,
		VoteBallots:     copyBallots(state.VoteBallots),
		FinalOutcome:    state.FinalOutcome,
		TotalCost:       state.TotalCost(),
		LogLines:        append([]string(nil), state.LogLines...),
	}
}

func activeVoteIntents(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		if v {
			out = append(out, k)
		}
	}
	return out
}

func copyBallots(m map[string]debate.VoteBallot) map[string]debate.VoteBallot {
	out := make(map[string]debate.VoteBallot, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
