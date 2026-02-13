package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// DatasetQuestion is a single benchmark question.
type DatasetQuestion struct {
	ID          int               `json:"id"`
	Question    string            `json:"question"`
	Choices     map[string]string `json:"choices,omitempty"`
	GroundTruth string            `json:"ground_truth"`
	Source      string            `json:"source,omitempty"`
	Category    string            `json:"category,omitempty"`
}

// IsMultipleChoice returns true if the question has answer choices.
func (q DatasetQuestion) IsMultipleChoice() bool {
	return len(q.Choices) > 0
}

// LoadDataset reads a JSON dataset file and returns the questions.
func LoadDataset(path string) ([]DatasetQuestion, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read dataset %s: %w", path, err)
	}
	var questions []DatasetQuestion
	if err := json.Unmarshal(data, &questions); err != nil {
		return nil, fmt.Errorf("parse dataset %s: %w", path, err)
	}
	return questions, nil
}

// FilterByIDs returns only questions with IDs in the given set.
// If ids is nil or empty, returns all questions.
func FilterByIDs(questions []DatasetQuestion, ids []int) []DatasetQuestion {
	if len(ids) == 0 {
		return questions
	}
	idSet := make(map[int]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}
	var filtered []DatasetQuestion
	for _, q := range questions {
		if idSet[q.ID] {
			filtered = append(filtered, q)
		}
	}
	return filtered
}
