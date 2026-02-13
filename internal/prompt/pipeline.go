package prompt

import (
	"sort"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/debate/steps"
	"github.com/iota-uz/warroom/internal/config"
	"github.com/iota-uz/warroom/internal/openrouter"
	"github.com/iota-uz/warroom/internal/preset"
)

// PipelineOpts configures pipeline construction.
type PipelineOpts struct {
	Preset        *preset.Preset
	NoDiscovery   bool
	TopicFilePath string
	ResumeSession string
	InitialTopic  string
	ToolSchemas   []debate.ToolSchema // debate tool schemas (warroom_search, calculate, warroom_recall)
}

// BuildPipeline constructs a debate.Pipeline from the given options.
// This is the entry point that replaces the old engine.startPhase() routing.
func BuildPipeline(opts PipelineOpts) debate.Pipeline {
	agents := BuildAgentSet(opts.Preset)
	prompter := buildPrompter(opts.Preset)
	discoveryModel := config.Models["opus"]

	p := debate.Pipeline{}

	// Phase 1: Topic acquisition.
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

	// Discovery (skip if --no-discovery, or resuming, or topic loaded from file).
	discoveryTools := openrouter.ToolSchemasFromOpenAI(openrouter.DiscoveryTools)
	p.Append(debate.StepDef{
		StepName: "discovery",
		New: func() debate.Step {
			return steps.NewDiscovery(discoveryModel, prompter, discoveryTools, 5)
		},
		Skip: func(s *debate.State) bool {
			return opts.NoDiscovery || opts.ResumeSession != "" || opts.TopicFilePath != ""
		},
	})

	// Smoke test.
	smokeModel := config.Models["opus"]
	p.Append(debate.StepDef{
		StepName: "smoke-test",
		New:      func() debate.Step { return steps.NewSmoke(smokeModel) },
		Skip: func(s *debate.State) bool {
			return opts.ResumeSession != "" // skip smoke on resume
		},
	})

	// Setup (persist topic + anonymization).
	debaterKeys := agents.DebaterKeys()
	p.Append(debate.StepDef{
		StepName: "setup",
		New:      func() debate.Step { return steps.NewSetup(debaterKeys) },
		Skip: func(s *debate.State) bool {
			return opts.ResumeSession != "" // skip setup on resume (already loaded)
		},
	})

	// Rounds + summary + automod.
	moderatorID := agents.ModeratorModelID
	summarizerID := agents.SummarizerModelID
	roundCount := agents.RoundCount()

	for i := 0; i < roundCount; i++ {
		round := i
		roundName := agents.RoundName(round)
		order := agents.SpeakingOrderForRound(round)
		useTools := agents.UseTools(round)
		maxTokens := agents.MaxTokens(round)

		modelIDs := make(map[string]string)
		for _, key := range order {
			modelIDs[key] = agents.ModelID(key)
		}

		var schemas []debate.ToolSchema
		if useTools {
			schemas = opts.ToolSchemas
		}

		// Rounds 1 (Pitch) and the last round (Vote) have same-round
		// dependencies: later models see earlier models' outputs.
		// All other rounds only use prior-round data and can run in parallel.
		parallel := round != 1 && round != roundCount-1

		p.Append(debate.StepDef{
			StepName: "round-" + roundName,
			New: func() debate.Step {
				return steps.NewRound(steps.RoundConfig{
					Round:       round,
					Name:        roundName,
					Order:       order,
					Tools:       useTools,
					ModelIDs:    modelIDs,
					MaxTokens:   maxTokens,
					Prompter:    prompter,
					Agents:      agents,
					ToolSchemas: schemas,
					Parallel:    parallel,
				})
			},
			Skip: func(s *debate.State) bool {
				// On resume, skip rounds already completed.
				if opts.ResumeSession != "" && s.CurrentRound > round {
					return true
				}
				return false
			},
		})

		// Summary + AutoMod after each round except the last.
		if round < roundCount-1 {
			p.Append(debate.StepDef{
				StepName: "summary-" + roundName,
				New: func() debate.Step {
					return steps.NewSummary(round, summarizerID, prompter, agents)
				},
				Skip: func(s *debate.State) bool {
					return opts.ResumeSession != "" && s.CurrentRound > round
				},
			})
			p.Append(debate.StepDef{
				StepName: "automod-" + roundName,
				New: func() debate.Step {
					return steps.NewAutoMod(round, moderatorID, prompter, agents)
				},
				Skip: func(s *debate.State) bool {
					return opts.ResumeSession != "" && s.CurrentRound > round
				},
			})
		}
	}

	// Verdict.
	modelIDLookup := func(key string) string { return agents.ModelID(key) }
	p.Append(debate.StepDef{
		StepName: "verdict",
		New:      func() debate.Step { return steps.NewVote(agents, modelIDLookup) },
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
		debaters[i] = debate.Agent{
			Key:     k,
			ModelID: config.Models[k],
			Color:   config.ModelColors[k],
		}
	}
	roundNames := make(map[int]string, len(config.RoundNames))
	for k, v := range config.RoundNames {
		roundNames[k] = v
	}
	toolRounds := map[int]bool{0: true, 1: true, 2: true, 3: true, 4: true}
	maxTokens := map[int]int{5: 4000}

	return &debate.AgentSet{
		Debaters:               debaters,
		ModeratorModelID:       config.ModeratorModel,
		SummarizerModelID:      config.SummarizerModel,
		RoundNames:             roundNames,
		SpeakingOrder:          config.SpeakingOrderByRound,
		MaxTokensByRound:       maxTokens,
		DefaultMaxTokens:       16000,
		ToolRounds:             toolRounds,
		VerdictTitle:           "INVESTMENT VERDICT",
		VerdictSynthesisLabel:  "Synthesis Round",
		VerdictVoteLabel:       "Final Vote",
		HasNativeSearch:        config.HasNativeSearch,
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
		debaters = append(debaters, debate.Agent{
			Key:     k,
			ModelID: config.Models[k],
			Color:   config.ModelColors[k],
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
		Debaters:               debaters,
		ModeratorModelID:       config.ModeratorModel,
		SummarizerModelID:      config.SummarizerModel,
		RoundNames:             roundNames,
		SpeakingOrder:          p.SpeakingOrderByRound,
		MaxTokensByRound:       maxTokens,
		DefaultMaxTokens:       16000,
		ToolRounds:             toolRounds,
		VerdictTitle:           p.VerdictTitle,
		VerdictSynthesisLabel:  p.VerdictSynthesisLabel,
		VerdictVoteLabel:       p.VerdictVoteLabel,
		HasNativeSearch:        config.HasNativeSearch,
	}
}

func buildPrompter(p *preset.Preset) debate.PromptBuilder {
	if p != nil {
		return NewPresetBuilder(p)
	}
	return DefaultBuilder{}
}
