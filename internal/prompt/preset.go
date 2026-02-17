package prompt

import (
	"fmt"
	"strings"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/preset"
)

// PresetBuilder implements debate.PromptBuilder using a preset's templates.
type PresetBuilder struct {
	Preset *preset.Preset
}

// NewPresetBuilder returns a debate.PromptBuilder that builds prompts from the given preset.
func NewPresetBuilder(p *preset.Preset) *PresetBuilder {
	return &PresetBuilder{Preset: p}
}

func (b *PresetBuilder) DiscoverySystemPrompt() string {
	if b.Preset == nil {
		return DefaultBuilder{}.DiscoverySystemPrompt()
	}
	return fmt.Sprintf(b.Preset.DiscoverySystem, b.Preset.InfraBlock)
}

func (b *PresetBuilder) DiscoveryFirstMessage(topic string) string {
	return DefaultBuilder{}.DiscoveryFirstMessage(topic)
}

func (b *PresetBuilder) SystemPrompt(modelKey string, round int, ctx debate.PromptContext) string {
	if b.Preset == nil {
		return DefaultBuilder{}.SystemPrompt(modelKey, round, ctx)
	}
	setup := presetSetupBlock(ctx.Topic, b.Preset.InfraBlock, b.Preset.ToolsBlock, round)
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
		if ctx.Agents != nil {
			roundName = ctx.Agents.RoundName(round)
		}
		return fmt.Sprintf("%s\n\nYOUR PERSONA:\n%s\n\nRound %d: %s. Respond with your analysis.", setup, persona, round, roundName)
	}
}

func (b *PresetBuilder) RoundPrompt(modelKey string, round int, ctx debate.PromptContext) string {
	if b.Preset == nil {
		return DefaultBuilder{}.RoundPrompt(modelKey, round, ctx)
	}
	switch round {
	case 0:
		assignment := b.Preset.GetResearchAssignment(modelKey)
		return fmt.Sprintf(b.Preset.UserR0, assignment)
	case 1:
		if ctx.CurrentModelIx > 0 && ctx.Agents != nil {
			order := ctx.Agents.SpeakingOrderForRound(1)
			prior := BuildR1PriorPitches(order, ctx.RoundResults[1], ctx.Codenames, ctx.CurrentModelIx)
			return fmt.Sprintf(b.Preset.UserR1Prior, prior)
		}
		return b.Preset.UserR1
	case 2:
		if ctx.Agents != nil {
			order := ctx.Agents.SpeakingOrderForRound(1)
			return fmt.Sprintf(b.Preset.UserR2, BuildPriorRoundContent(1, order, ctx.RoundResults[1], ctx.Codenames))
		}
		return fmt.Sprintf(b.Preset.UserR2, "")
	case 3:
		if ctx.Agents != nil {
			order := ctx.Agents.SpeakingOrderForRound(2)
			return fmt.Sprintf(b.Preset.UserR3, BuildPriorRoundContent(2, order, ctx.RoundResults[2], ctx.Codenames))
		}
		return fmt.Sprintf(b.Preset.UserR3, "")
	case 4:
		priorDebate := BuildR4PriorDebate(ctx.RoundResults, ctx.Agents, ctx.Codenames)
		return fmt.Sprintf(b.Preset.UserR4, priorDebate)
	case 5:
		synth := ""
		for _, t := range ctx.RoundResults[4] {
			synth += "\n### Synthesis Plan:\n" + t + "\n\n---\n"
		}
		var priorVotes string
		if ctx.Agents != nil {
			order5 := ctx.Agents.SpeakingOrderForRound(5)
			priorVotes = BuildR5PriorVotes(order5, ctx.RoundResults[5], ctx.Codenames, ctx.CurrentModelIx)
		}
		return fmt.Sprintf(b.Preset.UserR5, synth, priorVotes)
	default:
		return "Provide your response for this round based on the debate so far."
	}
}

func (b *PresetBuilder) SummaryMessages(round int, results map[string]string, speakingOrder []string) []debate.Message {
	input := buildRoundInput(round, results, speakingOrder, 30000)
	sys := "You are the War Room Facilitator. Summarize the round into argument-threaded format. Group by TOPIC/ARGUMENT. End with: Strongest proposals, Dead proposals, Key questions, Consensus. Dense. Max 1500 words."
	if b.Preset != nil && b.Preset.SummarySystem != "" {
		sys = b.Preset.SummarySystem
	}
	return []debate.Message{
		{Role: "system", Content: sys},
		{Role: "user", Content: "Round " + fmt.Sprint(round) + ":\n\n" + input},
	}
}

func (b *PresetBuilder) AutoModMessages(round int, results map[string]string, speakingOrder []string) []debate.Message {
	input := buildRoundInput(round, results, speakingOrder, 25000)
	sys := "You are the War Room facilitator. Produce a SHORT (2-4 sentence) nudge for the next round. Refer to proposals by codename only. Output: [FACILITATOR]: <nudge>. If no nudge needed: [FACILITATOR]: Round was productive. Continue."
	if b.Preset != nil && b.Preset.AutoModSystem != "" {
		sys = b.Preset.AutoModSystem
	}
	return []debate.Message{
		{Role: "system", Content: sys},
		{Role: "user", Content: "Round " + fmt.Sprint(round) + ":\n\n" + input},
	}
}

func presetSetupBlock(topic, infraBlock, toolsBlock string, roundN int) string {
	if topic == "" {
		topic = "(default topic)"
	}
	topic = strings.TrimSpace(topic)
	if roundN >= 2 {
		return topic + "\n\n" + toolsBlock
	}
	return infraBlock + "\n\n" + topic + "\n\n" + toolsBlock
}

func (b *PresetBuilder) RoomSystemPrompt(modelKey string, alias string, topic string) string {
	persona := ""
	if b.Preset != nil {
		persona = b.Preset.GetPersonaBlock(modelKey)
	}
	if persona == "" {
		persona = DefaultBuilder{}.RoomSystemPrompt(modelKey, alias, topic)
	}
	return strings.TrimSpace(
		"You are " + alias + " in a live multi-agent room.\n" +
			"You are equal to every other participant. No moderator exists.\n" +
			"Use available tools only when they materially improve decision quality.\n" +
			"Ignore any persona text that references deprecated or unavailable tools.\n" +
			"Use pseudonyms only.\n\nTOPIC:\n" + strings.TrimSpace(topic) + "\n\n" +
			persona,
	)
}

func (b *PresetBuilder) RoomUserPrompt(modelKey string, ctx debate.RoomPromptContext) string {
	return DefaultBuilder{}.RoomUserPrompt(modelKey, ctx)
}

func (b *PresetBuilder) VotePrompt(modelKey string, alias string, ctx debate.RoomPromptContext) []debate.Message {
	yes, no := b.VoteOptions()
	return []debate.Message{
		{Role: "system", Content: "You are " + alias + ". Cast a final hidden ballot in JSON with keys vote, confidence, reasoning."},
		{Role: "user", Content: fmt.Sprintf("Topic:\n%s\n\nAnchor:\n%s\n\nReturn JSON only. vote must be %s or %s.", ctx.Topic, ctx.AnchorText, yes, no)},
	}
}

func (b *PresetBuilder) VoteOptions() (string, string) {
	if b.Preset != nil && b.Preset.ID == preset.Polymarket {
		return "BET", "PASS"
	}
	return "YES", "NO"
}
