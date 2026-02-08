package debate

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/iota-uz/warroom2/internal/openrouter"
)

const maxToolResultChars = 3000

// Executor implements openrouter.ToolExecutor for debate tools.
type Executor struct {
	KB             *KnowledgeBase
	DebateHistory  map[int]map[string]string
	CostTracker    *CostTracker
	RoundForRecord int
}

func (e *Executor) ExecuteTool(name string, args map[string]interface{}, sourceModel string, round int) (string, error) {
	switch name {
	case "warroom_search", "web_search":
		return e.toolWarroomSearch(args, sourceModel, round)
	case "calculate":
		return e.toolCalculate(args)
	case "warroom_recall":
		return e.toolWarroomRecall(args, round)
	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

func (e *Executor) toolWarroomSearch(args map[string]interface{}, sourceModel string, round int) (string, error) {
	query, _ := args["query"].(string)
	context, _ := args["context"].(string)
	query = strings.TrimSpace(query)
	if query == "" {
		return "Error: empty query", nil
	}
	if e.KB != nil {
		if cached := e.KB.Lookup(query); cached != "" {
			return "[CACHED — already researched]\n" + cached, nil
		}
	}

	// Call Sonar Pro
	userContent := query
	if context != "" {
		userContent = query + "\n\nContext: " + context
	}
	msgs := []openrouter.Message{{Role: "user", Content: userContent}}
	content, pt, ct, err := openrouter.Call("sonar", msgs, 4000)
	if err != nil {
		return "Research failed: " + err.Error(), nil
	}
	if e.CostTracker != nil {
		e.CostTracker.Record(e.RoundForRecord, "sonar_pro", pt, ct)
		e.CostTracker.ToolCallsCount++
	}

	// Summarize with Flash (abbreviated)
	summarizePrompt := "Condense the following research into a concise factual brief (300-500 words). Focus on specific numbers, data points. Strip opinions."
	summarizeMsgs := []openrouter.Message{
		{Role: "system", Content: summarizePrompt},
		{Role: "user", Content: "Research query: " + query + "\n\nRaw research:\n" + trunc(content, 12000)},
	}
	summary, _, _, sumErr := openrouter.Call("moderator", summarizeMsgs, 1500)
	if sumErr != nil {
		summary = trunc(content, maxToolResultChars)
	}
	if e.KB != nil {
		e.KB.Store(ResearchBrief{
			Query: query, Context: context, Summary: summary,
			SourceModel: sourceModel, Round: round, CostUSD: 0.01,
		})
	}
	return summary, nil
}

func (e *Executor) toolCalculate(args map[string]interface{}) (string, error) {
	expr, _ := args["expression"].(string)
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return "Error: empty expression", nil
	}
	// Allow only safe chars: 0-9 . + - * / % ( ) space and letters for abs, min, max, round
	for _, r := range expr {
		if unicode.IsDigit(r) || r == '.' || r == '+' || r == '-' || r == '*' || r == '/' || r == '%' || r == '(' || r == ')' || r == ' ' || r == ',' || unicode.IsLetter(r) {
			continue
		}
		return "Error: unsafe expression (only math and abs/min/max/round allowed)", nil
	}
	result, err := safeEval(expr)
	if err != nil {
		return "Calculation error: " + err.Error(), nil
	}
	return result, nil
}

// safeEval evaluates a restricted math expression: numbers, + - * / % ** ( ) and abs, min, max, round.
func safeEval(expr string) (string, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return "", fmt.Errorf("empty")
	}
	// Replace ** with a placeholder to tokenize
	expr = strings.ReplaceAll(expr, "**", "§")
	v, err := evalExpr(expr)
	if err != nil {
		return "", err
	}
	return strconv.FormatFloat(v, 'f', -1, 64), nil
}

func evalExpr(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if len(s) >= 4 && s[:3] == "abs" && s[3] == '(' {
		inner, _, err := matchParen(s[3:])
		if err != nil {
			return 0, err
		}
		v, err := evalExpr(inner)
		if err != nil {
			return 0, err
		}
		return math.Abs(v), nil
	}
	if len(s) >= 3 && s[:3] == "min" && s[3] == '(' {
		inner, _, err := matchParen(s[3:])
		if err != nil {
			return 0, err
		}
		a, b, err := parseTwoArgs(inner)
		if err != nil {
			return 0, err
		}
		return math.Min(a, b), nil
	}
	if len(s) >= 3 && s[:3] == "max" && s[3] == '(' {
		inner, _, err := matchParen(s[3:])
		if err != nil {
			return 0, err
		}
		a, b, err := parseTwoArgs(inner)
		if err != nil {
			return 0, err
		}
		return math.Max(a, b), nil
	}
	if len(s) >= 5 && s[:5] == "round" && s[5] == '(' {
		inner, _, err := matchParen(s[5:])
		if err != nil {
			return 0, err
		}
		v, err := evalExpr(inner)
		if err != nil {
			return 0, err
		}
		return math.Round(v), nil
	}
	return evalAddSub(s)
}

func matchParen(s string) (inner string, end int, err error) {
	s = strings.TrimSpace(s)
	if len(s) < 1 || s[0] != '(' {
		return "", 0, fmt.Errorf("expected (")
	}
	depth := 1
	for i := 1; i < len(s); i++ {
		if s[i] == '(' {
			depth++
		} else if s[i] == ')' {
			depth--
			if depth == 0 {
				return strings.TrimSpace(s[1:i]), i, nil
			}
		}
	}
	return "", 0, fmt.Errorf("unmatched paren")
}

func parseTwoArgs(inner string) (a, b float64, err error) {
	comma := strings.Index(inner, ",")
	if comma < 0 {
		return 0, 0, fmt.Errorf("expected two args")
	}
	a, err = evalExpr(strings.TrimSpace(inner[:comma]))
	if err != nil {
		return 0, 0, err
	}
	b, err = evalExpr(strings.TrimSpace(inner[comma+1:]))
	if err != nil {
		return 0, 0, err
	}
	return a, b, nil
}

func evalAddSub(s string) (float64, error) {
	// Split by + and - (lowest precedence), recurse for * / % §
	parts, ops := splitTopLevel(s, '+', '-')
	if len(parts) == 0 {
		return 0, fmt.Errorf("empty")
	}
	v, err := evalMulDiv(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, err
	}
	for i := 0; i < len(ops); i++ {
		next, err := evalMulDiv(strings.TrimSpace(parts[i+1]))
		if err != nil {
			return 0, err
		}
		if ops[i] == '+' {
			v += next
		} else {
			v -= next
		}
	}
	return v, nil
}

func evalMulDiv(s string) (float64, error) {
	parts, ops := splitTopLevel(s, '*', '/', '%', '§')
	if len(parts) == 0 {
		return 0, fmt.Errorf("empty")
	}
	v, err := evalUnary(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, err
	}
	for i := 0; i < len(ops); i++ {
		next, err := evalUnary(strings.TrimSpace(parts[i+1]))
		if err != nil {
			return 0, err
		}
		switch ops[i] {
		case '*':
			v *= next
		case '/':
			if next == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			v /= next
		case '%':
			v = math.Mod(v, next)
		case '§':
			v = math.Pow(v, next)
		}
	}
	return v, nil
}

func evalUnary(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if len(s) > 0 && s[0] == '-' {
		v, err := evalUnary(strings.TrimSpace(s[1:]))
		if err != nil {
			return 0, err
		}
		return -v, nil
	}
	if len(s) > 0 && s[0] == '(' {
		inner, _, err := matchParen(s)
		if err != nil {
			return 0, err
		}
		return evalExpr(inner)
	}
	// number
	return strconv.ParseFloat(s, 64)
}

func splitTopLevel(s string, sep ...rune) ([]string, []rune) {
	var parts []string
	var ops []rune
	last := 0
	depth := 0
	for i, r := range s {
		if r == '(' {
			depth++
		} else if r == ')' {
			depth--
		} else if depth == 0 {
			for _, op := range sep {
				if r == op {
					parts = append(parts, s[last:i])
					ops = append(ops, r)
					last = i + 1
					break
				}
			}
		}
	}
	parts = append(parts, s[last:])
	return parts, ops
}

func (e *Executor) toolWarroomRecall(args map[string]interface{}, round int) (string, error) {
	query, _ := args["query"].(string)
	query = strings.TrimSpace(query)
	if query == "" {
		return "Error: empty query", nil
	}
	if e.DebateHistory == nil {
		return "No debate history available yet.", nil
	}
	var historyParts []string
	for rn := 0; rn < round; rn++ {
		results, ok := e.DebateHistory[rn]
		if !ok {
			continue
		}
		historyParts = append(historyParts, fmt.Sprintf("\n\n=== ROUND %d ===", rn))
		for name, resp := range results {
			historyParts = append(historyParts, fmt.Sprintf("\n--- %s ---\n%s", name, trunc(resp, 4000)))
		}
	}
	historyText := strings.Join(historyParts, "\n")
	if len(historyText) > 100000 {
		historyText = historyText[:100000] + "\n... [truncated]"
	}
	if strings.TrimSpace(historyText) == "" {
		return "No relevant debate history found.", nil
	}
	sys := "You are a debate historian. Return ONLY the relevant excerpts that answer the query. Include round number and model name. Max 800 words."
	msgs := []openrouter.Message{
		{Role: "system", Content: sys},
		{Role: "user", Content: "Query: " + query + "\n\nDEBATE HISTORY:\n" + historyText},
	}
	out, pt, ct, err := openrouter.Call("moderator", msgs, 2000)
	if err != nil {
		return "Recall failed: " + err.Error(), nil
	}
	if e.CostTracker != nil {
		e.CostTracker.Record(e.RoundForRecord, "moderator", pt, ct)
	}
	return out, nil
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

