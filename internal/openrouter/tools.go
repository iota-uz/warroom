package openrouter

import (
	"encoding/json"

	openai "github.com/sashabaranov/go-openai"
)

// DebateTools are the tools debate models get (with warroom_search).
var DebateTools = []openai.Tool{
	{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "warroom_search",
			Description: "Request research from the War Room's research assistant. Performs deep web search and returns a concise factual brief. Results are cached. Use for verifying claims, checking prices/rates, finding market data.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","description":"Specific research question"},"context":{"type":"string","description":"Brief context: why you need this"}},"required":["query"]}`),
		},
	},
	{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "calculate",
			Description: "Evaluate a mathematical expression. Use for EV calculations, compound interest, fee computations. Supports +, -, *, /, **, %, abs(), min(), max(), round().",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"expression":{"type":"string","description":"Python math expression"}},"required":["expression"]}`),
		},
	},
	{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "warroom_recall",
			Description: "Recall specific details from earlier debate rounds. Use when you need to reference a claim, number, or argument from a prior round.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","description":"What specific information do you need from prior rounds?"}},"required":["query"]}`),
		},
	},
}

// DebateToolsNoSearch is for models with native web search (no warroom_search).
var DebateToolsNoSearch = []openai.Tool{
	DebateTools[1], // calculate
	DebateTools[2], // warroom_recall
}

// DiscoveryTools are the tools available during discovery (Opus interview).
var DiscoveryTools = []openai.Tool{
	{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "ask_user",
			Description: "Ask the operator structured questions to clarify their debate topic. Present 1-4 questions with predefined options. An 'Other' free-text option is always added automatically — do NOT include it in the options array. Ask the most important clarifying questions FIRST. You can call ask_user multiple times if needed.",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"questions": {
						"type": "array",
						"description": "1-4 questions to ask the operator",
						"items": {
							"type": "object",
							"properties": {
								"question": {
									"type": "string",
									"description": "Clear question ending with ?"
								},
								"header": {
									"type": "string",
									"description": "Short label for tab navigation, max 12 chars"
								},
								"options": {
									"type": "array",
									"description": "2-4 predefined answer choices",
									"items": {
										"type": "object",
										"properties": {
											"label": {
												"type": "string",
												"description": "1-5 word choice label. Put '(Recommended)' at the end of your recommended option."
											},
											"description": {
												"type": "string",
												"description": "What this option means or implies"
											}
										},
										"required": ["label", "description"]
									},
									"minItems": 2,
									"maxItems": 4
								},
								"multiSelect": {
									"type": "boolean",
									"description": "false for single-select (pick one), true for multi-select (pick multiple). Default false."
								}
							},
							"required": ["question", "header", "options", "multiSelect"]
						},
						"minItems": 1,
						"maxItems": 4
					}
				},
				"required": ["questions"]
			}`),
		},
	},
	{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        "update_topic",
			Description: "Create or edit the debate brief. Call with just new_text to set the entire brief. Call with old_text and new_text to find-and-replace a section. You can call this multiple times — each call updates the current brief. The last version when you stop is what the debaters receive. Start building the brief early — even a rough draft after the first answer. Refine it as you gather more info.",
			Parameters: json.RawMessage(`{
				"type": "object",
				"properties": {
					"old_text": {
						"type": "string",
						"description": "Text to find and replace in the current brief. Omit or leave empty to set/overwrite the entire brief."
					},
					"new_text": {
						"type": "string",
						"description": "Replacement text (when old_text is provided) or the full new brief (when old_text is omitted/empty)."
					}
				},
				"required": ["new_text"]
			}`),
		},
	},
}
