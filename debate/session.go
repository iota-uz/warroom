package debate

// SessionWriter abstracts debate session persistence.
// Implementations can write to disk (production), in-memory FS (testing),
// or a database (future web UI).
type SessionWriter interface {
	// EnsureDir creates the session directory if it doesn't exist.
	// The topic is used to generate a slug-based session ID on first call.
	// Returns the session directory path.
	EnsureDir(topic string) (string, error)

	// Dir returns the session directory path (empty if not yet created).
	Dir() string

	// WriteTopic persists the debate topic.
	WriteTopic(topic string) error

	// WriteRound persists a complete round's results.
	WriteRound(round int, name string, topic string, results map[string]string, speakingOrder [][]string) error

	// WriteRoundModel persists a single model's output for a round.
	WriteRoundModel(round int, model string, text string, reasoning string) error

	// WriteRoundSummary persists a round's summary.
	WriteRoundSummary(round int, summary string) error

	// WriteAnonymization persists the anonymization mapping.
	WriteAnonymization(masterMap, reverseMap map[string]string, mappingText string) error

	// WriteVerdict persists the final verdict.
	WriteVerdict(topic string, mappingText string, r4, r5 map[string]string, totalCost float64, voteDetails []string, verdictTitle, synthLabel, voteLabel string) error

	// WriteCostReport persists the cost report.
	WriteCostReport(report string) error

	// WriteKnowledgeBase persists the knowledge base JSON.
	WriteKnowledgeBase(data []byte) error
	// WriteChatState persists the single-room transcript-first session state.
	WriteChatState(snapshot ChatSessionSnapshot) error
}

// SessionLoader loads session state for resume.
type SessionLoader interface {
	LoadChat(sessionID string) (ChatSessionSnapshot, error)
}

// ChatSessionSnapshot is the transcript-first persisted state for room sessions.
type ChatSessionSnapshot struct {
	SessionDir       string
	Topic            string
	Phase            Phase
	CurrentTurn      int
	CurrentSpeaker   string
	CurrentSpeakerIx int
	Transcript       []TranscriptEvent
	Anchor           AnchorNotes
	VoteIntents      map[string]bool
	VotingStarted    bool
	VoteBallots      map[string]VoteBallot
	FinalOutcome     string
	TotalCost        float64
	LogLines         []string
	MasterMap        map[string]string
	ReverseMap       map[string]string
}

// NullSession is a no-op SessionWriter for headless/eval mode.
type NullSession struct{}

func (NullSession) EnsureDir(string) (string, error)                                      { return "/dev/null", nil }
func (NullSession) Dir() string                                                           { return "/dev/null" }
func (NullSession) WriteTopic(string) error                                               { return nil }
func (NullSession) WriteRound(int, string, string, map[string]string, [][]string) error   { return nil }
func (NullSession) WriteRoundModel(int, string, string, string) error                     { return nil }
func (NullSession) WriteRoundSummary(int, string) error                                   { return nil }
func (NullSession) WriteAnonymization(map[string]string, map[string]string, string) error { return nil }
func (NullSession) WriteVerdict(string, string, map[string]string, map[string]string, float64, []string, string, string, string) error {
	return nil
}
func (NullSession) WriteCostReport(string) error             { return nil }
func (NullSession) WriteKnowledgeBase([]byte) error          { return nil }
func (NullSession) WriteChatState(ChatSessionSnapshot) error { return nil }
