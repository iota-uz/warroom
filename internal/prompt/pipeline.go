package prompt

import (
	"sort"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/debate/steps"
	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/preset"
)

// PipelineOpts configures pipeline construction.
type PipelineOpts struct {
	Preset        *preset.Preset
	TopicFilePath string
	ResumeSession string
	InitialTopic  string
	ToolSchemas   []debate.ToolSchema
}

// BuildPipeline constructs a debate.Pipeline from the given options.
// Single-room only: load optional source topic/session, then run chat room.
func BuildPipeline(opts PipelineOpts) debate.Pipeline {
	agents := BuildAgentSet(opts.Preset)
	prompter := buildPrompter(opts.Preset)

	p := debate.Pipeline{}

	if opts.ResumeSession != "" {
		p.Append(debate.StepDef{
			StepName: "load-session",
			New:      func() debate.Step { return steps.NewLoadSession(opts.ResumeSession) },
		})
	}
	if opts.TopicFilePath != "" {
		p.Append(debate.StepDef{
			StepName: "load-topic",
			New:      func() debate.Step { return steps.NewLoadTopic(opts.TopicFilePath) },
			Skip:     func(s *debate.State) bool { return opts.ResumeSession != "" },
		})
	}

	// Setup initializes pseudonyms and persists initial state.
	debaterKeys := agents.DebaterKeys()
	p.Append(debate.StepDef{
		StepName: "setup",
		New:      func() debate.Step { return steps.NewSetup(debaterKeys) },
		Skip:     func(s *debate.State) bool { return opts.ResumeSession != "" },
	})

	p.Append(debate.StepDef{
		StepName: "chat-room",
		New: func() debate.Step {
			return steps.NewChatRoom(steps.ChatRoomConfig{
				Agents:      agents,
				Prompter:    prompter,
				ToolSchemas: opts.ToolSchemas,
			})
		},
	})

	return p
}

// BuildAgentSet creates a debate.AgentSet from config and an optional preset.
func BuildAgentSet(p *preset.Preset) *debate.AgentSet {
	if p != nil {
		return agentSetFromPreset(p)
	}
	return defaultAgentSet()
}

func defaultAgentSet() *debate.AgentSet {
	keys := []string{"deepseek", "kimi", "gpt", "opus", "gemini", "grok"}
	debaters := make([]debate.Agent, len(keys))
	for i, k := range keys {
		spec := config.MustModelByKey(k)
		debaters[i] = debate.Agent{
			Key:     k,
			ModelID: spec.ID,
			Color:   spec.Color,
		}
	}
	roundNames := make(map[int]string, len(config.RoundNames))
	for k, v := range config.RoundNames {
		roundNames[k] = v
	}
	toolRounds := map[int]bool{0: true, 1: true, 2: true, 3: true, 4: true}
	maxTokens := map[int]int{5: 4000}

	return &debate.AgentSet{
		Debaters:              debaters,
		ModeratorModelID:      config.MustModelByKey("moderator").ID,
		SummarizerModelID:     config.MustModelByKey("summarizer").ID,
		RoundNames:            roundNames,
		SpeakingOrder:         config.SpeakingOrderByRound,
		MaxTokensByRound:      maxTokens,
		DefaultMaxTokens:      16000,
		ToolRounds:            toolRounds,
		VerdictTitle:          "INVESTMENT VERDICT",
		VerdictSynthesisLabel: "Synthesis Round",
		VerdictVoteLabel:      "Final Vote",
		HasNativeSearch:       func(id string) bool { has, _ := config.HasNativeSearchByID(id); return has },
	}
}

func agentSetFromPreset(p *preset.Preset) *debate.AgentSet {
	// Build debater list from the unique keys across all speaking orders.
	keySet := make(map[string]bool)
	for _, order := range p.SpeakingOrderByRound {
		for _, k := range order {
			keySet[k] = true
		}
	}
	// Sort keys for deterministic codename assignment.
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var debaters []debate.Agent
	for _, k := range keys {
		spec := config.MustModelByKey(k)
		debaters = append(debaters, debate.Agent{
			Key:     k,
			ModelID: spec.ID,
			Color:   spec.Color,
		})
	}

	roundNames := make(map[int]string, len(p.RoundNames))
	for k, v := range p.RoundNames {
		roundNames[k] = v
	}

	toolRounds := make(map[int]bool)
	for i := 0; i < p.RoundCount(); i++ {
		if p.UseTools(i) {
			toolRounds[i] = true
		}
	}

	maxTokens := make(map[int]int)
	lastRound := p.RoundCount() - 1
	maxTokens[lastRound] = 4000 // final vote always 4000

	return &debate.AgentSet{
		Debaters:              debaters,
		ModeratorModelID:      config.MustModelByKey("moderator").ID,
		SummarizerModelID:     config.MustModelByKey("summarizer").ID,
		RoundNames:            roundNames,
		SpeakingOrder:         p.SpeakingOrderByRound,
		MaxTokensByRound:      maxTokens,
		DefaultMaxTokens:      16000,
		ToolRounds:            toolRounds,
		VerdictTitle:          p.VerdictTitle,
		VerdictSynthesisLabel: p.VerdictSynthesisLabel,
		VerdictVoteLabel:      p.VerdictVoteLabel,
		HasNativeSearch:       func(id string) bool { has, _ := config.HasNativeSearchByID(id); return has },
	}
}

func buildPrompter(p *preset.Preset) debate.PromptBuilder {
	if p != nil {
		return NewPresetBuilder(p)
	}
	return DefaultBuilder{}
}
