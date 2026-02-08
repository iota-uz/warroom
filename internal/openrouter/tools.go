package openrouter

import "encoding/json"

// ToolDefinition is one tool in the OpenRouter tools array.
type ToolDefinition struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage  `json:"parameters,omitempty"`
}

// DebateTools are the tools debate models get (with warroom_search).
var DebateTools = []ToolDefinition{
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "warroom_search",
			Description: "Request research from the War Room's research assistant. Performs deep web search and returns a concise factual brief. Results are cached. Use for verifying claims, checking prices/rates, finding market data.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","description":"Specific research question"},"context":{"type":"string","description":"Brief context: why you need this"}},"required":["query"]}`),
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "calculate",
			Description: "Evaluate a mathematical expression. Use for EV calculations, compound interest, fee computations. Supports +, -, *, /, **, %, abs(), min(), max(), round().",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"expression":{"type":"string","description":"Python math expression"}},"required":["expression"]}`),
		},
	},
	{
		Type: "function",
		Function: ToolFunction{
			Name:        "warroom_recall",
			Description: "Recall specific details from earlier debate rounds. Use when you need to reference a claim, number, or argument from a prior round.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","description":"What specific information do you need from prior rounds?"}},"required":["query"]}`),
		},
	},
}

// DebateToolsNoSearch is for models with native web search (no warroom_search).
var DebateToolsNoSearch = []ToolDefinition{
	DebateTools[1], // calculate
	DebateTools[2], // warroom_recall
}
