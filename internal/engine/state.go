package engine

// Phase represents the current stage of a debate.
type Phase string

const (
	PhaseInit         Phase = "init"
	PhaseAPIKeySetup  Phase = "api_key_setup"
	PhaseTopicInput   Phase = "topic_input"
	PhaseResumeLoad   Phase = "resume_loading"
	PhaseLoadingTopic Phase = "loading_topic"
	PhaseDiscovery    Phase = "discovery"
	PhaseAskUser      Phase = "ask_user"
	PhaseSmokeTest    Phase = "smoke_test"
	PhaseRound        Phase = "round"
	PhaseRoundSummary Phase = "round_summary"
	PhaseRoundAutoMod Phase = "round_automod"
	PhaseComplete     Phase = "complete"
	PhaseError        Phase = "error"
)

// String returns the phase as a string (matches legacy phase constants).
func (p Phase) String() string { return string(p) }

// IsTerminal returns true if the phase is a final state (complete or error).
func (p Phase) IsTerminal() bool {
	return p == PhaseComplete || p == PhaseError
}

// Activity is a structured event for the frontend activity feed.
// Contains only raw data — presentation details (codenames, round names)
// are computed by the frontend at render time.
type Activity struct {
	Round     int
	ModelKey  string
	CharCount int
	Excerpt   string // first ~60 chars of response, or tool progress
	Status    string // "done", "calling", "error"
	IsSystem  bool
	Label     string // for system entries
}
