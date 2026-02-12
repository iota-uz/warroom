package engine

import (
	"fmt"

	"github.com/iota-uz/warroom/internal/preset"
)

// PresetPromptBuilder implements PromptBuilder using a preset's templates and engine helpers.
// Used when the Engine is run with a PresetFormat so prompts match the selected debate mode.
type PresetPromptBuilder struct {
	Preset *preset.Preset
}

// NewPresetPromptBuilder returns a PromptBuilder that builds prompts from the given preset.
func NewPresetPromptBuilder(p *preset.Preset) *PresetPromptBuilder {
	return &PresetPromptBuilder{Preset: p}
}

func (b *PresetPromptBuilder) DiscoverySystemPrompt() string {
	if b.Preset == nil {
		return DefaultPromptBuilder{}.DiscoverySystemPrompt()
	}
	return fmt.Sprintf(b.Preset.DiscoverySystem, b.Preset.InfraBlock)
}

func (b *PresetPromptBuilder) DiscoveryFirstMessage(topic string) string {
	return DefaultPromptBuilder{}.DiscoveryFirstMessage(topic)
}

func (b *PresetPromptBuilder) SystemPrompt(modelKey string, round int, ctx PromptContext) string {
	if b.Preset == nil {
		return DefaultPromptBuilder{}.SystemPrompt(modelKey, round, ctx)
	}
	setup := buildSetupBlock(ctx.Topic, b.Preset.InfraBlock, b.Preset.ToolsBlock, round)
	persona := b.Preset.GetPersonaBlock(modelKey)
	archetype := b.Preset.GetArchetype(modelKey)
	assignment := b.Preset.GetResearchAssignment(modelKey)

	switch round {
	case 0:
		return fmt.Sprintf(b.Preset.SystemR0, modelKey, archetype, assignment, setup, persona)
	case 1:
		r0 := ctx.RoundResults[0]
		dossier := BuildResearchDossier(r0, b.Preset.ResearchAssignments, 3000)
		priorCtx := "You are the first to speak."
		if ctx.CurrentModelIx > 0 {
			priorCtx = "Proposals have already been made — see the user message. Acknowledge and respond to them."
		}
		return fmt.Sprintf(b.Preset.SystemR1, modelKey, archetype, priorCtx, setup, persona, dossier)
	case 2:
		return fmt.Sprintf(b.Preset.SystemR2, modelKey, archetype, setup, persona)
	case 3:
		return fmt.Sprintf(b.Preset.SystemR3, modelKey, archetype, setup, persona)
	case 4:
		return fmt.Sprintf(b.Preset.SystemR4, modelKey, archetype, setup, persona)
	case 5:
		return fmt.Sprintf(b.Preset.SystemR5, modelKey, archetype, setup, persona)
	default:
		roundName := ""
		if ctx.Structure != nil {
			roundName = ctx.Structure.RoundName(round)
		}
		return fmt.Sprintf("%s\n\nYOUR PERSONA:\n%s\n\nRound %d: %s. Respond with your analysis.", setup, persona, round, roundName)
	}
}

func (b *PresetPromptBuilder) RoundPrompt(modelKey string, round int, ctx PromptContext) string {
	if b.Preset == nil {
		return DefaultPromptBuilder{}.RoundPrompt(modelKey, round, ctx)
	}
	switch round {
	case 0:
		assignment := b.Preset.GetResearchAssignment(modelKey)
		return fmt.Sprintf(b.Preset.UserR0, assignment)
	case 1:
		if ctx.CurrentModelIx > 0 {
			order := ctx.Structure.SpeakingOrder(1)
			prior := BuildR1PriorPitches(order, ctx.RoundResults[1], ctx.Codenames, ctx.CurrentModelIx)
			return fmt.Sprintf(b.Preset.UserR1Prior, prior)
		}
		return b.Preset.UserR1
	case 2:
		order := ctx.Structure.SpeakingOrder(1)
		return fmt.Sprintf(b.Preset.UserR2, BuildPriorRoundContent(1, order, ctx.RoundResults[1], ctx.Codenames))
	case 3:
		order := ctx.Structure.SpeakingOrder(2)
		return fmt.Sprintf(b.Preset.UserR3, BuildPriorRoundContent(2, order, ctx.RoundResults[2], ctx.Codenames))
	case 4:
		priorDebate := BuildR4PriorDebate(ctx.RoundResults, ctx.Structure, ctx.Codenames)
		return fmt.Sprintf(b.Preset.UserR4, priorDebate)
	case 5:
		synth := ""
		for _, t := range ctx.RoundResults[4] {
			synth += "\n### Synthesis Plan:\n" + t + "\n\n---\n"
		}
		order5 := ctx.Structure.SpeakingOrder(5)
		priorVotes := BuildR5PriorVotes(order5, ctx.RoundResults[5], ctx.Codenames, ctx.CurrentModelIx)
		return fmt.Sprintf(b.Preset.UserR5, synth, priorVotes)
	default:
		return "Provide your response for this round based on the debate so far."
	}
}

func (b *PresetPromptBuilder) SummaryMessages(round int, results map[string]string, speakingOrder []string) []Message {
	input := buildRoundInput(round, results, speakingOrder, 30000)
	sys := "You are the War Room Moderator. Summarize the round into argument-threaded format. Group by TOPIC/ARGUMENT. End with: Strongest proposals, Dead proposals, Key questions, Consensus. Dense. Max 1500 words."
	if b.Preset != nil && b.Preset.SummarySystem != "" {
		sys = b.Preset.SummarySystem
	}
	return []Message{
		{Role: "system", Content: sys},
		{Role: "user", Content: "Round " + fmt.Sprint(round) + ":\n\n" + input},
	}
}

func (b *PresetPromptBuilder) AutoModMessages(round int, results map[string]string, speakingOrder []string) []Message {
	input := buildRoundInput(round, results, speakingOrder, 25000)
	sys := "You are the War Room auto-moderator. Produce a SHORT (2-4 sentence) nudge for the next round. Refer to proposals by codename only. Output: [AUTO-MODERATOR]: <nudge>. If no nudge needed: [AUTO-MODERATOR]: Round was productive. Continue."
	if b.Preset != nil && b.Preset.AutoModSystem != "" {
		sys = b.Preset.AutoModSystem
	}
	return []Message{
		{Role: "system", Content: sys},
		{Role: "user", Content: "Round " + fmt.Sprint(round) + ":\n\n" + input},
	}
}

// buildSetupBlock mirrors prompts.BuildSetupBlock for preset infra/tools blocks.
func buildSetupBlock(topic, infraBlock, toolsBlock string, roundN int) string {
	if topic == "" {
		topic = "(default topic)"
	}
	if roundN >= 2 {
		return topic + "\n\n" + toolsBlock
	}
	return infraBlock + "\n\n" + topic + "\n\n" + toolsBlock
}
