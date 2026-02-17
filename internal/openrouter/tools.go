package openrouter

import (
	"encoding/json"

	openai "github.com/sashabaranov/go-openai"
)

// DebateTools are the shared single-room tools for every agent.
var DebateTools = []openai.Tool{
	{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "ask_user",
			Description: "Ask the operator one to four structured multiple-choice questions. Ask only when missing critical information.",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"questions": {
						"type": "array",
						"items": {
							"type": "object",
							"properties": {
								"question": {"type":"string"},
								"header": {"type":"string"},
								"options": {
									"type":"array",
									"items":{
										"type":"object",
										"properties":{
											"label":{"type":"string"},
											"description":{"type":"string"}
										},
										"required":["label","description"]
									},
									"minItems":2,
									"maxItems":4
								},
								"multiSelect": {"type":"boolean"}
							},
							"required":["question","header","options","multiSelect"]
						},
						"minItems":1,
						"maxItems":4
					}
				},
				"required":["questions"]
			}`),
		},
	},
	{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "calculate",
			Description: "Evaluate a math expression. Supports +, -, *, /, %, **, abs(), min(), max(), round().",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"expression":{"type":"string"}},"required":["expression"]}`),
		},
	},
	{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "transcript_search",
			Description: "Search the full uncompacted room transcript by query or regex. Use this instead of relying on short context windows.",
			Parameters: json.RawMessage(`{
				"type":"object",
				"properties":{
					"query":{"type":"string"},
					"regex":{"type":"string"},
					"limit":{"type":"integer"},
					"from_turn":{"type":"integer"},
					"to_turn":{"type":"integer"}
				}
			}`),
		},
	},
	{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "start_vote",
			Description: "Signal that you are ready to end discussion and begin final voting.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		},
	},
}

// DebateToolsNoSearch remains for legacy call sites; equivalent to DebateTools in chat_v2.
var DebateToolsNoSearch = DebateTools
