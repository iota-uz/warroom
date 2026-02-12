package main

import (
	"regexp"
	"strings"
)

// Patterns for extracting the final answer from verdict text.
var (
	// FINAL_ANSWER: <answer> — explicit tag we can add to prompts. Captures to end of line.
	finalAnswerRe = regexp.MustCompile(`(?im)FINAL[_\s]ANSWER\s*[:=]\s*(.+?)$`)
	// "The answer is X" pattern — captures to end of line.
	answerIsRe = regexp.MustCompile(`(?im)(?:the\s+)?answer\s+is\s*[:=]?\s*(.+?)$`)
	// Boxed answer start marker (extraction uses depth-tracking, not regex).
	boxedStartRe = regexp.MustCompile(`\\boxed\{`)
	// Letter answer for multiple choice: (A), (B), etc. with word boundary.
	letterRe = regexp.MustCompile(`\b([A-D])\b`)
	// Numeric answer: standalone number (possibly negative, decimal, fraction)
	numericRe = regexp.MustCompile(`(-?\d+(?:\.\d+)?(?:/\d+)?)`)
)

// ExtractAnswer attempts to extract the predicted answer from verdict text.
// It tries patterns in order of specificity.
func ExtractAnswer(verdict string, benchmark string) string {
	// Try FINAL_ANSWER tag first
	if m := finalAnswerRe.FindStringSubmatch(verdict); m != nil {
		return cleanAnswer(m[1])
	}

	// Try boxed answer (common in math) — handles nested braces
	if boxed := extractBoxed(verdict); boxed != "" {
		return cleanAnswer(boxed)
	}

	// Try "the answer is" pattern
	if m := answerIsRe.FindStringSubmatch(verdict); m != nil {
		return cleanAnswer(m[1])
	}

	// Benchmark-specific extraction
	switch benchmark {
	case "gpqa":
		return extractGPQA(verdict)
	case "gsm8k":
		return extractNumeric(verdict)
	case "math":
		return extractMath(verdict)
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
	// Use the last occurrence (most likely to be the final answer).
	start := locs[len(locs)-1][1] // position after "{"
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

// extractGPQA extracts a letter answer (A/B/C/D) for multiple-choice.
func extractGPQA(text string) string {
	// Look for the last letter mention (usually the conclusion)
	matches := letterRe.FindAllStringSubmatch(text, -1)
	if len(matches) > 0 {
		return strings.ToUpper(matches[len(matches)-1][1])
	}
	return ""
}

// extractNumeric extracts the last numeric value from text.
func extractNumeric(text string) string {
	matches := numericRe.FindAllStringSubmatch(text, -1)
	if len(matches) > 0 {
		return matches[len(matches)-1][1]
	}
	return ""
}

// extractMath extracts a math answer, preferring boxed, then numeric.
func extractMath(text string) string {
	if boxed := extractBoxed(text); boxed != "" {
		return cleanAnswer(boxed)
	}
	return extractNumeric(text)
}

// cleanAnswer trims whitespace and trailing punctuation from extracted answers.
func cleanAnswer(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, ".,;:!?")
	s = strings.TrimSpace(s)
	return s
}
