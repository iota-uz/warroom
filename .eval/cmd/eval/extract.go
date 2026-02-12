package main

import (
	"encoding/json"
	"log"
	"regexp"
	"sort"
	"strings"

	"github.com/iota-uz/warroom/internal/openrouter"
)

// Patterns for regex-based answer extraction (fallback).
var (
	finalAnswerRe = regexp.MustCompile(`(?im)FINAL[_\s]ANSWER\s*[:=]\s*(.+?)$`)
	answerIsRe    = regexp.MustCompile(`(?im)(?:the\s+)?answer\s+is\s*[:=]?\s*(.+?)$`)
	boxedStartRe  = regexp.MustCompile(`\\boxed\{`)
	letterRe      = regexp.MustCompile(`\b([A-D])\b`)
	numericRe     = regexp.MustCompile(`(-?\d+(?:\.\d+)?(?:/\d+)?)`)
)

// answerSchema is the JSON schema for structured answer extraction.
var answerSchema = map[string]interface{}{
	"type": "object",
	"properties": map[string]interface{}{
		"answer": map[string]interface{}{"type": "string"},
	},
	"required":             []string{"answer"},
	"additionalProperties": false,
}

// extractionPrompts maps benchmark names to extraction instructions.
var extractionPrompts = map[string]string{
	"gsm8k": "Extract the final numeric answer to this math problem from the debate analysis below. Return just the number, nothing else.",
	"gpqa":  "Extract the final answer letter (A, B, C, or D) from the debate analysis below. Return just the single letter.",
	"math":  "Extract the final mathematical answer from the debate analysis below. Return just the answer value.",
}

// ExtractAnswer extracts the predicted answer from debate round results using
// a cheap LLM call with structured output. Falls back to regex if the LLM call fails.
func ExtractAnswer(question string, roundResults map[int]map[string]string, benchmark string) string {
	// Build analysis text from Round 0 (research round) responses.
	analysisText := buildAnalysisText(roundResults)
	if analysisText == "" {
		return ""
	}

	// Try LLM extraction first.
	if answer := extractWithLLM(question, analysisText, benchmark); answer != "" {
		return answer
	}

	// Fallback: regex extraction on the concatenated analysis text.
	return extractRegex(analysisText, benchmark)
}

// buildAnalysisText concatenates Round 0 model responses into a single text block.
func buildAnalysisText(roundResults map[int]map[string]string) string {
	r0, ok := roundResults[0]
	if !ok || len(r0) == 0 {
		return ""
	}

	// Sort keys for deterministic output.
	keys := make([]string, 0, len(r0))
	for k := range r0 {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	for _, k := range keys {
		sb.WriteString("--- ")
		sb.WriteString(k)
		sb.WriteString(" ---\n")
		sb.WriteString(r0[k])
		sb.WriteString("\n\n")
	}
	return sb.String()
}

// extractWithLLM calls a flash model with structured JSON output to extract the answer.
func extractWithLLM(question, analysisText, benchmark string) string {
	prompt, ok := extractionPrompts[benchmark]
	if !ok {
		prompt = "Extract the final answer from the debate analysis below."
	}

	messages := []openrouter.Message{
		{Role: "system", Content: prompt},
		{Role: "user", Content: "Question: " + question + "\n\nDebate analysis:\n" + analysisText},
	}

	content, _, _, err := openrouter.CallWithResponseFormat("moderator", messages, 256, answerSchema)
	if err != nil {
		log.Printf("extractWithLLM: LLM call failed: %v", err)
		return ""
	}

	var result struct {
		Answer string `json:"answer"`
	}
	if err := json.Unmarshal([]byte(content), &result); err != nil {
		log.Printf("extractWithLLM: JSON parse failed: %v", err)
		return ""
	}

	return cleanAnswer(result.Answer)
}

// extractRegex is the regex-based fallback for answer extraction.
func extractRegex(text string, benchmark string) string {
	if m := finalAnswerRe.FindStringSubmatch(text); m != nil {
		return cleanAnswer(m[1])
	}
	if boxed := extractBoxed(text); boxed != "" {
		return cleanAnswer(boxed)
	}
	if m := answerIsRe.FindStringSubmatch(text); m != nil {
		return cleanAnswer(m[1])
	}

	switch benchmark {
	case "gpqa":
		return extractGPQA(text)
	case "gsm8k":
		return extractNumeric(text)
	case "math":
		return extractMath(text)
	}
	return ""
}

// extractBoxed extracts the content of the last \boxed{...} in text,
// handling nested braces via depth tracking.
func extractBoxed(text string) string {
	locs := boxedStartRe.FindAllStringIndex(text, -1)
	if len(locs) == 0 {
		return ""
	}
	start := locs[len(locs)-1][1]
	depth := 1
	pos := start
	for pos < len(text) && depth > 0 {
		switch text[pos] {
		case '{':
			depth++
		case '}':
			depth--
		}
		pos++
	}
	if depth != 0 {
		return ""
	}
	return text[start : pos-1]
}

func extractGPQA(text string) string {
	matches := letterRe.FindAllStringSubmatch(text, -1)
	if len(matches) > 0 {
		return strings.ToUpper(matches[len(matches)-1][1])
	}
	return ""
}

func extractNumeric(text string) string {
	matches := numericRe.FindAllStringSubmatch(text, -1)
	if len(matches) > 0 {
		return matches[len(matches)-1][1]
	}
	return ""
}

func extractMath(text string) string {
	if boxed := extractBoxed(text); boxed != "" {
		return cleanAnswer(boxed)
	}
	return extractNumeric(text)
}

func cleanAnswer(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, ".,;:!?")
	s = strings.TrimSpace(s)
	return s
}
