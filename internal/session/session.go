package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Dir is the session output directory (sessions/<id> or WARROOM_DIR/<id>).
type Dir string

func (d Dir) Path(rel string) string { return filepath.Join(string(d), rel) }

// LoadState reads topic, anonymization, round results and summaries from a session dir.
// Returns resumeRound = next round to run (0-5), or 6 if complete.
func LoadState(sessionDir string) (
	topic string,
	masterMap, reverseMap map[string]string,
	history map[int]map[string]string,
	summaries map[int]string,
	resumeRound int,
	err error,
) {
	masterMap = make(map[string]string)
	reverseMap = make(map[string]string)
	history = make(map[int]map[string]string)
	summaries = make(map[int]string)
	resumeRound = 0

	if b, e := os.ReadFile(filepath.Join(sessionDir, "topic.txt")); e == nil {
		topic = strings.TrimSpace(string(b))
	}
	if b, e := os.ReadFile(filepath.Join(sessionDir, "anonymization_map.json")); e == nil {
		var data struct {
			MasterMap  map[string]string `json:"master_map"`
			ReverseMap map[string]string `json:"reverse_map"`
		}
		if json.Unmarshal(b, &data) == nil {
			masterMap = data.MasterMap
			reverseMap = data.ReverseMap
			if len(reverseMap) == 0 && len(masterMap) > 0 {
				for k, v := range masterMap {
					reverseMap[v] = k
				}
			}
		}
	}

	orderByRound := [][]string{
		{"gemini", "deepseek", "kimi", "gpt", "opus", "grok"},
		{"kimi", "gpt", "opus", "gemini", "grok", "deepseek"},
		{"deepseek", "grok", "gemini", "kimi", "opus", "gpt"},
		{"opus", "gpt", "grok", "kimi", "gemini", "deepseek"},
		{"gpt", "opus"},
		{"gemini", "grok", "kimi", "gpt", "opus", "deepseek"},
	}
	for r := 0; r <= 5; r++ {
		roundPath := filepath.Join(sessionDir, fmt.Sprintf("round_%d.json", r))
		if b, e := os.ReadFile(roundPath); e == nil {
			var data struct {
				Results map[string]string `json:"results"`
			}
			if json.Unmarshal(b, &data) == nil && len(data.Results) > 0 {
				history[r] = data.Results
			}
		}
		if history[r] == nil {
			history[r] = make(map[string]string)
			for _, name := range orderByRound[r] {
				p := filepath.Join(sessionDir, fmt.Sprintf("round_%d_%s.txt", r, name))
				if b, e := os.ReadFile(p); e == nil {
					history[r][name] = string(b)
				}
			}
			if len(history[r]) == 0 {
				resumeRound = r
				return topic, masterMap, reverseMap, history, summaries, resumeRound, nil
			}
		}
		sumPath := filepath.Join(sessionDir, fmt.Sprintf("round_%d_summary.md", r))
		if b, e := os.ReadFile(sumPath); e == nil {
			lines := strings.SplitN(string(b), "\n", 3)
			if len(lines) >= 3 {
				summaries[r] = strings.TrimSpace(lines[2])
			}
		}
	}
	resumeRound = 6
	return topic, masterMap, reverseMap, history, summaries, resumeRound, nil
}

// WriteTopic writes topic.txt.
func (d Dir) WriteTopic(topic string) error {
	if topic == "" {
		topic = "(default)"
	}
	return os.WriteFile(d.Path("topic.txt"), []byte(topic), 0644)
}

// WriteDiscovery writes discovery.json and discovery.md.
func (d Dir) WriteDiscovery(messages []DiscoveryMessage, markdown string) error {
	jb, err := json.MarshalIndent(messages, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(d.Path("discovery.json"), jb, 0644); err != nil {
		return err
	}
	return os.WriteFile(d.Path("discovery.md"), []byte(markdown), 0644)
}

type DiscoveryMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// WriteRound writes round_N.json and round_N.md (combined round output).
func (d Dir) WriteRound(round int, title string, topic string, results map[string]string) error {
	if err := os.MkdirAll(string(d), 0755); err != nil {
		return err
	}
	payload := map[string]interface{}{
		"round":     round,
		"title":     title,
		"topic":     topic,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"results":   results,
	}
	jb, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(d.Path(fmt.Sprintf("round_%d.json", round)), jb, 0644); err != nil {
		return err
	}
	var lines []string
	lines = append(lines, fmt.Sprintf("# Round %d — %s", round, title))
	lines = append(lines, fmt.Sprintf("*%s*", time.Now().UTC().Format(time.RFC3339)))
	for name, resp := range results {
		lines = append(lines, "", "---", fmt.Sprintf("## %s", strings.ToUpper(name)), "", resp)
	}
	return os.WriteFile(d.Path(fmt.Sprintf("round_%d.md", round)), []byte(strings.Join(lines, "\n")), 0644)
}

// WriteRoundModel writes round_N_model.txt and optionally round_N_model_reasoning.txt.
func (d Dir) WriteRoundModel(round int, model string, text string, reasoning string) error {
	if err := os.MkdirAll(string(d), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(d.Path(fmt.Sprintf("round_%d_%s.txt", round, model)), []byte(text), 0644); err != nil {
		return err
	}
	if reasoning != "" {
		return os.WriteFile(d.Path(fmt.Sprintf("round_%d_%s_reasoning.txt", round, model)), []byte(reasoning), 0644)
	}
	return nil
}

// WriteRoundSummary writes round_N_summary.md.
func (d Dir) WriteRoundSummary(round int, summary string) error {
	if err := os.MkdirAll(string(d), 0755); err != nil {
		return err
	}
	body := fmt.Sprintf("# Round %d — Summary\n\n%s", round, summary)
	return os.WriteFile(d.Path(fmt.Sprintf("round_%d_summary.md", round)), []byte(body), 0644)
}

// WriteAnonymization writes anonymization_map.md and anonymization_map.json.
func (d Dir) WriteAnonymization(masterMap, reverseMap map[string]string, mappingText string) error {
	if err := os.MkdirAll(string(d), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(d.Path("anonymization_map.md"), []byte(mappingText), 0644); err != nil {
		return err
	}
	payload := map[string]interface{}{"master_map": masterMap, "reverse_map": reverseMap}
	jb, _ := json.MarshalIndent(payload, "", "  ")
	return os.WriteFile(d.Path("anonymization_map.json"), jb, 0644)
}

// WriteVerdict writes VERDICT.md (synthesis + votes + weighted tally).
func (d Dir) WriteVerdict(topic string, mappingText string, r4 map[string]string, r5 map[string]string, totalCost float64, voteDetails []string) error {
	if err := os.MkdirAll(string(d), 0755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# WAR ROOM v6 — FINAL VERDICT\n")
	b.WriteString(fmt.Sprintf("*%s*\n\n", time.Now().UTC().Format(time.RFC3339)))
	if len(topic) > 200 {
		topic = topic[:200] + "..."
	}
	b.WriteString(fmt.Sprintf("**Topic:** %s\n\n", topic))
	if mappingText != "" {
		b.WriteString(mappingText + "\n\n")
	}
	b.WriteString("## Synthesized Strategy (Round 4)\n\n")
	for name, resp := range r4 {
		b.WriteString(fmt.Sprintf("### %s's Synthesis\n\n%s\n\n---\n\n", strings.ToUpper(name), resp))
	}
	b.WriteString("\n## Final Votes (Round 5) — Confidence Weighted\n\n")
	for name, resp := range r5 {
		b.WriteString(fmt.Sprintf("### %s\n\n%s\n\n---\n\n", strings.ToUpper(name), resp))
	}
	b.WriteString("\n## Weighted Tally\n")
	b.WriteString(strings.Join(voteDetails, "\n"))
	b.WriteString(fmt.Sprintf("\n\n**Total debate cost: $%.4f**\n", totalCost))
	return os.WriteFile(d.Path("VERDICT.md"), []byte(b.String()), 0644)
}

// VoteTally computes weighted YES/NO from r5 responses.
func VoteTally(r5 map[string]string) (weightedYes, weightedNo float64, details []string) {
	confRe := regexp.MustCompile(`CONFIDENCE[:\s]*(\d+)\s*/\s*100`)
	for name, resp := range r5 {
		u := strings.ToUpper(resp)
		conf := 50
		if m := confRe.FindStringSubmatch(resp); len(m) > 1 {
			fmt.Sscanf(m[1], "%d", &conf) // nolint
		}
		yes := strings.Contains(u, "VOTE: YES") || strings.Contains(u, "**YES**") || strings.Contains(u, "VOTE:YES")
		no := strings.Contains(u, "VOTE: NO") || strings.Contains(u, "**NO**") || strings.Contains(u, "VOTE:NO")
		if yes {
			weightedYes += float64(conf)
			details = append(details, fmt.Sprintf("- **%s**: YES @ %d/100 (weight: %d)", strings.ToUpper(name), conf, conf))
		} else if no {
			weightedNo += float64(conf)
			details = append(details, fmt.Sprintf("- **%s**: NO @ %d/100 (weight: %d)", strings.ToUpper(name), conf, conf))
		} else {
			details = append(details, fmt.Sprintf("- **%s**: UNCLEAR (confidence: %d/100)", strings.ToUpper(name), conf))
		}
	}
	return weightedYes, weightedNo, details
}

// WriteCostReport writes cost_report.md.
func (d Dir) WriteCostReport(report string) error {
	return os.WriteFile(d.Path("cost_report.md"), []byte(report), 0644)
}

// WriteKnowledgeBase writes knowledge_base.json.
func (d Dir) WriteKnowledgeBase(data []byte) error {
	return os.WriteFile(d.Path("knowledge_base.json"), data, 0644)
}

// DebugDir returns session/debug and ensures it exists.
func (d Dir) DebugDir() (string, error) {
	debug := d.Path("debug")
	return debug, os.MkdirAll(debug, 0755)
}

// AppendDebugLog appends a JSON line to session/debug/round_N.jsonl.
func (d Dir) AppendDebugLog(round int, line string) error {
	debug, err := d.DebugDir()
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(debug, fmt.Sprintf("round_%d.jsonl", round)), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(line + "\n")
	return err
}
