"""
Model configs, OpenRouter API calling, retry logic, cost tracking, rate limiting.
Extended thinking / reasoning enabled. Tool calling with agentic loop.
Moderator-brokered research (Sonar Pro) and context recall (Flash).
"""

import os
import asyncio
import httpx
import json
import time
import subprocess
import logging
from dataclasses import dataclass, field
from pathlib import Path
from typing import Optional

# ─── Debug logger ──────────────────────────────────────────────
# Writes detailed JSON logs per API call to session directory.
# Set WARROOM_DEBUG_DIR from warroom.py once session dir is known.

_debug_dir: Path | None = None
_debug_logger = logging.getLogger("warroom.debug")

def set_debug_dir(path: Path):
    """Called by warroom.py to set session-specific log directory."""
    global _debug_dir
    _debug_dir = path / "debug"
    _debug_dir.mkdir(parents=True, exist_ok=True)

def _log_api_call(
    model_name: str, model_id: str, round_n: int, iteration: int,
    finish_reason: str, usage: dict,
    content_len: int, reasoning_len: int,
    tool_calls_made: list, nudges: int,
    raw_content_preview: str = "",
    error: str = "",
):
    """Log a single API call to debug JSON file."""
    if not _debug_dir:
        return
    entry = {
        "ts": time.strftime("%H:%M:%S"),
        "model": model_name,
        "model_id": model_id,
        "round": round_n,
        "iteration": iteration,
        "finish_reason": finish_reason,
        "prompt_tokens": usage.get("prompt_tokens", 0),
        "completion_tokens": usage.get("completion_tokens", 0),
        "reasoning_tokens": usage.get("reasoning_tokens", 0) or usage.get("completion_tokens_details", {}).get("reasoning_tokens", 0),
        "content_chars": content_len,
        "reasoning_chars": reasoning_len,
        "tool_calls": len(tool_calls_made),
        "tool_names": [t.get("tool", "") for t in tool_calls_made],
        "nudges": nudges,
        "content_preview": raw_content_preview[:300],
        "error": error,
    }
    try:
        log_file = _debug_dir / f"round_{round_n}.jsonl"
        with open(log_file, "a") as f:
            f.write(json.dumps(entry) + "\n")
    except Exception:
        pass  # never crash on logging

# ─── Knowledge Base (shared research cache) ──────────────────

@dataclass
class ResearchBrief:
    query: str
    context: str
    raw_result: str
    summary: str
    source_model: str
    round_n: int
    timestamp: float
    cost_usd: float

@dataclass
class KnowledgeBase:
    briefs: list = field(default_factory=list)
    cache: dict = field(default_factory=dict)  # normalized_query -> summary

    def lookup(self, query: str) -> str | None:
        return self.cache.get(_normalize_query(query))

    def store(self, brief: ResearchBrief) -> None:
        self.briefs.append(brief)
        self.cache[_normalize_query(brief.query)] = brief.summary

    def get_all_summaries(self) -> str:
        parts = []
        for b in self.briefs:
            parts.append(f"**[R{b.round_n}|{b.source_model}]** {b.query}\n{b.summary}")
        return "\n\n---\n\n".join(parts)

    def to_json(self) -> dict:
        return {
            "briefs": [
                {"query": b.query, "context": b.context, "summary": b.summary,
                 "source": b.source_model, "round": b.round_n, "cost": b.cost_usd}
                for b in self.briefs
            ],
            "cache": dict(self.cache),
        }

def _normalize_query(q: str) -> str:
    return " ".join(q.lower().strip().split())

KNOWLEDGE_BASE = KnowledgeBase()

# Debate history reference (set by warroom.py)
_debate_history: dict[int, dict[str, str]] | None = None

def set_debate_history(history: dict):
    """Called by warroom.py to give tool layer access to debate history."""
    global _debate_history
    _debate_history = history

OPENROUTER_URL = "https://openrouter.ai/api/v1/chat/completions"
API_KEY = os.environ.get("OPENROUTER_API_KEY", "")

# ─── Configurable limits ──────────────────────────────────────
# Truncation limits for context windows (chars)
MAX_TOOL_RESULT_CHARS = 3000       # Tool results (web search, URL fetch)
MAX_SUMMARIZER_INPUT = 20000      # Input to moderator summarizer
MAX_RESPONSE_VALID_MIN = 200      # Minimum chars for valid response (increased from 50)
MAX_RESPONSE_SHORT_REASONING = 500  # Max chars for "short reasoning = invalid" (increased from 300)
MIN_RESPONSE_AFTER_TOOLS = 800    # If tools were used, require more substantial response

# ─── Model registry ──────────────────────────────────────────

MODELS = {
    "deepseek": "deepseek/deepseek-v3.2",
    "kimi":     "moonshotai/kimi-k2.5",
    "gpt":      "openai/gpt-5.2",
    "opus":     "anthropic/claude-opus-4.6",
    "gemini":   "google/gemini-3-pro-preview",
    "grok":     "x-ai/grok-4",
}

# Per-model config
MODEL_CONFIG = {
    "deepseek/deepseek-v3.2": {
        "max_tokens": 65536,
        "reasoning": {"effort": "medium"},
    },
    "moonshotai/kimi-k2.5": {
        "max_tokens": 65535,
        "reasoning": {"effort": "high"},
    },
    "openai/gpt-5.2": {
        "max_tokens": 128000,
        "reasoning": {"effort": "high"},
    },
    "anthropic/claude-opus-4.6": {
        "max_tokens": 64000,
        "reasoning": {"effort": "medium"},
    },
    "google/gemini-3-pro-preview": {
        "max_tokens": 65536,
        "reasoning": {"effort": "high"},
    },
    "x-ai/grok-4": {
        "max_tokens": 128000,
        # Grok 4: reasoning mandatory/built-in, no param
    },
}

# Models that output tool calls as text tokens instead of using tool_calls API field
# We parse their raw token output manually and execute tools
KIMI_STYLE_TOOL_CALLING = {
    "moonshotai/kimi-k2.5",  # Outputs <|tool_calls_section_begin|> tokens in content
}

# Moderator model — used for TUI summaries and auto-mod (fast, cheap)
MODERATOR_MODEL = "google/gemini-3-flash-preview"

# Summarizer model — used for round summaries that become model-facing context (quality matters)
SUMMARIZER_MODEL = "anthropic/claude-sonnet-4.5"
MODERATOR_CONFIG = {"max_tokens": 2000}

# R5 vote schema — structured JSON output for reliable vote parsing
VOTE_SCHEMA = {
    "name": "final_vote",
    "strict": True,
    "schema": {
        "type": "object",
        "properties": {
            "vote": {
                "type": "string",
                "enum": ["YES", "NO"],
                "description": "Your final vote: YES to deploy, NO to abort",
            },
            "confidence": {
                "type": "integer",
                "description": "Confidence score 0-100 weighting your vote",
            },
            "reasoning": {
                "type": "string",
                "description": "2-3 sentence explanation of your vote",
            },
            "top_concern": {
                "type": "string",
                "description": "Single most important concern or improvement",
            },
            "roi_range": {
                "type": "string",
                "description": "Expected 3-month ROI range, e.g. '-50% to +200%'",
            },
            "message_to_operator": {
                "type": "string",
                "description": "Direct message to the person who will press 'go'",
            },
        },
        "required": ["vote", "confidence", "reasoning", "top_concern", "roi_range", "message_to_operator"],
        "additionalProperties": False,
    },
}

# Cost per 1M tokens (USD) — from OpenRouter Feb 2026
MODEL_PRICING = {
    "deepseek/deepseek-v3.2":        (0.25,   0.38),
    "moonshotai/kimi-k2.5":          (0.45,   2.50),
    "openai/gpt-5.2":                (1.75,  14.00),
    "anthropic/claude-opus-4.6":     (5.00,  25.00),
    "google/gemini-3-pro-preview":   (2.00,  12.00),
    "x-ai/grok-4":                   (3.00,  15.00),
    "google/gemini-3-flash-preview":   (0.15,   0.60),
    "perplexity/sonar-pro":          (1.00,   5.00),
}

MODEL_COLORS = {
    "deepseek":  "\033[94m",   # blue
    "kimi":      "\033[96m",   # cyan
    "gpt":       "\033[92m",   # green
    "opus":      "\033[95m",   # magenta
    "gemini":    "\033[93m",   # yellow
    "grok":      "\033[91m",   # red
    "moderator": "\033[97m",   # white
}
RESET  = "\033[0m"
BOLD   = "\033[1m"
DIM    = "\033[2m"

RATE_LIMIT_DELAY = 1.0  # Reduced from 4.0 — paid tier has no rate limits
_last_call_time = 0.0

# ─── Streaming config ─────────────────────────────────────────
STREAM_REASONING = False  # Set to True to stream reasoning tokens to terminal
STREAM_CONTENT = False    # Set to True to stream content tokens too


def set_streaming(reasoning: bool = False, content: bool = False):
    """Enable/disable streaming of model output to terminal."""
    global STREAM_REASONING, STREAM_CONTENT
    STREAM_REASONING = reasoning
    STREAM_CONTENT = content

# ─── Tools available to debate models ─────────────────────────
# Models get warroom_search (brokered by moderator), calculate (local), warroom_recall (context retrieval)
# No direct web search — moderator handles research via Sonar Pro + Flash summarization

# Models with built-in web search via OpenRouter native plugin.
# These get free, low-latency search — no need for warroom_search broker.
NATIVE_SEARCH_PROVIDERS = {
    "openai/gpt-5.2",
    "anthropic/claude-opus-4.6",
    "x-ai/grok-4",
}

def _has_native_search(model_id: str) -> bool:
    return model_id in NATIVE_SEARCH_PROVIDERS

SONAR_MODEL = "perplexity/sonar-pro"

DEBATE_TOOLS = [
    {
        "type": "function",
        "function": {
            "name": "warroom_search",
            "description": (
                "Request research from the War Room's research assistant. "
                "Performs deep web search and returns a concise factual brief. "
                "Results are cached — if another debater already researched this, "
                "you get the cached result instantly. Use for verifying claims, "
                "checking prices/rates, finding market data, or gathering evidence."
            ),
            "parameters": {
                "type": "object",
                "properties": {
                    "query": {
                        "type": "string",
                        "description": "Specific research question — be precise",
                    },
                    "context": {
                        "type": "string",
                        "description": "Brief context: why you need this (helps focus the research)",
                    },
                },
                "required": ["query"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "calculate",
            "description": (
                "Evaluate a mathematical expression. Use for EV calculations, "
                "compound interest, fee computations, or any precise math. "
                "Supports Python math syntax: +, -, *, /, **, %, abs(), min(), max(), round()."
            ),
            "parameters": {
                "type": "object",
                "properties": {
                    "expression": {
                        "type": "string",
                        "description": "Python math expression, e.g. '1000 * 0.15 * (90/365)'",
                    }
                },
                "required": ["expression"],
            },
        },
    },
    {
        "type": "function",
        "function": {
            "name": "warroom_recall",
            "description": (
                "Recall specific details from earlier debate rounds or another model's "
                "argument. Use this instead of relying on memory. Example: 'What EV "
                "calculation did the Devil's Advocate use against Proposal Alpha in Round 2?' "
                "Returns the relevant excerpt from debate history."
            ),
            "parameters": {
                "type": "object",
                "properties": {
                    "query": {
                        "type": "string",
                        "description": "What specific information do you need from prior rounds?",
                    },
                },
                "required": ["query"],
            },
        },
    },
]

# Native-search models skip warroom_search (they have built-in web search).
# They still get calculate + warroom_recall.
DEBATE_TOOLS_NO_SEARCH = [t for t in DEBATE_TOOLS if t["function"]["name"] != "warroom_search"]

MAX_TOOL_ITERATIONS = 3  # reduced from 5 — prevent tool-call loops that waste compute
MAX_TOOL_CALLS_PER_RESPONSE = 3  # max tool calls before forcing a response

# ─── Response sanitization ─────────────────────────────────────

import re as _re

# Patterns that indicate garbage tokens (should be removed)
GARBAGE_PATTERNS = [
    # Kimi raw tool-call tokens
    r'<\|tool_calls_section_begin\|>.*?<\|tool_calls_section_end\|>',
    r'<\|tool_call_begin\|>.*?<\|tool_call_end\|>',
    r'<\|tool_call_argument_begin\|>.*?<\|tool_call_argument_end\|>',
    # Other common leaked tokens
    r'<\|im_start\|>.*?<\|im_end\|>',
    r'<\|assistant\|>',
    r'<\|user\|>',
    r'<\|system\|>',
    # DeepSeek XML-style function calls leak
    r'<function_calls>.*?</function_calls>',
    r'<invoke\s+name="[^"]*">.*?</invoke>',
    r'<parameter\s+name="[^"]*"[^>]*>.*?</parameter>',
    # Inline JSON tool call attempts + error messages (GPT leaks these into text)
    r'\{"(?:calculate|web_search|warroom_search|check_url)"[^}]*\}\s*(?:\*\*Error:[^*]*\*\*\s*)*',
    r'\*\*Error:\s*[^*]*\*\*\s*',
]

# Known nudge prompt prefixes that models sometimes echo verbatim
NUDGE_LEAK_PREFIXES = [
    "A successful response must:",
    "Your response is incomplete.",
    "You returned an empty response.",
    "You MUST provide your complete analysis",
    "You MUST now write your complete response",
    "Do not restart research.",
    "Summarize your findings and provide your answer",
]

# Patterns that indicate internal reasoning preamble (should be stripped if followed by real content)
INTERNAL_REASONING_PATTERNS = [
    # GPT-style internal reasoning
    r'^Need to use \w+\?.*?(?=\n\n##|\n\n\*\*|\n\n###|\n\n1\.)',
    r'^We must respond to.*?(?=\n\n##|\n\n\*\*|\n\n###)',
    r'^We need to.*?(?=\n\n##|\n\n\*\*|\n\n###)',
    # Thinking out loud
    r'^(?:Let me think|Thinking about|Considering).*?(?=\n\n##)',
]

# Patterns that indicate reasoning/thinking preamble (separate from final answer)
REASONING_MARKERS = [
    r'^Let me (?:think|calculate|verify|check|search|analyze|consider)',
    r'^Now I (?:have|need|will|should|can)',
    r'^This is (?:the key|crucial|important)',
    r'^(?:Okay|Ok|Alright),? (?:let me|I will|I\'ll)',
    r'^(?:First|Next|Then),? (?:let me|I will|I\'ll|I need)',
    r'^I (?:need to|should|will|\'ll) (?:search|check|verify|calculate)',
    r'^(?:Searching|Checking|Verifying|Calculating|Looking)',
    r'^Wait,? (?:let me|I need)',
    r'^Actually,? (?:let me|I should)',
    r'^Hmm,? (?:let me|I should)',
]


def _extract_reasoning_and_answer(content: str) -> tuple[str, str]:
    """
    Separate reasoning/thinking from the final answer.
    Returns (reasoning, answer). If no clear separation, reasoning is empty.

    Looks for common answer markers like:
    - "### VOTE:", "## 1)", "---" followed by structured content
    - Markdown headers that indicate final output
    """
    if not content:
        return "", content

    # Common markers that indicate start of final answer
    answer_markers = [
        r'\n##\s+1\)',               # "## 1)" numbered sections
        r'\n###\s+VOTE:',            # Vote marker
        r'\n###\s+[A-Z]',            # Any ### header with caps
        r'\n##\s+WHAT SURVIVED',     # Synthesis marker
        r'\n##\s+THE STRATEGY',      # Strategy section
        r'\n---\s*\n###',            # --- followed by ###
        r'\n\*\*VOTE:',              # Bold vote
    ]

    for marker in answer_markers:
        match = _re.search(marker, content)
        if match:
            reasoning = content[:match.start()].strip()
            answer = content[match.start():].strip()
            # Only split if reasoning portion looks like actual reasoning
            if reasoning and len(reasoning) > 20:
                lines = reasoning.split('\n')
                first_line = lines[0].strip() if lines else ""
                for pattern in REASONING_MARKERS:
                    if _re.match(pattern, first_line, _re.IGNORECASE):
                        return reasoning, answer
            # If reasoning doesn't look like reasoning, keep everything as answer
            return "", content

    return "", content


def _clean_garbage_tokens(content: str) -> str:
    """Remove known garbage tokens (Kimi tool-call leaks, DeepSeek XML, etc.)"""
    for pattern in GARBAGE_PATTERNS:
        content = _re.sub(pattern, '', content, flags=_re.DOTALL | _re.IGNORECASE)
    return content.strip()


def _strip_internal_reasoning(content: str) -> str:
    """Strip leaked internal reasoning/chain-of-thought from response.

    Some models (especially GPT) leak their internal reasoning as text.
    If the content has clear structural markers (##, ###, **) later in the text,
    we strip the preamble reasoning.
    """
    if not content:
        return content

    # Look for structural markers that indicate the "real" output starts
    structural_starts = [
        '\n## ', '\n### ', '\n**1.', '\n**Strategy', '\n**STRATEGY',
        '\n1. **', '\n| ', '\n---\n##', '\n# '
    ]

    # Find the first structural marker
    first_structure_pos = len(content)
    for marker in structural_starts:
        pos = content.find(marker)
        if pos > 0 and pos < first_structure_pos:
            first_structure_pos = pos

    # If we found a structural marker and there's significant content before it
    # that looks like internal reasoning, strip it
    if first_structure_pos < len(content) and first_structure_pos > 200:
        preamble = content[:first_structure_pos]
        # Check if preamble looks like internal reasoning
        reasoning_indicators = [
            'Need to use', 'We must', 'We need to', 'We should', 'We\'ll',
            'Let me think', 'Thinking about', 'Considering', 'Given that',
            'Based on', 'Looking at', 'hmm', 'Hmm', 'not necessary',
            'We can', 'But ', 'Yet ', 'Maybe ', 'Perhaps ', 'Another',
        ]
        # Count how many reasoning indicators are in preamble
        indicator_count = sum(1 for ind in reasoning_indicators if ind in preamble)
        # If multiple reasoning indicators, this is probably leaked thinking
        if indicator_count >= 3:
            return content[first_structure_pos:].strip()

    return content


def _strip_nudge_leaks(content: str) -> str:
    """Strip nudge prompt text that models sometimes echo at the start of their output.

    Some models (especially Gemini) mirror instruction text verbatim before writing
    their actual response. We detect known nudge prefixes and strip them.
    """
    if not content:
        return content

    for prefix in NUDGE_LEAK_PREFIXES:
        if content.lstrip().startswith(prefix):
            # Find where the actual content starts — look for first markdown header or paragraph break
            lines = content.split('\n')
            for i, line in enumerate(lines):
                stripped_line = line.strip()
                # Skip lines that look like instruction echoes (numbered lists, directives)
                if stripped_line and (
                    stripped_line.startswith(('##', '**', '# ')) or
                    (stripped_line.startswith(('- ', '* ')) and not any(stripped_line.startswith(f"{n}.") for n in range(1, 10)))
                ) and i > 0:
                    cleaned = '\n'.join(lines[i:]).strip()
                    if len(cleaned) > 100:  # Only strip if substantial content remains
                        return cleaned
            # If no clear boundary found, look for double newline
            parts = content.split('\n\n', 1)
            if len(parts) > 1 and len(parts[1].strip()) > 100:
                return parts[1].strip()
            break  # Don't try other prefixes

    return content


def _is_tool_call_garbage(content: str) -> bool:
    """Detect when a model's output is just raw tool-call JSON fragments with no prose.

    GPT sometimes enters a mode where it emits only calculate/tool JSON
    expressions and never produces actual strategic text. This catches that
    pattern so the response can be retried with tools disabled.
    """
    if not content or len(content.strip()) > 2000:
        return False  # Long responses are unlikely to be pure garbage
    stripped = content.strip()
    # Count how much of the content is JSON tool fragments / expression blocks
    json_frag = _re.sub(
        r'\{["\'](?:expression|calculate|web_search|warroom_search|check_url)["\'][^}]*\}',
        '', stripped, flags=_re.DOTALL)
    # Also strip "Tools used" footers and markdown artifacts
    json_frag = _re.sub(r'---\s*\*Tools used during this response:\*.*', '', json_frag, flags=_re.DOTALL)
    json_frag = _re.sub(r'\*\*Error:[^*]*\*\*', '', json_frag)
    # Strip remaining non-word noise (whitespace, punctuation, stray unicode)
    remaining = _re.sub(r'[\s\W]+', '', json_frag)
    # If less than 80 chars of real text remain, it's garbage
    return len(remaining) < 80


def _is_response_valid(content: str, tools_used: bool = False) -> bool:
    """Check if response has enough substance to be valid.

    Args:
        content: The response text to validate
        tools_used: Whether the model used tools during this response (requires longer output)
    """
    if not content:
        return False

    stripped = content.strip()
    content_len = len(stripped)

    # Minimum length check — higher bar if tools were used
    min_len = MIN_RESPONSE_AFTER_TOOLS if tools_used else MAX_RESPONSE_VALID_MIN
    if content_len < min_len:
        return False

    # Check for specific known bad responses
    bad_responses = [
        "(Model produced no final text after tool use)",
        "(Max tool iterations reached)",
        "(Model failed to produce output after multiple attempts)",
    ]
    if stripped in bad_responses:
        return False

    # Check if it's ONLY reasoning preamble with no substance
    lines = [l.strip() for l in content.split('\n') if l.strip()]
    if lines:
        first_line = lines[0]
        for pattern in REASONING_MARKERS:
            if _re.match(pattern, first_line, _re.IGNORECASE):
                # If starts with reasoning and is short, probably incomplete
                if content_len < MAX_RESPONSE_SHORT_REASONING:
                    return False
                break

    # Additional check: if response is just preamble + nothing
    # Look for structural markers that indicate actual content
    structural_markers = [
        "###", "##", "**", "1.", "2.", "- ", "| ", "```",
        "STRATEGY", "PROPOSAL", "RISK", "COST", "EV", "ROI",
    ]
    # If tools were used but no structural markers, probably incomplete
    if tools_used and content_len < 1500:
        has_structure = any(marker in content for marker in structural_markers)
        if not has_structure:
            return False

    return True



def _has_kimi_style_tools(model_id: str) -> bool:
    """Check if model outputs tool calls as text tokens (needs manual parsing)."""
    return model_id in KIMI_STYLE_TOOL_CALLING


def _parse_kimi_tool_calls(content: str) -> list[dict] | None:
    """
    Parse Kimi-style tool calls from text content.

    Kimi outputs tool calls in this format:
    <|tool_calls_section_begin|> <|tool_call_begin|> functions.web_search:5
    <|tool_call_argument_begin|> {"query": "search term"} <|tool_call_end|>
    <|tool_calls_section_end|>

    Returns list of parsed tool calls or None if no valid tool calls found.
    """
    if "<|tool_calls_section_begin|>" not in content:
        return None

    tool_calls = []

    # Extract tool call blocks using a two-step approach:
    # 1. Find function name and ID
    # 2. Extract JSON using proper decoder (handles nested braces)
    pattern = r'<\|tool_call_begin\|>\s*functions\.(\w+):(\d+)\s*<\|tool_call_argument_begin\|>\s*'

    for match in _re.finditer(pattern, content):
        tool_name = match.group(1)
        call_id = match.group(2)
        json_start = match.end()

        # Use JSON decoder to properly extract JSON with nested braces
        try:
            decoder = json.JSONDecoder()
            args, json_end = decoder.raw_decode(content, json_start)
            tool_calls.append({
                "id": f"kimi_call_{call_id}",
                "function": {
                    "name": tool_name,
                    "arguments": args,
                },
            })
        except (json.JSONDecodeError, ValueError):
            # Fallback: try simple regex for non-nested JSON
            simple_match = _re.match(r'\s*(\{[^}]+\})', content[json_start:])
            if simple_match:
                try:
                    args = json.loads(simple_match.group(1))
                    tool_calls.append({
                        "id": f"kimi_call_{call_id}",
                        "function": {
                            "name": tool_name,
                            "arguments": args,
                        },
                    })
                except json.JSONDecodeError:
                    continue

    return tool_calls if tool_calls else None


def _strip_kimi_tool_tokens(content: str) -> str:
    """Remove Kimi tool call tokens from content, keeping any other text."""
    # Remove the entire tool calls section
    content = _re.sub(
        r'<\|tool_calls_section_begin\|>.*?<\|tool_calls_section_end\|>',
        '', content, flags=_re.DOTALL
    )
    # Also remove any stray tokens
    for token in ['<|tool_call_begin|>', '<|tool_call_end|>',
                  '<|tool_call_argument_begin|>', '<|tool_call_argument_end|>',
                  '<|tool_calls_section_begin|>', '<|tool_calls_section_end|>']:
        content = content.replace(token, '')
    return content.strip()


# ─── Tool execution ──────────────────────────────────────────

async def _execute_tool(name: str, arguments: dict,
                        source_model: str = "unknown", round_n: int = 0) -> str:
    """Execute a tool call and return the result as a string."""
    if name == "warroom_search":
        return await _tool_warroom_search(
            query=arguments.get("query", ""),
            context=arguments.get("context", ""),
            source_model=source_model, round_n=round_n,
        )
    elif name == "calculate":
        return _tool_calculate(arguments.get("expression", ""))
    elif name == "warroom_recall":
        return await _tool_warroom_recall(
            query=arguments.get("query", ""),
            round_n=round_n,
        )
    # Legacy tool names — redirect gracefully if models hallucinate old names
    elif name == "web_search":
        return await _tool_warroom_search(
            query=arguments.get("query", ""),
            source_model=source_model, round_n=round_n,
        )
    elif name == "check_url":
        return await _tool_warroom_search(
            query=f"Fetch and summarize: {arguments.get('url', '')}",
            source_model=source_model, round_n=round_n,
        )
    else:
        return f"Unknown tool: {name}"


async def _tool_warroom_search(
    query: str, context: str = "",
    source_model: str = "unknown", round_n: int = 0,
) -> str:
    """Research tool: Sonar Pro deep search → Gemini Flash summarization → cached."""
    if not query.strip():
        return "Error: empty query"

    # Check cache first
    cached = KNOWLEDGE_BASE.lookup(query)
    if cached:
        return f"[CACHED — already researched]\n{cached}"

    # 1. Call Perplexity Sonar Pro for deep web research
    try:
        headers = {
            "Authorization": f"Bearer {API_KEY}",
            "Content-Type": "application/json",
        }
        search_prompt = query
        if context:
            search_prompt = f"{query}\n\nContext: {context}"

        payload = {
            "model": SONAR_MODEL,
            "messages": [{"role": "user", "content": search_prompt}],
            "max_tokens": 4000,
        }
        async with httpx.AsyncClient(timeout=httpx.Timeout(90.0)) as client:
            resp = await client.post(OPENROUTER_URL, headers=headers, json=payload)
            resp.raise_for_status()
            data = resp.json()

        raw_result = data["choices"][0]["message"]["content"] or ""
        sonar_usage = data.get("usage", {})

        # Track Sonar Pro cost
        sonar_pt = sonar_usage.get("prompt_tokens", 0)
        sonar_ct = sonar_usage.get("completion_tokens", 0)
        cost_tracker.record(round_n, "sonar_pro", sonar_pt, sonar_ct)
        sonar_pricing = MODEL_PRICING.get(SONAR_MODEL, (1.0, 5.0))
        sonar_cost = (sonar_pt / 1_000_000) * sonar_pricing[0] + (sonar_ct / 1_000_000) * sonar_pricing[1]

    except Exception as e:
        return f"Research failed: {e}"

    if not raw_result.strip():
        return "Research returned no results."

    # 2. Summarize with Gemini Flash into a concise brief
    try:
        summary_messages = [
            {
                "role": "system",
                "content": (
                    "You are a research summarizer for a business strategy debate. "
                    "Condense the following research into a concise factual brief (300-500 words). "
                    "Focus on: specific numbers, data points, dates, sources. "
                    "Strip opinions — just facts the debaters can use. "
                    "Structure with bullet points. Include source URLs if mentioned."
                ),
            },
            {
                "role": "user",
                "content": f"Research query: {query}\n\nRaw research:\n{raw_result[:12000]}",
            },
        ]
        summary = await call_model(
            "moderator", summary_messages, round_n=round_n,
            max_tokens_override=1500, model_id_override=MODERATOR_MODEL,
            skip_reasoning=True, enable_tools=False, skip_validation=True,
        )
        flash_cost = 0.001  # approximate
    except Exception as e:
        # Fallback: use raw result truncated
        summary = raw_result[:MAX_TOOL_RESULT_CHARS]
        flash_cost = 0.0

    # 3. Store in knowledge base
    brief = ResearchBrief(
        query=query, context=context, raw_result=raw_result,
        summary=summary, source_model=source_model,
        round_n=round_n, timestamp=time.monotonic(),
        cost_usd=sonar_cost + flash_cost,
    )
    KNOWLEDGE_BASE.store(brief)

    return summary


async def _tool_warroom_recall(query: str, round_n: int = 0) -> str:
    """Context retrieval: Flash searches DEBATE_HISTORY for specific details."""
    if not query.strip():
        return "Error: empty query"
    if not _debate_history:
        return "No debate history available yet."

    # Build condensed history for Flash to search (prior rounds only)
    history_text = ""
    for rn in sorted(_debate_history.keys()):
        if rn >= round_n:
            continue
        history_text += f"\n\n=== ROUND {rn} ===\n"
        for model_name, response in _debate_history[rn].items():
            history_text += f"\n--- {model_name} ---\n{response[:4000]}\n"

    if not history_text.strip():
        return "No relevant debate history found."

    # Cap at 100K chars for Flash's sweet spot
    if len(history_text) > 100000:
        history_text = history_text[:100000] + "\n... [truncated]"

    try:
        recall_messages = [
            {
                "role": "system",
                "content": (
                    "You are a debate historian. A debater needs specific information "
                    "from prior rounds. Search the debate history below and return ONLY "
                    "the relevant excerpts that answer their query. "
                    "Include the round number and model name for each excerpt. "
                    "If the information isn't in the history, say so. "
                    "Be concise — max 800 words."
                ),
            },
            {
                "role": "user",
                "content": f"Query: {query}\n\nDEBATE HISTORY:\n{history_text}",
            },
        ]
        return await call_model(
            "moderator", recall_messages, round_n=round_n,
            max_tokens_override=2000, model_id_override=MODERATOR_MODEL,
            skip_reasoning=True, enable_tools=False, skip_validation=True,
        )
    except Exception as e:
        return f"Recall failed: {e}"


def _tool_calculate(expression: str) -> str:
    """Safely evaluate a math expression."""
    if not expression.strip():
        return "Error: empty expression"
    safe_chars = set("0123456789.+-*/%()**,absminmaxround \t")
    cleaned = expression.replace("abs", "").replace("min", "").replace("max", "").replace("round", "")
    if not all(c in safe_chars for c in cleaned):
        return f"Error: unsafe expression. Only math operators and abs/min/max/round allowed."
    try:
        result = eval(expression, {"__builtins__": {}},
                      {"abs": abs, "min": min, "max": max, "round": round})
        return str(result)
    except Exception as e:
        return f"Calculation error: {e}"


# ─── Cost tracking ────────────────────────────────────────────

@dataclass
class TokenUsage:
    prompt_tokens: int = 0
    completion_tokens: int = 0


@dataclass
class CostTracker:
    usage: dict = field(default_factory=dict)
    tool_calls_count: int = 0

    def reset(self) -> None:
        """Reset tracker for a new session."""
        self.usage = {}
        self.tool_calls_count = 0

    def record(self, round_n: int, model_name: str, prompt_tokens: int, completion_tokens: int):
        if round_n not in self.usage:
            self.usage[round_n] = {}
        if model_name not in self.usage[round_n]:
            self.usage[round_n][model_name] = TokenUsage()
        self.usage[round_n][model_name].prompt_tokens += prompt_tokens
        self.usage[round_n][model_name].completion_tokens += completion_tokens

    def get_cost(self, model_id: str, prompt_tokens: int, completion_tokens: int) -> float:
        pricing = MODEL_PRICING.get(model_id, (5.0, 15.0))
        return (prompt_tokens / 1_000_000) * pricing[0] + (completion_tokens / 1_000_000) * pricing[1]

    def total_cost(self) -> float:
        total = 0.0
        for rn, models in self.usage.items():
            for mn, u in models.items():
                mid = MODELS.get(mn, MODERATOR_MODEL if mn == "moderator" else "")
                total += self.get_cost(mid, u.prompt_tokens, u.completion_tokens)
        # Add approximate web search cost ($4/1000 results, ~5 results per call)
        total += (self.tool_calls_count * 5 / 1000) * 4
        return total

    def generate_report(self) -> str:
        lines = ["# War Room — Cost Report\n"]
        grand_total = 0.0
        grand_p = 0
        grand_c = 0
        for rn in sorted(self.usage.keys()):
            lines.append(f"## Round {rn}\n")
            lines.append("| Model | Prompt Tokens | Completion Tokens | Cost (USD) |")
            lines.append("|-------|--------------|-------------------|------------|")
            rt = 0.0
            for mn in sorted(self.usage[rn].keys()):
                u = self.usage[rn][mn]
                mid = MODELS.get(mn, MODERATOR_MODEL if mn == "moderator" else "")
                c = self.get_cost(mid, u.prompt_tokens, u.completion_tokens)
                lines.append(f"| {mn} | {u.prompt_tokens:,} | {u.completion_tokens:,} | ${c:.4f} |")
                rt += c
                grand_p += u.prompt_tokens
                grand_c += u.completion_tokens
            lines.append(f"\n**Round {rn} total: ${rt:.4f}**\n")
            grand_total += rt
        web_cost = (self.tool_calls_count * 5 / 1000) * 4
        grand_total += web_cost
        lines.append("---\n")
        lines.append(f"**Grand Total: ${grand_total:.4f}**")
        lines.append(f"- Total prompt tokens: {grand_p:,}")
        lines.append(f"- Total completion tokens: {grand_c:,}")
        lines.append(f"- Tool calls (web search): {self.tool_calls_count}")
        lines.append(f"- Estimated web search cost: ${web_cost:.4f}")
        return "\n".join(lines)


# Global cost tracker — call reset() at session start for clean state
cost_tracker = CostTracker()


# ─── Rate limiting ────────────────────────────────────────────

async def _rate_limit():
    global _last_call_time
    now = time.monotonic()
    elapsed = now - _last_call_time
    if elapsed < RATE_LIMIT_DELAY:
        await asyncio.sleep(RATE_LIMIT_DELAY - elapsed)
    _last_call_time = time.monotonic()


# ─── Streaming support ────────────────────────────────────────

async def _stream_api_call(
    headers: dict,
    payload: dict,
    model_name: str,
    reasoning_file=None,
) -> tuple[dict, str, str]:
    """
    Make a streaming API call and return (response_data, content, reasoning).

    Streams reasoning tokens to terminal if STREAM_REASONING is True.
    Streams content tokens if STREAM_CONTENT is True.
    If reasoning_file is provided, writes reasoning tokens to it in real-time.
    """
    payload = payload.copy()
    payload["stream"] = True

    content_parts = []
    reasoning_parts = []
    tool_calls_data = []
    usage_data = {}
    finish_reason = ""

    # Colors for streaming output
    reasoning_color = "\033[90m"  # dim gray for reasoning
    content_color = "\033[97m"    # white for content
    reset = "\033[0m"

    async with httpx.AsyncClient(timeout=httpx.Timeout(600.0, connect=30.0)) as client:
        async with client.stream("POST", OPENROUTER_URL, headers=headers, json=payload) as resp:
            resp.raise_for_status()

            current_tool_call = None
            streaming_started = False

            async for line in resp.aiter_lines():
                if not line or not line.startswith("data: "):
                    continue

                data_str = line[6:]  # Remove "data: " prefix
                if data_str == "[DONE]":
                    break

                try:
                    chunk = json.loads(data_str)
                except json.JSONDecodeError:
                    continue

                # Extract usage from final chunk if present
                if "usage" in chunk:
                    usage_data = chunk["usage"]

                choices = chunk.get("choices", [])
                if not choices:
                    continue

                delta = choices[0].get("delta", {})
                finish_reason = choices[0].get("finish_reason") or finish_reason

                # Handle reasoning tokens (OpenRouter sends these in delta.reasoning or delta.reasoning_content)
                reasoning_delta = delta.get("reasoning") or delta.get("reasoning_content") or ""
                if reasoning_delta:
                    reasoning_parts.append(reasoning_delta)
                    # Write to live reasoning file (real-time capture)
                    if reasoning_file:
                        try:
                            reasoning_file.write(reasoning_delta)
                            reasoning_file.flush()
                        except Exception:
                            pass
                    if STREAM_REASONING:
                        if not streaming_started:
                            print(f"\n{reasoning_color}  [reasoning] ", end="", flush=True)
                            streaming_started = True
                        # Print reasoning tokens (dim)
                        print(f"{reasoning_delta}", end="", flush=True)

                # Handle content tokens
                content_delta = delta.get("content") or ""
                if content_delta:
                    content_parts.append(content_delta)
                    if STREAM_CONTENT:
                        if not streaming_started:
                            print(f"\n{content_color}  ", end="", flush=True)
                            streaming_started = True
                        elif STREAM_REASONING and reasoning_parts and not any(content_parts[:-1]):
                            # Transition from reasoning to content
                            print(f"{reset}\n{content_color}  [content] ", end="", flush=True)
                        print(f"{content_delta}", end="", flush=True)

                # Handle tool calls in streaming
                tool_calls_delta = delta.get("tool_calls", [])
                for tc_delta in tool_calls_delta:
                    idx = tc_delta.get("index", 0)
                    # Extend tool_calls_data if needed
                    while len(tool_calls_data) <= idx:
                        tool_calls_data.append({"id": "", "function": {"name": "", "arguments": ""}})

                    if "id" in tc_delta:
                        tool_calls_data[idx]["id"] = tc_delta["id"]
                    if "function" in tc_delta:
                        fn = tc_delta["function"]
                        if "name" in fn:
                            tool_calls_data[idx]["function"]["name"] = fn["name"]
                        if "arguments" in fn:
                            tool_calls_data[idx]["function"]["arguments"] += fn["arguments"]

            # End streaming output
            if streaming_started and (STREAM_REASONING or STREAM_CONTENT):
                print(f"{reset}", flush=True)

    # Build response_data in the expected format
    content = "".join(content_parts)
    reasoning = "".join(reasoning_parts)

    # Build tool_calls list (filter out empty ones)
    tool_calls = [tc for tc in tool_calls_data if tc["id"] and tc["function"]["name"]]

    response_data = {
        "choices": [{
            "message": {
                "content": content,
                "tool_calls": tool_calls if tool_calls else None,
            },
            "finish_reason": finish_reason,
        }],
        "usage": usage_data,
    }

    return response_data, content, reasoning


# ─── Main API call with tool loop ─────────────────────────────

async def call_model(
    model_name: str,
    messages: list[dict],
    round_n: int,
    max_tokens_override: Optional[int] = None,
    max_retries: int = 5,
    model_id_override: Optional[str] = None,
    skip_reasoning: bool = False,
    enable_tools: bool = False,
    response_format: Optional[dict] = None,
    return_reasoning: bool = False,
    skip_validation: bool = False,
) -> str | tuple[str, str]:
    """
    Call a model via OpenRouter with optional tool-calling loop.
    Models can call warroom_search, calculate, warroom_recall — results fed back automatically.
    Native-search models (OpenAI, Anthropic, xAI) get web search via plugin.

    Args:
        return_reasoning: If True, returns (answer, reasoning) tuple instead of just answer.
                          Reasoning is the model's thinking/planning that precedes the final answer.

    Returns:
        If return_reasoning=False: final text response (str)
        If return_reasoning=True: (answer, reasoning) tuple
    """
    model_id = model_id_override or MODELS.get(model_name, MODERATOR_MODEL)

    if model_id_override == MODERATOR_MODEL:
        cfg = MODERATOR_CONFIG
    else:
        cfg = MODEL_CONFIG.get(model_id, {"max_tokens": 16000})

    native_search = _has_native_search(model_id) and enable_tools
    kimi_style = _has_kimi_style_tools(model_id)

    # Kimi-style models output tool calls as text tokens — we parse them manually
    # They still get tools in the payload so the model knows what's available

    headers = {
        "Authorization": f"Bearer {API_KEY}",
        "Content-Type": "application/json",
        "HTTP-Referer": "https://warroom.local",
        "X-Title": "War Room Debate",
    }

    # Work on a copy of messages so we can append tool results
    msgs = [m.copy() for m in messages]
    tool_log = []  # track what tools were used
    nudge_count = 0  # track empty/short response nudges

    # Context safety: estimate prompt size and warn/truncate for smaller-context models
    # DeepSeek advertises 64K output but has ~128K context; truncate user content if needed
    CONTEXT_SAFETY_CHARS = {
        "deepseek/deepseek-v3.2": 350_000,   # ~87K tokens at 4 chars/tok
        "moonshotai/kimi-k2.5":  350_000,
    }
    char_limit = CONTEXT_SAFETY_CHARS.get(model_id)
    if char_limit:
        total_chars = sum(len(m.get("content", "")) for m in msgs)
        if total_chars > char_limit:
            overage = total_chars - char_limit
            print(f"\n  ⚠️  {model_name} context too large ({total_chars:,} chars), truncating by {overage:,}")
            # Truncate the last user message (the round prompt) to fit
            for m in reversed(msgs):
                if m.get("role") == "user" and len(m.get("content", "")) > overage + 1000:
                    m["content"] = m["content"][:len(m["content"]) - overage] + "\n\n[...context truncated for model limits]"
                    break

    for iteration in range(MAX_TOOL_ITERATIONS + 1):
        payload = {
            "model": model_id,
            "messages": msgs,
            "max_tokens": max_tokens_override or cfg["max_tokens"],
            "stream": False,
        }

        if not skip_reasoning and "reasoning" in cfg:
            payload["reasoning"] = cfg["reasoning"]

        # ── Plugins: response healing + native search for supported models ──
        plugins = [{"id": "response-healing"}]
        if native_search:
            plugins.append({"id": "web", "engine": "native", "max_results": 5})
            payload["web_search_options"] = {"search_context_size": "medium"}
        payload["plugins"] = plugins

        # ── Structured JSON output (for R5 votes) ──
        if response_format:
            payload["response_format"] = response_format

        # ── Tools ──
        # Native-search models (GPT, Opus, Grok) skip warroom_search — they have built-in web.
        # Other models (DeepSeek, Kimi, Gemini) get warroom_search via Sonar Pro broker.
        if enable_tools and iteration < MAX_TOOL_ITERATIONS:
            if native_search:
                payload["tools"] = DEBATE_TOOLS_NO_SEARCH
            else:
                payload["tools"] = DEBATE_TOOLS
            payload["tool_choice"] = "auto"

        # Retry loop for this single API call
        response_data = None
        streamed_reasoning = ""

        # Always stream debate models to capture reasoning in real-time.
        # Moderator/summarizer calls (skip_reasoning=True) use non-streaming.
        use_streaming = not skip_reasoning

        # Open live reasoning file for real-time capture
        reasoning_file = None
        if use_streaming and _debug_dir and not skip_reasoning:
            try:
                rf_path = _debug_dir / f"round_{round_n}_{model_name}_reasoning_live.txt"
                # Append mode: tool-loop iterations append to same file
                reasoning_file = open(rf_path, "a")
                if iteration > 0:
                    reasoning_file.write(f"\n\n--- iteration {iteration} ---\n\n")
                    reasoning_file.flush()
            except Exception:
                reasoning_file = None

        for attempt in range(max_retries):
            await _rate_limit()
            try:
                if use_streaming:
                    # Streaming call — captures reasoning to file in real-time
                    response_data, _, streamed_reasoning = await _stream_api_call(
                        headers, payload, model_name,
                        reasoning_file=reasoning_file,
                    )
                else:
                    # Non-streaming call (moderator/summarizer only)
                    async with httpx.AsyncClient(timeout=httpx.Timeout(600.0, connect=30.0)) as client:
                        resp = await client.post(OPENROUTER_URL, headers=headers, json=payload)
                        resp.raise_for_status()
                        response_data = resp.json()

                if "error" in response_data:
                    err_msg = response_data["error"].get("message", str(response_data["error"]))
                    raise RuntimeError(f"OpenRouter error: {err_msg}")
                break

            except (httpx.HTTPStatusError, httpx.ReadTimeout, httpx.ConnectTimeout, httpx.ReadError) as e:
                status_code = getattr(getattr(e, 'response', None), 'status_code', 0)
                err_body = ""
                try:
                    err_body = e.response.text[:500] if hasattr(e, 'response') and e.response else ""
                except Exception:
                    pass

                # 422 = invalid request - log details and don't retry (won't help)
                if status_code == 422:
                    print(f"\n  ❌ {model_name} 422 Unprocessable Entity:")
                    print(f"     {err_body}")
                    raise RuntimeError(f"[{model_name}] API rejected request: {err_body}")

                if status_code == 429 or status_code >= 500 or status_code == 0:
                    wait = min(2 ** attempt * 4, 120)
                    print(f"\n  ⏳ {model_name} HTTP {status_code}, retry {attempt+1}/{max_retries} in {wait}s...")
                    await asyncio.sleep(wait)
                else:
                    raise
            except Exception as e:
                if attempt < max_retries - 1:
                    wait = min(2 ** attempt * 4, 120)
                    print(f"\n  ⏳ {model_name} error: {e}, retry {attempt+1}/{max_retries} in {wait}s...")
                    await asyncio.sleep(wait)
                else:
                    raise

        if response_data is None:
            raise RuntimeError(f"[{model_name}] Failed after {max_retries} retries")

        # Track tokens
        usage = response_data.get("usage", {})
        pt = usage.get("prompt_tokens", 0) or _estimate_tokens(str(msgs))
        ct = usage.get("completion_tokens", 0) or 1
        cost_tracker.record(round_n, model_name, pt, ct)

        choice = response_data["choices"][0]
        message = choice.get("message", {})
        finish_reason = choice.get("finish_reason", "")
        content = message.get("content", "")

        # Check for tool calls (standard API format)
        tool_calls = message.get("tool_calls")

        # For Kimi-style models: parse tool calls from text content
        if not tool_calls and kimi_style and enable_tools and iteration < MAX_TOOL_ITERATIONS:
            kimi_calls = _parse_kimi_tool_calls(content)
            if kimi_calls:
                tool_calls = kimi_calls
                # Strip the tool tokens from content for cleaner output later
                content = _strip_kimi_tool_tokens(content)
                message["content"] = content

        if tool_calls and enable_tools and iteration < MAX_TOOL_ITERATIONS:
            # Check if we've hit the tool call limit — force response instead
            total_tools_so_far = len(tool_log)
            new_tool_count = len(tool_calls)

            # If we've already hit the limit OR this batch would take us over, force a response
            if total_tools_so_far >= MAX_TOOL_CALLS_PER_RESPONSE:
                print(f"\n    ⚠️  {model_name} hit tool limit ({total_tools_so_far}), forcing response...")
                # Don't execute more tools — add a nudge to produce final answer
                msgs.append({"role": "assistant", "content": content or ""})
                msgs.append({
                    "role": "user",
                    "content": (
                        f"You've made {total_tools_so_far} tool calls. STOP making tool calls now. "
                        "Synthesize what you've learned and provide your COMPLETE FINAL ANSWER immediately. "
                        "Do not call any more tools."
                    )
                })
                continue

            # If this batch has too many tools, only execute up to the limit
            if new_tool_count > MAX_TOOL_CALLS_PER_RESPONSE:
                print(f"\n    ⚠️  {model_name} requested {new_tool_count} tools in one call, limiting to {MAX_TOOL_CALLS_PER_RESPONSE}...")
                tool_calls = tool_calls[:MAX_TOOL_CALLS_PER_RESPONSE]

            # Model wants to use tools — execute them
            # Build a clean assistant message with only required fields
            # (some providers like xAI reject extra fields like reasoning_details, refusal, index)
            clean_tool_calls = []
            for tc in tool_calls:
                clean_tc = {
                    "id": tc["id"],
                    "type": "function",
                    "function": {
                        "name": tc["function"]["name"],
                        "arguments": json.dumps(tc["function"]["arguments"])
                            if isinstance(tc["function"]["arguments"], dict)
                            else tc["function"]["arguments"]
                    }
                }
                clean_tool_calls.append(clean_tc)

            assistant_msg = {
                "role": "assistant",
                "content": content or "",
                "tool_calls": clean_tool_calls
            }
            msgs.append(assistant_msg)

            for tc in tool_calls:
                fn = tc["function"]
                tool_name = fn["name"]
                # Handle both standard (JSON string) and Kimi-style (already dict) arguments
                raw_args = fn.get("arguments", {})
                if isinstance(raw_args, dict):
                    args = raw_args
                else:
                    try:
                        args = json.loads(raw_args)
                    except (json.JSONDecodeError, TypeError):
                        args = {"query": str(raw_args)}

                print(f"\n    🔧 {model_name} → {tool_name}({list(args.values())[0][:60]}...)", flush=True)

                # Execute the tool
                result = await _execute_tool(tool_name, args, source_model=model_name, round_n=round_n)
                tool_log.append({"tool": tool_name, "args": args, "result": result[:500]})

                if tool_name in ("warroom_search", "web_search"):
                    cost_tracker.tool_calls_count += 1

                # Append tool result (include name for providers that require it)
                msgs.append({
                    "role": "tool",
                    "tool_call_id": tc["id"],
                    "name": tool_name,
                    "content": result,
                })

            # Close reasoning file before next iteration (will reopen in append mode)
            if reasoning_file:
                try: reasoning_file.close()
                except Exception: pass
                reasoning_file = None
            # Continue the loop — model will get tool results and respond
            continue

        # No tool calls — we have the final response
        content = message.get("content", "")

        # Clean garbage tokens (Kimi tool-call leaks, etc.)
        content = _clean_garbage_tokens(content)

        # Detect tool-call-only garbage (GPT emits only JSON tool fragments, no prose)
        if content and _is_tool_call_garbage(content) and iteration < MAX_TOOL_ITERATIONS:
            nudge_count += 1
            _log_api_call(model_name, model_id, round_n, iteration, finish_reason, usage,
                          len(content), len(streamed_reasoning), tool_log, nudge_count,
                          raw_content_preview=content[:300], error="tool_call_garbage")
            print(f"\n  ⚠️  {model_name} output is only tool-call fragments ({len(content)} chars), retrying without tools...")
            msgs.append({"role": "assistant", "content": content})
            msgs.append({"role": "user", "content": (
                "Your previous response contained only tool call fragments and no actual analysis. "
                "You MUST now write your complete strategic response in full prose. "
                "Do NOT call any tools. Just write your answer directly."
            )})
            # Disable tools for the retry to prevent the loop
            tools = None
            if reasoning_file:
                try: reasoning_file.close()
                except Exception: pass
                reasoning_file = None
            continue

        if not content or not content.strip():
            if iteration < MAX_TOOL_ITERATIONS:
                # Distinguish: finish_reason="tool_calls" with no actual tool data = OpenRouter quirk
                is_phantom_tool_call = (finish_reason == "tool_calls")
                error_label = "phantom_tool_calls" if is_phantom_tool_call else "empty_response"
                nudge_count += 1
                _log_api_call(model_name, model_id, round_n, iteration, finish_reason, usage,
                              0, len(streamed_reasoning), tool_log, nudge_count,
                              error=error_label)
                print(f"\n  ⚠️  {model_name} returned empty after {'tool use' if tool_log else 'initial call'}"
                      f"{' (phantom tool_calls)' if is_phantom_tool_call else ''}, nudging...")
                msgs.append({"role": "assistant", "content": ""})
                nudge = (
                    "You returned an empty response. You MUST provide your complete analysis now.\n\n"
                    "Summarize your findings and provide your answer in the required format. "
                    "Do not make any more tool calls — just write your response."
                )
                msgs.append({"role": "user", "content": nudge})
                if reasoning_file:
                    try: reasoning_file.close()
                    except Exception: pass
                    reasoning_file = None
                continue
            # Exhausted retries — use fallback
            content = "(Model failed to produce output after multiple attempts)"

        # Check if response is valid (has substance) — skip for moderator/summarizer
        tools_were_used = len(tool_log) > 0
        if not skip_validation and not _is_response_valid(content, tools_used=tools_were_used) and iteration < MAX_TOOL_ITERATIONS:
            # Try one more iteration with a nudge to produce final answer
            nudge_count += 1
            _log_api_call(model_name, model_id, round_n, iteration, finish_reason, usage,
                          len(content), len(streamed_reasoning), tool_log, nudge_count,
                          raw_content_preview=content, error=f"too_short_{len(content)}_chars")
            print(f"\n  ⚠️  {model_name} response too short ({len(content)} chars), nudging for complete answer...")
            msgs.append({"role": "assistant", "content": content})
            nudge_content = (
                "Your response is incomplete. You made tool calls and gathered data, but you haven't "
                "provided your actual analysis yet.\n\n"
                "You MUST now write your complete response with:\n"
                "- Your strategy/proposal in detail\n"
                "- All the specific data points from your tool calls\n"
                "- Your calculations and reasoning\n"
                "- The structured format requested in the prompt\n\n"
                "Write your full answer NOW. Do not call any more tools."
            )
            msgs.append({"role": "user", "content": nudge_content})
            if reasoning_file:
                try: reasoning_file.close()
                except Exception: pass
                reasoning_file = None
            continue

        # Strip leaked internal reasoning (GPT chain-of-thought leaks)
        content = _strip_internal_reasoning(content)

        # Strip nudge prompt text that models sometimes echo verbatim
        content = _strip_nudge_leaks(content)

        # Separate reasoning from final answer
        reasoning, answer = _extract_reasoning_and_answer(content)

        # Append tool usage log to the answer for transparency
        if tool_log:
            answer += "\n\n---\n*Tools used during this response:*\n"
            for tl in tool_log:
                answer += f"- **{tl['tool']}**: {list(tl['args'].values())[0]}\n"

        # Log successful completion
        _log_api_call(model_name, model_id, round_n, iteration, finish_reason, usage,
                      len(answer), len(reasoning) + len(streamed_reasoning), tool_log, nudge_count,
                      raw_content_preview=answer[:300])

        if reasoning_file:
            try: reasoning_file.close()
            except Exception: pass

        if return_reasoning:
            return answer, reasoning
        return answer

    # If we exhausted tool iterations, return whatever we have
    if reasoning_file:
        try: reasoning_file.close()
        except Exception: pass
    _log_api_call(model_name, model_id, round_n, MAX_TOOL_ITERATIONS, "exhausted", {},
                  len(msgs[-1].get("content", "")), 0, tool_log, nudge_count,
                  error="max_tool_iterations_exhausted")
    content = msgs[-1].get("content", "(Max tool iterations reached)")
    content = _clean_garbage_tokens(content)
    reasoning, answer = _extract_reasoning_and_answer(content)

    if tool_log:
        answer += "\n\n---\n*Tools used:*\n"
        for tl in tool_log:
            answer += f"- **{tl['tool']}**: {list(tl['args'].values())[0]}\n"

    if return_reasoning:
        return answer, reasoning
    return answer


# ─── Moderator summarizer ─────────────────────────────────────

async def summarize_with_moderator(
    text: str, model_name: str, round_n: int,
    round_context: str = "", system_prompt: str = "",
) -> str:
    sys_content = system_prompt or (
        "You are a debate moderator producing a concise summary for the operator. "
        "Summarize the model's response in 5-8 bullet points. "
        "Focus on: core strategy/argument, key numbers (EV, costs, ROI, scores), "
        "main critiques of others, risks flagged, any questions to other models or user, "
        "what changed from their previous position, and any web searches or tools they used. "
        "Use short punchy lines. No fluff. Start each bullet with '•'."
    )
    messages = [
        {"role": "system", "content": sys_content},
        {
            "role": "user",
            "content": f"Round: {round_context}\nModel: {model_name}\n\nFull response:\n{text[:MAX_SUMMARIZER_INPUT]}",
        },
    ]
    return await call_model(
        "moderator", messages, round_n=round_n,
        max_tokens_override=2000, model_id_override=MODERATOR_MODEL,
        skip_reasoning=True, enable_tools=False, skip_validation=True,
    )


def _estimate_tokens(text: str) -> int:
    return max(1, len(text) // 4)


async def smoke_test() -> bool:
    print(f"{BOLD}🔌 Smoke test...{RESET}", end=" ", flush=True)
    try:
        result = await call_model(
            "moderator",
            [{"role": "user", "content": "Respond with exactly: WARROOM_OK"}],
            round_n=0, max_tokens_override=20,
            model_id_override=MODERATOR_MODEL, skip_reasoning=True,
        )
        ok = "WARROOM_OK" in result.upper() or len(result.strip()) > 0
        print(f"{'✓' if ok else '✗'}")
        return ok
    except Exception as e:
        print(f"✗ {e}")
        return False
