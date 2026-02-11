package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/iota-uz/warroom/internal/sim"
)

// Dir is the session output directory (sessions/<id> or WARROOM_DIR/<id>).
type Dir struct {
	Root  string
	FS    sim.FS
	Clock sim.Clock
}

func (d Dir) Path(rel string) string { return filepath.Join(d.Root, rel) }

// SessionLoader loads session state by ID (e.g. "latest" or a timestamp dir name).
// Used by the TUI for resume; tests can inject a mock.
type SessionLoader interface {
	Load(sessionID string) (sessionDir, topic string, masterMap, reverseMap map[string]string, history map[int]map[string]string, summaries map[int]string, resumeRound int, err error)
}

// DefaultLoader implements SessionLoader using the filesystem (WARROOM_DIR or cwd/sessions).
type DefaultLoader struct {
	FS     sim.FS
	Getenv func(string) string
	Getwd  func() (string, error)
}

func (l DefaultLoader) Load(sessionID string) (sessionDir, topic string, masterMap, reverseMap map[string]string, history map[int]map[string]string, summaries map[int]string, resumeRound int, err error) {
	if l.FS == nil {
		return "", "", nil, nil, nil, nil, 0, fmt.Errorf("session loader: FS is nil")
	}
	getenv := l.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	getwd := l.Getwd
	if getwd == nil {
		getwd = os.Getwd
	}

	base := getenv("WARROOM_DIR")
	if base == "" {
		cwd, err := getwd()
		if err != nil {
			return "", "", nil, nil, nil, nil, 0, err
		}
		base = filepath.Join(cwd, "sessions")
	}
	if sessionID == "latest" {
		latest := filepath.Join(base, "latest")
		info, err := l.FS.Lstat(latest)
		if err != nil {
			return "", "", nil, nil, nil, nil, 0, err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return "", "", nil, nil, nil, nil, 0, fmt.Errorf("latest is not a symlink")
		}
		dest, err := l.FS.Readlink(latest)
		if err != nil {
			return "", "", nil, nil, nil, nil, 0, err
		}
		if !filepath.IsAbs(dest) {
			dest = filepath.Join(base, dest)
		}
		sessionDir = dest
	} else {
		sessionDir = filepath.Join(base, sessionID)
	}
	if _, err := l.FS.Stat(sessionDir); err != nil {
		return "", "", nil, nil, nil, nil, 0, err
	}
	topic, masterMap, reverseMap, history, summaries, resumeRound, err = LoadState(sessionDir, l.FS)
	return sessionDir, topic, masterMap, reverseMap, history, summaries, resumeRound, err
}

// LoadState reads topic, anonymization, round results and summaries from a session dir.
// Returns resumeRound = next round to run (0-5), or 6 if complete.
func LoadState(sessionDir string, fs sim.FS) (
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

	if b, e := fs.ReadFile(filepath.Join(sessionDir, "topic.txt")); e == nil {
		topic = strings.TrimSpace(string(b))
	}
	if b, e := fs.ReadFile(filepath.Join(sessionDir, "anonymization_map.json")); e == nil {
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

	for r := 0; r <= 5; r++ {
		roundPath := filepath.Join(sessionDir, fmt.Sprintf("round_%d.json", r))
		if b, e := fs.ReadFile(roundPath); e == nil {
			var data struct {
				Results map[string]string `json:"results"`
			}
			if json.Unmarshal(b, &data) == nil && len(data.Results) > 0 {
				history[r] = data.Results
			}
		}
		if history[r] == nil {
			history[r] = make(map[string]string)
			for _, name := range defaultSpeakingOrder()[r] {
				p := filepath.Join(sessionDir, fmt.Sprintf("round_%d_%s.txt", r, name))
				if b, e := fs.ReadFile(p); e == nil {
					history[r][name] = string(b)
				}
			}
		}
		// If this round has fewer outputs than expected (including zero), resume from here.
		if len(history[r]) < len(defaultSpeakingOrder()[r]) {
			resumeRound = r
			return topic, masterMap, reverseMap, history, summaries, resumeRound, nil
		}
		sumPath := filepath.Join(sessionDir, fmt.Sprintf("round_%d_summary.md", r))
		if b, e := fs.ReadFile(sumPath); e == nil {
			lines := strings.SplitN(string(b), "\n", 3)
			if len(lines) >= 3 {
				summaries[r] = strings.TrimSpace(lines[2])
			}
		}
	}
	resumeRound = 6
	return topic, masterMap, reverseMap, history, summaries, resumeRound, nil
}

// WritePreset writes preset.txt with the preset ID.
func (d Dir) WritePreset(presetID string) error {
	if presetID == "" {
		presetID = "strategy"
	}
	return d.FS.WriteFile(d.Path("preset.txt"), []byte(presetID), 0644)
}

// ReadPreset reads preset.txt. Returns "strategy" as default for old sessions.
func ReadPreset(sessionDir string, fs sim.FS) string {
	b, err := fs.ReadFile(filepath.Join(sessionDir, "preset.txt"))
	if err != nil {
		return "strategy"
	}
	id := strings.TrimSpace(string(b))
	if id == "" {
		return "strategy"
	}
	return id
}

// WriteTopic writes topic.txt.
func (d Dir) WriteTopic(topic string) error {
	if topic == "" {
		topic = "(default)"
	}
	return d.FS.WriteFile(d.Path("topic.txt"), []byte(topic), 0644)
}

// WriteDiscovery writes discovery.json and discovery.md.
func (d Dir) WriteDiscovery(messages []DiscoveryMessage, markdown string) error {
	jb, err := json.MarshalIndent(messages, "", "  ")
	if err != nil {
		return err
	}
	if err := d.FS.WriteFile(d.Path("discovery.json"), jb, 0644); err != nil {
		return err
	}
	return d.FS.WriteFile(d.Path("discovery.md"), []byte(markdown), 0644)
}

type DiscoveryMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// WriteRound writes round_N.json and round_N.md (combined round output).
func (d Dir) WriteRound(round int, title string, topic string, results map[string]string, speakingOrder [][]string) error {
	if err := d.FS.MkdirAll(d.Root, 0755); err != nil {
		return err
	}
	payload := map[string]interface{}{
		"round":     round,
		"title":     title,
		"topic":     topic,
		"timestamp": d.Clock.Now().UTC().Format("2006-01-02T15:04:05Z07:00"),
		"results":   results,
	}
	jb, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	if err := d.FS.WriteFile(d.Path(fmt.Sprintf("round_%d.json", round)), jb, 0644); err != nil {
		return err
	}
	var lines []string
	lines = append(lines, fmt.Sprintf("# Round %d — %s", round, title))
	lines = append(lines, fmt.Sprintf("*%s*", d.Clock.Now().UTC().Format("2006-01-02T15:04:05Z07:00")))
	if round >= 0 && round < len(speakingOrder) {
		for _, name := range speakingOrder[round] {
			if resp, ok := results[name]; ok {
				lines = append(lines, "", "---", fmt.Sprintf("## %s", strings.ToUpper(name)), "", resp)
			}
		}
	}
	for name, resp := range results {
		if round >= len(speakingOrder) || !sliceContains(speakingOrder[round], name) {
			lines = append(lines, "", "---", fmt.Sprintf("## %s", strings.ToUpper(name)), "", resp)
		}
	}
	return d.FS.WriteFile(d.Path(fmt.Sprintf("round_%d.md", round)), []byte(strings.Join(lines, "\n")), 0644)
}

// WriteRoundModel writes round_N_model.txt and optionally round_N_model_reasoning.txt.
func (d Dir) WriteRoundModel(round int, model string, text string, reasoning string) error {
	if err := d.FS.MkdirAll(d.Root, 0755); err != nil {
		return err
	}
	if err := d.FS.WriteFile(d.Path(fmt.Sprintf("round_%d_%s.txt", round, model)), []byte(text), 0644); err != nil {
		return err
	}
	if reasoning != "" {
		return d.FS.WriteFile(d.Path(fmt.Sprintf("round_%d_%s_reasoning.txt", round, model)), []byte(reasoning), 0644)
	}
	return nil
}

// WriteRoundSummary writes round_N_summary.md.
func (d Dir) WriteRoundSummary(round int, summary string) error {
	if err := d.FS.MkdirAll(d.Root, 0755); err != nil {
		return err
	}
	body := fmt.Sprintf("# Round %d — Summary\n\n%s", round, summary)
	return d.FS.WriteFile(d.Path(fmt.Sprintf("round_%d_summary.md", round)), []byte(body), 0644)
}

// WriteAnonymization writes anonymization_map.md and anonymization_map.json.
func (d Dir) WriteAnonymization(masterMap, reverseMap map[string]string, mappingText string) error {
	if err := d.FS.MkdirAll(d.Root, 0755); err != nil {
		return err
	}
	if err := d.FS.WriteFile(d.Path("anonymization_map.md"), []byte(mappingText), 0644); err != nil {
		return err
	}
	payload := map[string]interface{}{"master_map": masterMap, "reverse_map": reverseMap}
	jb, _ := json.MarshalIndent(payload, "", "  ")
	return d.FS.WriteFile(d.Path("anonymization_map.json"), jb, 0644)
}

// WriteVerdict writes VERDICT.md (synthesis + votes + weighted tally).
func (d Dir) WriteVerdict(topic string, mappingText string, r4 map[string]string, r5 map[string]string, totalCost float64, voteDetails []string, verdictTitle, synthLabel, voteLabel string) error {
	if err := d.FS.MkdirAll(d.Root, 0755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# " + verdictTitle + "\n")
	b.WriteString(fmt.Sprintf("*%s*\n\n", d.Clock.Now().UTC().Format("2006-01-02T15:04:05Z07:00")))
	if len(topic) > 200 {
		topic = topic[:200] + "..."
	}
	b.WriteString(fmt.Sprintf("**Topic:** %s\n\n", topic))
	if mappingText != "" {
		b.WriteString(mappingText + "\n\n")
	}
	b.WriteString("## " + synthLabel + " (Round 4)\n\n")
	for name, resp := range r4 {
		b.WriteString(fmt.Sprintf("### %s's Synthesis\n\n%s\n\n---\n\n", strings.ToUpper(name), resp))
	}
	b.WriteString("\n## " + voteLabel + "\n\n")
	for name, resp := range r5 {
		b.WriteString(fmt.Sprintf("### %s\n\n%s\n\n---\n\n", strings.ToUpper(name), resp))
	}
	b.WriteString("\n## Weighted Tally\n")
	b.WriteString(strings.Join(voteDetails, "\n"))
	b.WriteString(fmt.Sprintf("\n\n**Total debate cost: $%.4f**\n", totalCost))
	return d.FS.WriteFile(d.Path("VERDICT.md"), []byte(b.String()), 0644)
}

// VoteTally computes weighted YES/NO from r5 responses.
// Supports both YES/NO (strategy preset) and BET/PASS (polymarket preset).
// Tries JSON first (from CallWithResponseFormat/VoteSchema), then falls back to regex/plain text.
// Returns non-nil details slice so callers can safely range or len(details).
func VoteTally(r5 map[string]string) (weightedYes, weightedNo float64, details []string) {
	details = []string{}
	confRe := regexp.MustCompile(`(?i)CONFIDENCE[:\s]*(\d+)(?:\s*/\s*100)?`)
	for name, resp := range r5 {
		var vote struct {
			Vote       string `json:"vote"`
			Confidence int    `json:"confidence"`
		}
		if err := json.Unmarshal([]byte(resp), &vote); err == nil && vote.Vote != "" {
			if vote.Confidence <= 0 {
				vote.Confidence = 50
			}
			vote.Confidence = min(100, max(0, vote.Confidence))
			w := float64(vote.Confidence)
			switch strings.ToUpper(vote.Vote) {
			case "YES", "BET":
				label := strings.ToUpper(vote.Vote)
				weightedYes += w
				details = append(details, fmt.Sprintf("- **%s**: %s @ %d/100 (weight: %d)", strings.ToUpper(name), label, vote.Confidence, vote.Confidence))
			case "NO", "PASS":
				label := strings.ToUpper(vote.Vote)
				weightedNo += w
				details = append(details, fmt.Sprintf("- **%s**: %s @ %d/100 (weight: %d)", strings.ToUpper(name), label, vote.Confidence, vote.Confidence))
			default:
				details = append(details, fmt.Sprintf("- **%s**: UNCLEAR (confidence: %d/100)", strings.ToUpper(name), vote.Confidence))
			}
			continue
		}
		// Fallback: regex-based parsing for plain-text responses
		u := strings.ToUpper(resp)
		conf := 50
		if m := confRe.FindStringSubmatch(resp); len(m) > 1 {
			fmt.Sscanf(m[1], "%d", &conf) // nolint
		}
		conf = min(100, max(0, conf))
		// Strip markdown bold markers for cleaner matching
		clean := strings.ReplaceAll(u, "**", "")
		// Match "VOTE: X", "VOTE:X", or standalone bold "X" (from stripped **X**)
		yes := strings.Contains(clean, "VOTE: YES") || strings.Contains(clean, "VOTE:YES") || strings.Contains(u, "**YES**")
		bet := strings.Contains(clean, "VOTE: BET") || strings.Contains(clean, "VOTE:BET") || strings.Contains(u, "**BET**")
		no := strings.Contains(clean, "VOTE: NO") || strings.Contains(clean, "VOTE:NO") || strings.Contains(u, "**NO**")
		pass := strings.Contains(clean, "VOTE: PASS") || strings.Contains(clean, "VOTE:PASS") || strings.Contains(u, "**PASS**")
		// Also match "Verdict: DEPLOY" and "Verdict: PASS" patterns from polymarket
		deploy := strings.Contains(clean, "VERDICT: DEPLOY") || strings.Contains(u, "**DEPLOY**")
		verdictPass := strings.Contains(clean, "VERDICT: PASS") || strings.Contains(clean, "VERDICT: REDUCE")
		if yes || bet || deploy {
			label := "YES"
			if bet {
				label = "BET"
			} else if deploy {
				label = "DEPLOY"
			}
			weightedYes += float64(conf)
			details = append(details, fmt.Sprintf("- **%s**: %s @ %d/100 (weight: %d)", strings.ToUpper(name), label, conf, conf))
		} else if no || pass || verdictPass {
			label := "NO"
			if pass || verdictPass {
				label = "PASS"
			}
			weightedNo += float64(conf)
			details = append(details, fmt.Sprintf("- **%s**: %s @ %d/100 (weight: %d)", strings.ToUpper(name), label, conf, conf))
		} else {
			details = append(details, fmt.Sprintf("- **%s**: UNCLEAR (confidence: %d/100)", strings.ToUpper(name), conf))
		}
	}
	return weightedYes, weightedNo, details
}

// WriteCostReport writes cost_report.md.
func (d Dir) WriteCostReport(report string) error {
	return d.FS.WriteFile(d.Path("cost_report.md"), []byte(report), 0644)
}

// WriteKnowledgeBase writes knowledge_base.json.
func (d Dir) WriteKnowledgeBase(data []byte) error {
	return d.FS.WriteFile(d.Path("knowledge_base.json"), data, 0644)
}

// DebugDir returns session/debug and ensures it exists.
func (d Dir) DebugDir() (string, error) {
	debug := d.Path("debug")
	return debug, d.FS.MkdirAll(debug, 0755)
}

// AppendDebugLog appends a JSON line to session/debug/round_N.jsonl.
func (d Dir) AppendDebugLog(round int, line string) error {
	debug, err := d.DebugDir()
	if err != nil {
		return err
	}
	return d.FS.AppendFile(filepath.Join(debug, fmt.Sprintf("round_%d.jsonl", round)), []byte(line+"\n"), 0644)
}

// defaultSpeakingOrder returns the Strategy preset's speaking order as a fallback.
func defaultSpeakingOrder() [][]string {
	return [][]string{
		{"gemini", "deepseek", "kimi", "gpt", "opus", "grok"},
		{"kimi", "gpt", "opus", "gemini", "grok", "deepseek"},
		{"deepseek", "grok", "gemini", "kimi", "opus", "gpt"},
		{"opus", "gpt", "grok", "kimi", "gemini", "deepseek"},
		{"gpt", "opus"},
		{"gemini", "grok", "kimi", "gpt", "opus", "deepseek"},
	}
}

func sliceContains(s []string, x string) bool {
	for _, v := range s {
		if v == x {
			return true
		}
	}
	return false
}
