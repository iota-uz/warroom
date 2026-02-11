package debate

import (
	"regexp"
	"strings"
)

// ─── Response validation ─────────────────────────────────────────────

// IsToolCallGarbage detects when a model outputs only JSON tool-call
// fragments instead of prose (GPT failure mode: spits tool JSON with
// no surrounding analysis).
func IsToolCallGarbage(content string) bool {
	trimmed := strings.TrimSpace(content)
	if len(trimmed) == 0 {
		return true
	}
	// Short content dominated by JSON-like patterns
	if len(trimmed) < 500 {
		jsonChars := 0
		for _, r := range trimmed {
			if r == '{' || r == '}' || r == '[' || r == ']' || r == '"' || r == ':' {
				jsonChars++
			}
		}
		if float64(jsonChars)/float64(len(trimmed)) > 0.3 {
			return true
		}
	}
	// Contains JSON tool call patterns with minimal prose
	toolCallPat := regexp.MustCompile(`(?i)"name"\s*:\s*"(warroom_search|calculate|warroom_recall|web_search|check_url|polymarket_fetch|polymarket_events|polymarket_search|polymarket_market)"`)
	matches := toolCallPat.FindAllString(trimmed, -1)
	// Also detect inline tool-call text (Kimi/DeepSeek failure mode: writing XML/function syntax as text)
	inlineToolPat := regexp.MustCompile(`(?i)(<\|?tool_call|<function\s+name=|functions\.\w+:|<\|tool_calls_section)`)
	inlineMatches := inlineToolPat.FindAllString(trimmed, -1)
	matches = append(matches, inlineMatches...)
	if len(matches) > 0 {
		// Count non-JSON prose lines
		proseLines := 0
		for _, line := range strings.Split(trimmed, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "{") || strings.HasPrefix(line, "}") ||
				strings.HasPrefix(line, "[") || strings.HasPrefix(line, "]") ||
				strings.HasPrefix(line, "\"") {
				continue
			}
			proseLines++
		}
		if proseLines < 5 {
			return true
		}
	}
	return false
}

// IsSynthesisGarbage detects garbage in R4 synthesis output (tool call
// fragments leaked into the verdict).
func IsSynthesisGarbage(content string) bool {
	if IsToolCallGarbage(content) {
		return true
	}
	trimmed := strings.TrimSpace(content)
	// Too short for a synthesis
	if len(trimmed) < 200 {
		return true
	}
	return false
}

// IsResponseValid checks if a model response meets minimum quality.
// minChars is the minimum acceptable length (e.g. 200 for debate rounds).
// toolUsed indicates the model called tools (allows shorter threshold).
func IsResponseValid(content string, minChars int, toolUsed bool) bool {
	trimmed := strings.TrimSpace(content)
	if IsToolCallGarbage(trimmed) {
		return false
	}
	threshold := minChars
	if toolUsed && threshold > 100 {
		threshold = 100
	}
	return len(trimmed) >= threshold
}

// ─── Response sanitization pipeline ──────────────────────────────────

// garbageTokenRe matches common garbage tokens GPT/etc. leak.
var garbageTokenRe = regexp.MustCompile(`<\|(?:im_start|im_end|endoftext|pad|sep|cls|unk|mask|end_header_id|start_header_id|eom_id|finetune_right_pad_id|diff_marker|eot_id)\|>`)

// nudgeLeakRe matches leaked nudge/system prompts echoed in output.
var nudgeLeakRe = regexp.MustCompile(`(?m)^\[?(MODERATOR|SYSTEM|AUTO-MODERATOR|NUDGE)\]?:?\s*.*$`)

// internalReasoningRe matches leaked chain-of-thought blocks.
var internalReasoningRe = regexp.MustCompile(`(?s)<(thinking|internal_reasoning|scratchpad|chain_of_thought)>.*?</(thinking|internal_reasoning|scratchpad|chain_of_thought)>`)

// CleanGarbageTokens strips known garbage tokens from model output.
func CleanGarbageTokens(content string) string {
	return garbageTokenRe.ReplaceAllString(content, "")
}

// StripNudgeLeaks removes lines that look like echoed system prompts.
func StripNudgeLeaks(content string) string {
	lines := strings.Split(content, "\n")
	var cleaned []string
	for _, line := range lines {
		if nudgeLeakRe.MatchString(line) {
			continue
		}
		cleaned = append(cleaned, line)
	}
	return strings.Join(cleaned, "\n")
}

// StripInternalReasoning removes leaked chain-of-thought XML blocks.
func StripInternalReasoning(content string) string {
	return internalReasoningRe.ReplaceAllString(content, "")
}

// SanitizeResponse runs the full sanitization pipeline on a model response.
func SanitizeResponse(content string) string {
	content = CleanGarbageTokens(content)
	content = StripNudgeLeaks(content)
	content = StripInternalReasoning(content)
	// Collapse excessive blank lines
	multiBlank := regexp.MustCompile(`\n{4,}`)
	content = multiBlank.ReplaceAllString(content, "\n\n\n")
	return strings.TrimSpace(content)
}

// MinRetryChars is the minimum content length for rounds 0-4.
// Responses shorter than this trigger a single retry without tools.
const MinRetryChars = 200

// ReasoningModels that can exhaust max_tokens on chain-of-thought,
// producing very short content. These get a short-response retry.
var ReasoningModels = map[string]bool{
	"deepseek": true,
}

// ─── Context safety ──────────────────────────────────────────────────

// MaxContextChars is the hard limit for total prompt content sent to
// context-limited models (DeepSeek, Kimi). Prevents 400K+ token prompts.
const MaxContextChars = 350000

// ContextLimitedModels that need truncation safety.
var ContextLimitedModels = map[string]bool{
	"deepseek": true,
	"kimi":     true,
}

// NeedsContextSafety returns true if the model needs context truncation.
func NeedsContextSafety(modelKey string) bool {
	return ContextLimitedModels[modelKey]
}

// TruncateContext truncates content to maxChars with a truncation marker.
func TruncateContext(content string, maxChars int) string {
	if len(content) <= maxChars {
		return content
	}
	return content[:maxChars] + "\n\n... [truncated for context safety]"
}
