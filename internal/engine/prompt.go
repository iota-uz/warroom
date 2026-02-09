package engine

import (
	"fmt"
	"strings"

	"github.com/iota-uz/warroom/internal/prompts"
)

// PromptBuilder assembles system and user prompts for each round.
// Implementations can customize prompt templates, add context from
// external sources, or support entirely different debate styles.
type PromptBuilder interface {
	// SystemPrompt returns the system prompt for a model in a given round.
	SystemPrompt(modelKey string, round int, ctx PromptContext) string
	// RoundPrompt returns the user prompt for a model in a given round.
	RoundPrompt(modelKey string, round int, ctx PromptContext) string
	// DiscoverySystemPrompt returns the system prompt for the discovery phase.
	DiscoverySystemPrompt() string
	// DiscoveryFirstMessage returns the first user message for discovery.
	DiscoveryFirstMessage(topic string) string
	// SummaryMessages builds the messages for round summarization.
	SummaryMessages(round int, results map[string]string, speakingOrder []string) []Message
	// AutoModMessages builds the messages for auto-moderator analysis.
	AutoModMessages(round int, results map[string]string, speakingOrder []string) []Message
}

// Message is a role+content pair used in prompt building.
type Message struct {
	Role    string
	Content string
}

// PromptContext provides the state needed for prompt assembly.
type PromptContext struct {
	Topic          string
	CurrentModelIx int
	RoundResults   map[int]map[string]string
	RoundSummaries map[int]string
	Codenames      map[string]string // model key → codename
	Structure      DebateStructure
}

// DefaultPromptBuilder implements PromptBuilder using the prompts package.
type DefaultPromptBuilder struct{}

func (DefaultPromptBuilder) DiscoverySystemPrompt() string {
	return prompts.BuildDiscoverySystem(prompts.InfraBlock)
}

func (DefaultPromptBuilder) DiscoveryFirstMessage(topic string) string {
	userContent := "What's the mission? Tell me what you want to debate."
	if topic != "" {
		userContent = topic
	}
	return prompts.BuildDiscoveryFirstMessage(userContent)
}

func (b DefaultPromptBuilder) SystemPrompt(modelKey string, round int, ctx PromptContext) string {
	switch round {
	case 0:
		return prompts.GetSystemPromptR0(modelKey, ctx.Topic)
	case 1:
		r0 := ctx.RoundResults[0]
		dossier := BuildResearchDossier(r0, prompts.ResearchAssignments, 3000)
		priorCtx := "You are the first to speak."
		if ctx.CurrentModelIx > 0 {
			priorCtx = "Proposals have already been made — see the user message. Acknowledge and respond to them."
		}
		return prompts.GetSystemPromptR1(modelKey, ctx.Topic, dossier, priorCtx)
	case 2:
		return prompts.GetSystemPromptR2(modelKey, ctx.Topic)
	case 3:
		return prompts.GetSystemPromptR3(modelKey, ctx.Topic)
	case 4:
		return prompts.GetSystemPromptR4(modelKey, ctx.Topic)
	case 5:
		return prompts.GetSystemPromptR5(modelKey, ctx.Topic)
	default:
		setup := prompts.BuildSetupBlock(ctx.Topic, prompts.InfraBlock, prompts.ToolsBlock, round)
		persona := prompts.GetPersonaBlock(modelKey)
		roundName := ""
		if ctx.Structure != nil {
			roundName = ctx.Structure.RoundName(round)
		}
		return fmt.Sprintf("%s\n\nYOUR PERSONA:\n%s\n\nRound %d: %s. Respond with your analysis.", setup, persona, round, roundName)
	}
}

func (b DefaultPromptBuilder) RoundPrompt(modelKey string, round int, ctx PromptContext) string {
	switch round {
	case 0:
		return prompts.GetRound0Prompt(modelKey)
	case 1:
		if ctx.CurrentModelIx > 0 {
			order := ctx.Structure.SpeakingOrder(1)
			prior := BuildR1PriorPitches(order, ctx.RoundResults[1], ctx.Codenames, ctx.CurrentModelIx)
			return prompts.GetRound1PromptWithPrior(prior)
		}
		return prompts.GetRound1Prompt()
	case 2:
		order := ctx.Structure.SpeakingOrder(1)
		return prompts.GetRound2Prompt(BuildPriorRoundContent(1, order, ctx.RoundResults[1], ctx.Codenames))
	case 3:
		order := ctx.Structure.SpeakingOrder(2)
		return prompts.GetRound3Prompt(BuildPriorRoundContent(2, order, ctx.RoundResults[2], ctx.Codenames))
	case 4:
		priorDebate := BuildR4PriorDebate(ctx.RoundResults, ctx.Structure, ctx.Codenames)
		return prompts.GetRound4Prompt(priorDebate)
	case 5:
		synth := ""
		for _, t := range ctx.RoundResults[4] {
			synth += "\n### Synthesis Plan:\n" + t + "\n\n---\n"
		}
		order5 := ctx.Structure.SpeakingOrder(5)
		priorVotes := BuildR5PriorVotes(order5, ctx.RoundResults[5], ctx.Codenames, ctx.CurrentModelIx)
		return prompts.GetRound5Prompt(synth, priorVotes)
	default:
		return "Provide your response for this round based on the debate so far."
	}
}

func (b DefaultPromptBuilder) SummaryMessages(round int, results map[string]string, speakingOrder []string) []Message {
	input := buildRoundInput(round, results, speakingOrder, 30000)
	return []Message{
		{Role: "system", Content: "You are the War Room Moderator. Summarize the round into argument-threaded format. Group by TOPIC/ARGUMENT. End with: Strongest proposals, Dead proposals, Key questions, Consensus. Dense. Max 1500 words."},
		{Role: "user", Content: "Round " + fmt.Sprint(round) + ":\n\n" + input},
	}
}

func (b DefaultPromptBuilder) AutoModMessages(round int, results map[string]string, speakingOrder []string) []Message {
	input := buildRoundInput(round, results, speakingOrder, 25000)
	return []Message{
		{Role: "system", Content: "You are the War Room auto-moderator. Produce a SHORT (2-4 sentence) nudge for the next round. Refer to proposals by codename only. Output: [AUTO-MODERATOR]: <nudge>. If no nudge needed: [AUTO-MODERATOR]: Round was productive. Continue."},
		{Role: "user", Content: "Round " + fmt.Sprint(round) + ":\n\n" + input},
	}
}

// buildRoundInput assembles round results in speaker order for summary/automod prompts.
func buildRoundInput(round int, results map[string]string, speakingOrder []string, maxLen int) string {
	var parts []string
	seen := make(map[string]bool)
	for _, k := range speakingOrder {
		if v, ok := results[k]; ok {
			parts = append(parts, "---\n### "+k+"\n"+v)
			seen[k] = true
		}
	}
	for k, v := range results {
		if !seen[k] {
			parts = append(parts, "---\n### "+k+"\n"+v)
		}
	}
	input := strings.Join(parts, "\n")
	if len(input) > maxLen {
		input = input[:maxLen] + "\n... [truncated]"
	}
	return input
}

// --- Context builder functions (moved from tui/context_builders.go) ---

// BuildResearchDossier formats round 0 results as a research dossier string.
func BuildResearchDossier(r0 map[string]string, researchAssignments map[string]string, maxChars int) string {
	if r0 == nil {
		return "(no research available)"
	}
	var parts []string
	for name, text := range r0 {
		a := researchAssignments[name]
		if a == "" {
			a = "RESEARCH"
		}
		truncated := text
		if len(truncated) > maxChars {
			truncated = truncated[:maxChars] + "\n... [truncated]"
		}
		parts = append(parts, fmt.Sprintf("**%s — %s:**\n%s", strings.ToUpper(name), a, truncated))
	}
	return strings.Join(parts, "\n\n---\n\n")
}

// BuildPriorRoundContent formats one round's results in stable speaker order.
// Each entry is truncated to MaxTargetedContextChars to prevent context explosion
// (e.g. Opus receiving 417K tokens when it sees 5 prior models' full outputs).
func BuildPriorRoundContent(round int, order []string, results map[string]string, codenames map[string]string) string {
	if order == nil || results == nil {
		return ""
	}
	var parts []string
	for _, key := range order {
		text, ok := results[key]
		if !ok {
			continue
		}
		if len(text) > prompts.MaxTargetedContextChars {
			text = text[:prompts.MaxTargetedContextChars] + "\n... [truncated]"
		}
		code := lookupCodename(codenames, key)
		parts = append(parts, "Proposal "+code+":\n\n"+text)
	}
	return strings.Join(parts, "\n\n")
}

// BuildR1PriorPitches returns formatted prior pitches for round 1 (only indices < currentModelIx).
// Each prior pitch is truncated to MaxTargetedContextChars.
func BuildR1PriorPitches(order []string, results map[string]string, codenames map[string]string, currentModelIx int) string {
	if order == nil || results == nil {
		return ""
	}
	var parts []string
	for i := 0; i < currentModelIx && i < len(order); i++ {
		key := order[i]
		text, ok := results[key]
		if !ok {
			continue
		}
		if len(text) > prompts.MaxTargetedContextChars {
			text = text[:prompts.MaxTargetedContextChars] + "\n... [truncated]"
		}
		code := lookupCodename(codenames, key)
		parts = append(parts, "Proposal "+code+":\n\n"+text)
	}
	return strings.Join(parts, "\n\n")
}

// BuildR5PriorVotes returns formatted prior votes for round 5.
func BuildR5PriorVotes(order []string, results map[string]string, codenames map[string]string, currentModelIx int) string {
	if order == nil || results == nil {
		return ""
	}
	var parts []string
	for i := 0; i < currentModelIx && i < len(order); i++ {
		key := order[i]
		text, ok := results[key]
		if !ok {
			continue
		}
		code := lookupCodename(codenames, key)
		parts = append(parts, "Proposal "+code+":\n\n"+text)
	}
	return strings.Join(parts, "\n\n")
}

// BuildR4PriorDebate returns formatted R1+R2+R3 content for the synthesis round.
func BuildR4PriorDebate(roundResults map[int]map[string]string, structure DebateStructure, codenames map[string]string) string {
	if structure == nil {
		return ""
	}
	var sections []string
	for _, round := range []int{1, 2, 3} {
		results, ok := roundResults[round]
		if !ok {
			continue
		}
		order := structure.SpeakingOrder(round)
		if order == nil {
			continue
		}
		s := BuildPriorRoundContent(round, order, results, codenames)
		if s == "" {
			continue
		}
		titles := []string{"Round 1 — Pitches:", "Round 2 — Challenges:", "Round 3 — Convergence:"}
		title := titles[0]
		if round >= 1 && round <= 3 {
			title = titles[round-1]
		}
		sections = append(sections, title+"\n\n"+s)
	}
	return strings.Join(sections, "\n\n---\n\n")
}

// lookupCodename returns the codename for a key, falling back to the key itself.
func lookupCodename(codenames map[string]string, key string) string {
	if codenames != nil {
		if c, ok := codenames[key]; ok {
			return c
		}
	}
	return key
}
