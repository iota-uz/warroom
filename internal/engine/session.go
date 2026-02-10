package engine

import (
	"path/filepath"

	"github.com/iota-uz/warroom/internal/session"
	"github.com/iota-uz/warroom/internal/sim"
)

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

// SessionLoader loads session state for resume. Re-exports from session package.
type SessionLoader = session.SessionLoader

// ResumableSessionWriter is a SessionWriter that can have its directory set for resume.
// HandleSessionLoaded uses this when present; otherwise resume proceeds without updating the writer's path.
type ResumableSessionWriter interface {
	SessionWriter
	SetDir(dir string)
}

// DefaultSessionWriter implements SessionWriter using session.Dir.
type DefaultSessionWriter struct {
	root  string
	fs    sim.FS
	clock sim.Clock

	// basePath is the parent directory for sessions (e.g. "./sessions").
	basePath string
}

// NewDefaultSessionWriter creates a SessionWriter that uses the filesystem.
func NewDefaultSessionWriter(fs sim.FS, clock sim.Clock, basePath string) *DefaultSessionWriter {
	return &DefaultSessionWriter{
		fs:       fs,
		clock:    clock,
		basePath: basePath,
	}
}

var _ ResumableSessionWriter = (*DefaultSessionWriter)(nil)

func (w *DefaultSessionWriter) EnsureDir() (string, error) {
	if w.root != "" {
		return w.root, nil
	}
	id := w.clock.Now().Format("20060102_150405")
	w.root = filepath.Join(w.basePath, id)
	if err := w.fs.MkdirAll(w.root, 0755); err != nil {
		w.root = ""
		return "", err
	}
	return w.root, nil
}

func (w *DefaultSessionWriter) Dir() string { return w.root }

// SetDir sets the session directory directly (used for resume).
func (w *DefaultSessionWriter) SetDir(dir string) { w.root = dir }

func (w *DefaultSessionWriter) dir() session.Dir {
	return session.Dir{Root: w.root, FS: w.fs, Clock: w.clock}
}

func (w *DefaultSessionWriter) WriteTopic(topic string) error {
	return w.dir().WriteTopic(topic)
}

func (w *DefaultSessionWriter) WriteRound(round int, name string, topic string, results map[string]string, speakingOrder [][]string) error {
	return w.dir().WriteRound(round, name, topic, results, speakingOrder)
}

func (w *DefaultSessionWriter) WriteRoundModel(round int, model string, text string, reasoning string) error {
	return w.dir().WriteRoundModel(round, model, text, reasoning)
}

func (w *DefaultSessionWriter) WriteRoundSummary(round int, summary string) error {
	return w.dir().WriteRoundSummary(round, summary)
}

func (w *DefaultSessionWriter) WriteAnonymization(masterMap, reverseMap map[string]string, mappingText string) error {
	return w.dir().WriteAnonymization(masterMap, reverseMap, mappingText)
}

func (w *DefaultSessionWriter) WriteVerdict(topic string, mappingText string, r4, r5 map[string]string, totalCost float64, voteDetails []string, verdictTitle, synthLabel, voteLabel string) error {
	return w.dir().WriteVerdict(topic, mappingText, r4, r5, totalCost, voteDetails, verdictTitle, synthLabel, voteLabel)
}

func (w *DefaultSessionWriter) WriteCostReport(report string) error {
	return w.dir().WriteCostReport(report)
}

func (w *DefaultSessionWriter) WriteKnowledgeBase(data []byte) error {
	return w.dir().WriteKnowledgeBase(data)
}
