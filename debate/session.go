package debate

// SessionWriter abstracts debate session persistence.
// Implementations can write to disk (production), in-memory FS (testing),
// or a database (future web UI).
type SessionWriter interface {
	// EnsureDir creates the session directory if it doesn't exist.
	// Returns the session directory path.
	EnsureDir() (string, error)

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
}

// ResumableSessionWriter is a SessionWriter that can have its directory set for resume.
type ResumableSessionWriter interface {
	SessionWriter
	SetDir(dir string)
}

// SessionLoader loads session state for resume.
type SessionLoader interface {
	Load(sessionID string) (sessionDir, topic string, masterMap, reverseMap map[string]string, history map[int]map[string]string, summaries map[int]string, resumeRound int, err error)
}

// NullSession is a no-op SessionWriter for headless/eval mode.
type NullSession struct{}

func (NullSession) EnsureDir() (string, error)                                  { return "/dev/null", nil }
func (NullSession) Dir() string                                                  { return "/dev/null" }
func (NullSession) WriteTopic(string) error                                      { return nil }
func (NullSession) WriteRound(int, string, string, map[string]string, [][]string) error { return nil }
func (NullSession) WriteRoundModel(int, string, string, string) error            { return nil }
func (NullSession) WriteRoundSummary(int, string) error                          { return nil }
func (NullSession) WriteAnonymization(map[string]string, map[string]string, string) error { return nil }
func (NullSession) WriteVerdict(string, string, map[string]string, map[string]string, float64, []string, string, string, string) error {
	return nil
}
func (NullSession) WriteCostReport(string) error     { return nil }
func (NullSession) WriteKnowledgeBase([]byte) error  { return nil }
