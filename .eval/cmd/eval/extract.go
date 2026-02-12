package main

import (
	"encoding/json"
	"log"
	"sort"
	"strings"

	"github.com/iota-uz/warroom/internal/openrouter"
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
	"mmlu_pro": "Extract the final answer letter (A through J) from the debate analysis below. Return just the single letter.",
	"gpqa":     "Extract the final answer letter (A, B, C, or D) from the debate analysis below. Return just the single letter.",
	"math":     "Extract the final mathematical answer from the debate analysis below. Return just the answer value.",
}

// ExtractAnswer extracts the predicted answer from debate round results using
// a cheap LLM call with structured output.
func ExtractAnswer(question string, roundResults map[int]map[string]string, benchmark string) string {
	// Build analysis text from Round 0 (research round) responses.
	analysisText := buildAnalysisText(roundResults)
	if analysisText == "" {
		return ""
	}

	return extractWithLLM(question, analysisText, benchmark)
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

func cleanAnswer(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, ".,;:!?")
	s = strings.TrimSpace(s)
	return s
}
