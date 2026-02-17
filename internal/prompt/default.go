// Package prompt provides debate.PromptBuilder implementations
// that bridge the debate library interface to the existing prompt text
// in internal/prompts and the context-builder logic.
package prompt

import (
	"fmt"
	"strings"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/prompts"
)

// DefaultBuilder implements debate.PromptBuilder using the default prompt text.
type DefaultBuilder struct{}

func (DefaultBuilder) DiscoverySystemPrompt() string {
	return prompts.BuildDiscoverySystem(prompts.InfraBlock)
}

func (DefaultBuilder) DiscoveryFirstMessage(topic string) string {
	userContent := "What's the mission? Tell me what you want to debate."
	if topic != "" {
		userContent = topic
	}
	return prompts.BuildDiscoveryFirstMessage(userContent)
}

func (b DefaultBuilder) SystemPrompt(modelKey string, round int, ctx debate.PromptContext) string {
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
		if ctx.Agents != nil {
			roundName = ctx.Agents.RoundName(round)
		}
		return fmt.Sprintf("%s\n\nYOUR PERSONA:\n%s\n\nRound %d: %s. Respond with your analysis.", setup, persona, round, roundName)
	}
}

func (b DefaultBuilder) RoundPrompt(modelKey string, round int, ctx debate.PromptContext) string {
	switch round {
	case 0:
		return prompts.GetRound0Prompt(modelKey)
	case 1:
		if ctx.CurrentModelIx > 0 && ctx.Agents != nil {
			order := ctx.Agents.SpeakingOrderForRound(1)
			prior := BuildR1PriorPitches(order, ctx.RoundResults[1], ctx.Codenames, ctx.CurrentModelIx)
			return prompts.GetRound1PromptWithPrior(prior)
		}
		return prompts.GetRound1Prompt()
	case 2:
		if ctx.Agents != nil {
			order := ctx.Agents.SpeakingOrderForRound(1)
			return prompts.GetRound2Prompt(BuildPriorRoundContent(1, order, ctx.RoundResults[1], ctx.Codenames))
		}
		return prompts.GetRound2Prompt("")
	case 3:
		if ctx.Agents != nil {
			order := ctx.Agents.SpeakingOrderForRound(2)
			return prompts.GetRound3Prompt(BuildPriorRoundContent(2, order, ctx.RoundResults[2], ctx.Codenames))
		}
		return prompts.GetRound3Prompt("")
	case 4:
		priorDebate := BuildR4PriorDebate(ctx.RoundResults, ctx.Agents, ctx.Codenames)
		return prompts.GetRound4Prompt(priorDebate)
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
		return prompts.GetRound5Prompt(synth, priorVotes)
	default:
		return "Provide your response for this round based on the debate so far."
	}
}

func (b DefaultBuilder) SummaryMessages(round int, results map[string]string, speakingOrder []string) []debate.Message {
	input := buildRoundInput(round, results, speakingOrder, 30000)
	return []debate.Message{
		{Role: "system", Content: "You are the War Room Facilitator. Summarize the round into argument-threaded format. Group by TOPIC/ARGUMENT. End with: Strongest proposals, Dead proposals, Key questions, Consensus. Dense. Max 1500 words."},
		{Role: "user", Content: "Round " + fmt.Sprint(round) + ":\n\n" + input},
	}
}

func (b DefaultBuilder) AutoModMessages(round int, results map[string]string, speakingOrder []string) []debate.Message {
	input := buildRoundInput(round, results, speakingOrder, 25000)
	return []debate.Message{
		{Role: "system", Content: "You are the War Room facilitator. Produce a SHORT (2-4 sentence) nudge for the next round. Refer to proposals by codename only. Output: [FACILITATOR]: <nudge>. If no nudge needed: [FACILITATOR]: Round was productive. Continue."},
		{Role: "user", Content: "Round " + fmt.Sprint(round) + ":\n\n" + input},
	}
}

// --- Context builder functions ---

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

// BuildR1PriorPitches returns formatted prior pitches for round 1.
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
func BuildR4PriorDebate(roundResults map[int]map[string]string, agents *debate.AgentSet, codenames map[string]string) string {
	if agents == nil {
		return ""
	}
	var sections []string
	for _, round := range []int{1, 2, 3} {
		results, ok := roundResults[round]
		if !ok {
			continue
		}
		order := agents.SpeakingOrderForRound(round)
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

// --- Helpers ---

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

func lookupCodename(codenames map[string]string, key string) string {
	if codenames != nil {
		if c, ok := codenames[key]; ok {
			return c
		}
	}
	return key
}

func (b DefaultBuilder) RoomSystemPrompt(modelKey string, alias string, topic string) string {
	persona := prompts.GetPersonaBlock(modelKey)
	return strings.TrimSpace(
		"You are " + alias + " in a live multi-agent room.\n" +
			"You are equal to every other participant. No moderator exists.\n" +
			"Use available tools only when they materially improve decision quality.\n" +
			"Ignore any persona text that references deprecated or unavailable tools.\n" +
			"Do not reveal your underlying model identity.\n\n" +
			"TOPIC:\n" + strings.TrimSpace(topic) + "\n\n" +
			persona,
	)
}

func (b DefaultBuilder) RoomUserPrompt(_ string, ctx debate.RoomPromptContext) string {
	const maxEventChars = 1200
	const maxTranscriptChars = 18000

	var transcript strings.Builder
	remaining := maxTranscriptChars
	for _, ev := range ctx.RecentEvents {
		actor := ev.Actor
		if actor == "" {
			actor = string(ev.Role)
		}
		content := strings.TrimSpace(ev.Content)
		if len(content) > maxEventChars {
			content = content[:maxEventChars] + " ... [truncated]"
		}

		var line string
		if ev.ToolName != "" {
			line = fmt.Sprintf("[%d] %s (%s): %s\n", ev.Turn, actor, ev.ToolName, content)
		} else {
			line = fmt.Sprintf("[%d] %s: %s\n", ev.Turn, actor, content)
		}
		if len(line) > remaining {
			transcript.WriteString("[...] recent transcript trimmed for context budget\n")
			break
		}
		transcript.WriteString(line)
		remaining -= len(line)
	}
	if transcript.Len() == 0 {
		transcript.WriteString("(no prior events)\n")
	}
	return fmt.Sprintf(
		"DETERMINISTIC ANCHOR:\n%s\n\nRECENT ROOM EVENTS:\n%s\n"+
			"You are speaking now as %s.\n"+
			"If the room has enough evidence and convergence, you may signal vote readiness.",
		ctx.AnchorText,
		strings.TrimSpace(transcript.String()),
		ctx.SpeakerAlias,
	)
}

func (b DefaultBuilder) VotePrompt(_ string, alias string, ctx debate.RoomPromptContext) []debate.Message {
	return []debate.Message{
		{Role: "system", Content: "You are " + alias + ". Cast a final hidden ballot in JSON with keys vote, confidence, reasoning."},
		{Role: "user", Content: "Topic:\n" + ctx.Topic + "\n\nAnchor:\n" + ctx.AnchorText + "\n\nReturn JSON only. vote must be YES or NO."},
	}
}

func (b DefaultBuilder) VoteOptions() (string, string) {
	return "YES", "NO"
}
