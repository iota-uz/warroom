package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// DecisionScenario is a single decision-based eval scenario.
type DecisionScenario struct {
	ID          int      `json:"id"`
	Title       string   `json:"title"`
	Category    string   `json:"category"` // "trap", "technology", "resource_allocation", "strategy"
	Scenario    string   `json:"scenario"`
	Options     []string `json:"options"`
	Constraints []string `json:"constraints"`
	Trap        *TrapInfo `json:"trap,omitempty"` // only for category="trap"
}

// TrapInfo describes why the obvious choice is wrong in a trap scenario.
type TrapInfo struct {
	ObviousChoice    string `json:"obvious_choice"`
	WhyWrong         string `json:"why_wrong"`
	CorrectDirection string `json:"correct_direction"`
}

// IsTrap returns true if this is a trap scenario with trap metadata.
func (s DecisionScenario) IsTrap() bool {
	return s.Trap != nil
}

// ToTopic converts a decision scenario into a debate topic string.
func (s DecisionScenario) ToTopic() string {
	topic := s.Scenario + "\n\n"

	if len(s.Options) > 0 {
		topic += "Options under consideration:\n"
		for i, opt := range s.Options {
			topic += fmt.Sprintf("%d. %s\n", i+1, opt)
		}
		topic += "\n"
	}

	if len(s.Constraints) > 0 {
		topic += "Key constraints:\n"
		for _, c := range s.Constraints {
			topic += fmt.Sprintf("- %s\n", c)
		}
		topic += "\n"
	}

	topic += "Analyze this decision thoroughly. Identify key tradeoffs, risks, second-order effects, and provide a well-reasoned recommendation."
	return topic
}

// LoadDecisionDataset reads a JSON dataset file of decision scenarios.
// Validates that each scenario has required fields.
func LoadDecisionDataset(path string) ([]DecisionScenario, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read dataset %s: %w", path, err)
	}
	var scenarios []DecisionScenario
	if err := json.Unmarshal(data, &scenarios); err != nil {
		return nil, fmt.Errorf("parse dataset %s: %w", path, err)
	}
	for i, s := range scenarios {
		if s.Scenario == "" {
			return nil, fmt.Errorf("scenario %d (%q): missing scenario text", i, s.Title)
		}
		if len(s.Options) == 0 {
			return nil, fmt.Errorf("scenario %d (%q): missing options", i, s.Title)
		}
		if s.Category == "trap" && s.Trap == nil {
			return nil, fmt.Errorf("scenario %d (%q): trap category requires trap metadata", i, s.Title)
		}
	}
	return scenarios, nil
}

// FilterScenariosByIDs returns only scenarios with IDs in the given set.
// If ids is nil or empty, returns all scenarios.
func FilterScenariosByIDs(scenarios []DecisionScenario, ids []int) []DecisionScenario {
	if len(ids) == 0 {
		return scenarios
	}
	idSet := make(map[int]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}
	var filtered []DecisionScenario
	for _, s := range scenarios {
		if idSet[s.ID] {
			filtered = append(filtered, s)
		}
	}
	return filtered
}
