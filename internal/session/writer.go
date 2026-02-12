package session

import (
	"path/filepath"

	"github.com/iota-uz/warroom/internal/sim"
)

// Writer implements debate.SessionWriter using session.Dir.
// It auto-creates the session directory on the first write operation.
type Writer struct {
	root     string
	fs       sim.FS
	clock    sim.Clock
	basePath string
}

// NewWriter creates a SessionWriter that uses the filesystem.
func NewWriter(fs sim.FS, clock sim.Clock, basePath string) *Writer {
	return &Writer{
		fs:       fs,
		clock:    clock,
		basePath: basePath,
	}
}

func (w *Writer) EnsureDir() (string, error) {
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

func (w *Writer) Dir() string { return w.root }

// SetDir sets the session directory directly (used for resume).
func (w *Writer) SetDir(dir string) { w.root = dir }

func (w *Writer) dir() Dir {
	return Dir{Root: w.root, FS: w.fs, Clock: w.clock}
}

func (w *Writer) WriteTopic(topic string) error {
	return w.dir().WriteTopic(topic)
}

func (w *Writer) WriteRound(round int, name string, topic string, results map[string]string, speakingOrder [][]string) error {
	return w.dir().WriteRound(round, name, topic, results, speakingOrder)
}

func (w *Writer) WriteRoundModel(round int, model string, text string, reasoning string) error {
	return w.dir().WriteRoundModel(round, model, text, reasoning)
}

func (w *Writer) WriteRoundSummary(round int, summary string) error {
	return w.dir().WriteRoundSummary(round, summary)
}

func (w *Writer) WriteAnonymization(masterMap, reverseMap map[string]string, mappingText string) error {
	return w.dir().WriteAnonymization(masterMap, reverseMap, mappingText)
}

func (w *Writer) WriteVerdict(topic string, mappingText string, r4, r5 map[string]string, totalCost float64, voteDetails []string, verdictTitle, synthLabel, voteLabel string) error {
	return w.dir().WriteVerdict(topic, mappingText, r4, r5, totalCost, voteDetails, verdictTitle, synthLabel, voteLabel)
}

func (w *Writer) WriteCostReport(report string) error {
	return w.dir().WriteCostReport(report)
}

func (w *Writer) WriteKnowledgeBase(data []byte) error {
	return w.dir().WriteKnowledgeBase(data)
}
