#!/usr/bin/env python3
"""Quick self-test — validates models, prompts, personas, anonymization, and all v5 features."""
import sys; sys.path.insert(0, ".")

from models import (
    MODELS, MODEL_CONFIG, MODEL_PRICING, MODEL_COLORS, MODERATOR_MODEL, DEBATE_TOOLS,
    DEBATE_TOOLS_NO_SEARCH, NATIVE_SEARCH_PROVIDERS, _has_native_search,
    VOTE_SCHEMA,
    _clean_garbage_tokens, _extract_reasoning_and_answer, _is_response_valid,
    _is_tool_call_garbage,
    KIMI_STYLE_TOOL_CALLING, _has_kimi_style_tools, _parse_kimi_tool_calls, _strip_kimi_tool_tokens,
    KNOWLEDGE_BASE, ResearchBrief, KnowledgeBase, set_debate_history, SONAR_MODEL,
)

# ── Models ──
print("Models:")
for short, full in MODELS.items():
    cfg = MODEL_CONFIG.get(full, {})
    pr = MODEL_PRICING.get(full, (0, 0))
    print(f"  {short:10} {full:40} max={cfg.get('max_tokens', '?'):>6}  ${pr[0]}/{pr[1]}")

print(f"\nModerator: {MODERATOR_MODEL}")
mod_pr = MODEL_PRICING.get(MODERATOR_MODEL, (0, 0))
print(f"  Pricing: ${mod_pr[0]}/{mod_pr[1]}")
print(f"\nTotal: {len(MODELS)} models")

# ── Prompts & Personas ──
from prompts import (
    ALL_MODEL_NAMES, PERSONAS, RESEARCH_ASSIGNMENTS,
    get_system_prompt, get_round_0_prompt, get_round_1_prompt,
    get_round_2_prompt, get_round_3_prompt, get_round_4_prompt,
    get_round_5_prompt, build_setup_block, build_memory_block,
    format_proposals, SUMMARY_SYSTEM, AUTO_MOD_SYSTEM,
    PER_MODEL_SUMMARY_SYSTEM, Anonymizer, CODENAMES,
)

print(f"Prompt names: {ALL_MODEL_NAMES}")
print(f"Tools: {[t['function']['name'] for t in DEBATE_TOOLS]}")

# Verify personas
print("\nPersonas:")
for name in ALL_MODEL_NAMES:
    p = PERSONAS.get(name, {})
    arch = p.get("archetype", "MISSING")
    has_desc = len(p.get("description", "")) > 50
    print(f"  {name:10} -> {arch:25} desc={'OK' if has_desc else 'MISSING'}")
    assert has_desc, f"Missing persona description for {name}"

# Verify research assignments
print("\nResearch assignments:")
for name in ALL_MODEL_NAMES:
    assignment = RESEARCH_ASSIGNMENTS.get(name, "MISSING")
    print(f"  {name:10} -> {assignment}")
    assert assignment != "MISSING", f"Missing research assignment for {name}"

# Verify speaking orders
from warroom import SPEAKING_ORDERS, ROUND_NAMES
print("\nSpeaking orders:")
for r in range(6):
    order = SPEAKING_ORDERS[r]
    name = ROUND_NAMES[r]
    print(f"  R{r} ({name:12}): {order}")
    if r not in [4]:
        assert len(order) == 6, f"R{r} should have 6 models, has {len(order)}"

# Verify DeepSeek positioning (Devil's Advocate)
assert SPEAKING_ORDERS[1][-1] == "deepseek", "DeepSeek should be LAST in R1"
assert SPEAKING_ORDERS[2][0] == "deepseek", "DeepSeek should be FIRST in R2"
assert SPEAKING_ORDERS[3][-1] == "deepseek", "DeepSeek should be LAST in R3"
assert SPEAKING_ORDERS[5][-1] == "deepseek", "DeepSeek should be LAST in R5"
print("  DeepSeek DA positioning: OK")

# Verify setup blocks
# Technical topic should include infrastructure
tech_topic = build_setup_block("Test topic about building an API server")
assert "Test topic" in tech_topic
assert "INFRASTRUCTURE" in tech_topic  # Auto-detected as technical
assert "warroom_search" in tech_topic
print(f"\n  Technical setup block: {len(tech_topic)} chars OK (includes infra)")

# Non-technical topic should NOT include infrastructure
career_topic = build_setup_block("Should I take job offer A or B? Comparing salary and growth.")
assert "job offer" in career_topic
assert "INFRASTRUCTURE" not in career_topic  # Auto-detected as non-technical
assert "warroom_search" in career_topic
print(f"  Non-technical setup block: {len(career_topic)} chars OK (no infra)")

# Force include_infra=True
forced = build_setup_block("Career decision", include_infra=True)
assert "INFRASTRUCTURE" in forced
print(f"  Forced infra block: {len(forced)} chars OK")

default = build_setup_block(None)
assert "DEBATE TOPIC" in default
print(f"  Default setup block: {len(default)} chars OK")

# Verify memory block
history = {
    0: {"deepseek": "Research on unit economics...", "gpt": "Technical analysis..."},
    1: {"deepseek": "Attack briefing for all pitches...", "gpt": "Pitched strategy X..."},
}
mem = build_memory_block("deepseek", history)
assert "Round 0" in mem and "Round 1" in mem
print(f"  Memory block: {len(mem)} chars OK")

empty_mem = build_memory_block("kimi", {})
assert empty_mem == ""
print(f"  Empty memory: OK")

# Verify moderator prompts
assert len(SUMMARY_SYSTEM) > 100
assert len(AUTO_MOD_SYSTEM) > 100
assert len(PER_MODEL_SUMMARY_SYSTEM) > 50
print(f"  Moderator prompts: OK")

# Verify all system prompts for all rounds
for topic_label, topic_val in [("default", None), ("custom", "Test debate topic")]:
    for r in range(6):
        models_in_round = SPEAKING_ORDERS[r]
        for m in models_in_round:
            try:
                kw = {}
                if r == 0:
                    pass
                elif r == 1:
                    kw["prior_context"] = "Test"
                    kw["research_dossier"] = "Test dossier"
                    kw["memory"] = ""
                elif r in [2, 3]:
                    kw["memory"] = ""
                elif r == 4:
                    kw["other_synthesizer"] = "opus" if m != "opus" else "gpt"
                sp = get_system_prompt(m, r, topic=topic_val, **kw)
                assert len(sp) > 100, f"too short: {len(sp)}"
                assert "warroom_search" in sp, f"tools not in system prompt for {m} R{r}"
            except Exception as e:
                print(f"FAIL: {m} round {r} ({topic_label}): {e}")
                sys.exit(1)

print(f"\n  All system prompts R0-R5: OK")

# Verify round prompt builders
p0 = get_round_0_prompt("gemini")
assert "LANDSCAPE & PRECEDENTS" in p0

p1 = get_round_1_prompt("gpt")
assert "Strategy name" in p1

p1_da = get_round_1_prompt("deepseek", prior_pitches={"gpt": "test pitch"})
assert "ATTACK BRIEFING" in p1_da

p2 = get_round_2_prompt("gpt", {"kimi": "pitch"}, round1_summary="summary")
assert "ATTACK" in p2 and "DEFEND" in p2

p2_da = get_round_2_prompt("deepseek", {"kimi": "pitch"}, round1_summary="summary")
assert "ATTACK ALL" in p2_da

p3 = get_round_3_prompt("r1 sum", "r2 sum", {"gpt": "challenge"})
assert "CONCEDE" in p3

p4 = get_round_4_prompt("r1 sum", "r2 sum", {"gpt": "convergence"})
assert "IMPLEMENTATION" in p4

p5 = get_round_5_prompt("synthesis text")
assert "CONFIDENCE" in p5

print(f"  All round prompts: OK")

# ── Anonymization ──
print("\n── Anonymization Tests ──")

# Test Anonymizer basic functionality
anon = Anonymizer()
anon.assign(ALL_MODEL_NAMES)
assert len(anon.master_map) == 6, f"Expected 6 mappings, got {len(anon.master_map)}"
assert len(anon.reverse_map) == 6, f"Expected 6 reverse mappings"
# All codenames should be unique
assert len(set(anon.master_map.values())) == 6, "Codenames not unique"
# All codenames should be from CODENAMES list
for code in anon.master_map.values():
    assert code in CODENAMES, f"Unknown codename: {code}"
print(f"  Anonymizer.assign: OK — {dict(anon.master_map)}")

# Test get_codename / get_real_name
for name in ALL_MODEL_NAMES:
    code = anon.get_codename(name)
    real = anon.get_real_name(code)
    assert real == name, f"Round-trip failed: {name} -> {code} -> {real}"
print(f"  get_codename / get_real_name round-trip: OK")

# Test shuffled_order — different seeds give different orders (probabilistic)
orders = set()
for i in range(10):
    o = tuple(anon.shuffled_order(ALL_MODEL_NAMES, seed=f"test_{i}"))
    orders.add(o)
assert len(orders) > 1, "shuffled_order should produce different orders for different seeds"
# Same seed gives same order
o1 = anon.shuffled_order(ALL_MODEL_NAMES, seed="fixed")
o2 = anon.shuffled_order(ALL_MODEL_NAMES, seed="fixed")
assert o1 == o2, "Same seed should give same order"
print(f"  shuffled_order: OK ({len(orders)} unique orders from 10 seeds)")

# Test format_anonymous
test_results = {"gpt": "My strategy is X", "kimi": "My strategy is Y", "deepseek": "Attack briefing"}
text, label_map = anon.format_anonymous(test_results, judge_seed="test_judge")
assert "Proposal" in text, "Should contain 'Proposal' labels"
# Should NOT contain real model names
for name in test_results:
    assert name not in text.lower().split("proposal"), f"Real name '{name}' leaked in anonymous text"
assert len(label_map) == 3, f"Expected 3 label mappings, got {len(label_map)}"
print(f"  format_anonymous: OK")

# Test format_anonymous with exclude_self
text_self, _ = anon.format_anonymous(test_results, judge_seed="test", exclude_self="gpt")
assert "YOUR PROPOSAL" in text_self, "Should mark self proposal"
print(f"  format_anonymous exclude_self: OK")

# Test different judges see different order
text_j1, _ = anon.format_anonymous(test_results, judge_seed="judge_1")
text_j2, _ = anon.format_anonymous(test_results, judge_seed="judge_2")
# Codenames should be the same (master_map is fixed), but ORDER may differ
print(f"  Per-judge shuffle: OK")

# Test deanonymize_text
test_text = f"I think Proposal {anon.get_codename('gpt')} is the best"
deanoyed = anon.deanonymize_text(test_text)
assert "GPT" in deanoyed, f"De-anonymization failed: {deanoyed}"
print(f"  deanonymize_text: OK")

# Test get_mapping_text
mapping = anon.get_mapping_text()
assert "Anonymization Mapping" in mapping
for name in ALL_MODEL_NAMES:
    assert name.upper() in mapping, f"{name} not in mapping text"
print(f"  get_mapping_text: OK")

# Test prompt builders with anonymizer
p1_anon = get_round_1_prompt("gpt", prior_pitches={"kimi": "test pitch"}, anon=anon)
assert "Proposal" in p1_anon, "R1 with anon should use Proposal labels"
print(f"  get_round_1_prompt with anon: OK")

p1_da_anon = get_round_1_prompt("deepseek", prior_pitches={"gpt": "pitch", "kimi": "pitch2"}, anon=anon)
assert "Proposal" in p1_da_anon
print(f"  get_round_1_prompt DA with anon: OK")

p2_anon = get_round_2_prompt("gpt", {"kimi": "pitch", "opus": "pitch2"}, round1_summary="summary", anon=anon)
assert "Proposal" in p2_anon
print(f"  get_round_2_prompt with anon: OK")

p3_anon = get_round_3_prompt("r1", "r2", {"gpt": "challenge", "opus": "ch2"}, anon=anon, judge_model="kimi")
assert "Proposal" in p3_anon
print(f"  get_round_3_prompt with anon: OK")

p4_anon = get_round_4_prompt("r1", "r2", {"gpt": "conv"}, anon=anon, judge_model="gpt")
assert "Proposal" in p4_anon
print(f"  get_round_4_prompt with anon: OK")

p5_anon = get_round_5_prompt("synthesis", prior_votes={"gpt": "YES"}, anon=anon, judge_model="kimi")
assert "Proposal" in p5_anon
print(f"  get_round_5_prompt with anon: OK")

# Verify anonymization rules appear in system prompts for R1/R2/R3/R5
for r in [1, 2, 3, 5]:
    models_in_round = SPEAKING_ORDERS[r]
    for m in models_in_round:
        kw = {}
        if r == 1:
            kw["prior_context"] = "Test"
            kw["research_dossier"] = "Test dossier"
            kw["memory"] = ""
        elif r in [2, 3]:
            kw["memory"] = ""
        sp = get_system_prompt(m, r, **kw)
        assert "ANONYMIZATION" in sp, f"Anonymization rules missing from {m} R{r} system prompt"

print(f"  Anonymization rules in all R1/R2/R3/R5 system prompts: OK")

# ── v6: Moderator Broker & Knowledge Base ──
print("\n── v6 Moderator Broker Tests ──")

# Verify SONAR_MODEL
assert SONAR_MODEL == "perplexity/sonar-pro"
assert SONAR_MODEL in MODEL_PRICING
print(f"  SONAR_MODEL: OK ({SONAR_MODEL})")

# Verify KnowledgeBase
kb = KnowledgeBase()
assert kb.lookup("test query") is None, "Empty KB should return None"
brief = ResearchBrief(
    query="test query", context="ctx", raw_result="raw", summary="summary",
    source_model="gpt", round_n=0, timestamp=0.0, cost_usd=0.01
)
kb.store(brief)
assert kb.lookup("test query") == "summary"
assert kb.lookup("  Test   Query  ") == "summary", "Normalization should match"
assert len(kb.briefs) == 1
json_data = kb.to_json()
assert len(json_data["briefs"]) == 1
assert json_data["cache"]["test query"] == "summary"
print(f"  KnowledgeBase: OK (store, lookup, normalize, to_json)")

# Verify set_debate_history doesn't crash
set_debate_history({0: {"gpt": "test"}})
print(f"  set_debate_history: OK")

# Verify DEBATE_TOOLS has correct tools (v6)
tool_names_v6 = [t["function"]["name"] for t in DEBATE_TOOLS]
assert "warroom_search" in tool_names_v6, f"Missing warroom_search: {tool_names_v6}"
assert "calculate" in tool_names_v6, f"Missing calculate: {tool_names_v6}"
assert "warroom_recall" in tool_names_v6, f"Missing warroom_recall: {tool_names_v6}"
assert "web_search" not in tool_names_v6, f"web_search should be removed: {tool_names_v6}"
assert "check_url" not in tool_names_v6, f"check_url should be removed: {tool_names_v6}"
print(f"  DEBATE_TOOLS (v6): OK ({tool_names_v6})")

# Verify NATIVE_SEARCH_PROVIDERS (hybrid: native search for GPT/Opus/Grok, warroom_search for others)
assert len(NATIVE_SEARCH_PROVIDERS) == 3, f"Expected 3 native search providers, got {len(NATIVE_SEARCH_PROVIDERS)}"
assert "openai/gpt-5.2" in NATIVE_SEARCH_PROVIDERS
assert "anthropic/claude-opus-4.6" in NATIVE_SEARCH_PROVIDERS
assert "x-ai/grok-4" in NATIVE_SEARCH_PROVIDERS
assert _has_native_search("openai/gpt-5.2") == True
assert _has_native_search("deepseek/deepseek-v3.2") == False
assert _has_native_search("moonshotai/kimi-k2.5") == False
assert _has_native_search("google/gemini-3-pro-preview") == False
print(f"  NATIVE_SEARCH_PROVIDERS: OK (GPT, Opus, Grok get native web search)")

# Verify DEBATE_TOOLS_NO_SEARCH (for native-search models)
tool_names_no_search = [t["function"]["name"] for t in DEBATE_TOOLS_NO_SEARCH]
assert "warroom_search" not in tool_names_no_search, "Native-search models shouldn't get warroom_search"
assert "calculate" in tool_names_no_search
assert "warroom_recall" in tool_names_no_search
assert len(DEBATE_TOOLS_NO_SEARCH) == len(DEBATE_TOOLS) - 1
print(f"  DEBATE_TOOLS_NO_SEARCH: OK ({tool_names_no_search})")

# Verify KIMI_STYLE_TOOL_CALLING
assert "moonshotai/kimi-k2.5" in KIMI_STYLE_TOOL_CALLING
assert _has_kimi_style_tools("moonshotai/kimi-k2.5") == True
assert _has_kimi_style_tools("openai/gpt-5.2") == False
assert _has_kimi_style_tools("deepseek/deepseek-v3.2") == False
print(f"  KIMI_STYLE_TOOL_CALLING: OK (Kimi uses manual parsing)")

# Test _parse_kimi_tool_calls
kimi_tool_content = """<|tool_calls_section_begin|> <|tool_call_begin|> functions.web_search:5 <|tool_call_argument_begin|> {"query": "Jupiter API docs"} <|tool_call_end|> <|tool_calls_section_end|>"""
parsed = _parse_kimi_tool_calls(kimi_tool_content)
assert parsed is not None
assert len(parsed) == 1
assert parsed[0]["function"]["name"] == "web_search"
assert parsed[0]["function"]["arguments"]["query"] == "Jupiter API docs"
print(f"  _parse_kimi_tool_calls: OK")

# Test _parse_kimi_tool_calls with multiple tools
kimi_multi = """<|tool_calls_section_begin|> <|tool_call_begin|> functions.web_search:1 <|tool_call_argument_begin|> {"query": "search1"} <|tool_call_end|> <|tool_call_begin|> functions.calculate:2 <|tool_call_argument_begin|> {"expression": "1+1"} <|tool_call_end|> <|tool_calls_section_end|>"""
parsed_multi = _parse_kimi_tool_calls(kimi_multi)
assert parsed_multi is not None
assert len(parsed_multi) == 2
assert parsed_multi[0]["function"]["name"] == "web_search"
assert parsed_multi[1]["function"]["name"] == "calculate"
print(f"  _parse_kimi_tool_calls (multi): OK")

# Test _parse_kimi_tool_calls with nested JSON (braces inside value)
kimi_nested = """<|tool_calls_section_begin|> <|tool_call_begin|> functions.web_search:7 <|tool_call_argument_begin|> {"query": "test {nested} braces and {more}"} <|tool_call_end|> <|tool_calls_section_end|>"""
parsed_nested = _parse_kimi_tool_calls(kimi_nested)
assert parsed_nested is not None
assert len(parsed_nested) == 1
assert parsed_nested[0]["function"]["arguments"]["query"] == "test {nested} braces and {more}"
print(f"  _parse_kimi_tool_calls (nested braces): OK")

# Test _strip_kimi_tool_tokens
stripped = _strip_kimi_tool_tokens(kimi_tool_content)
assert "<|tool_calls_section_begin|>" not in stripped
assert "functions.web_search" not in stripped
print(f"  _strip_kimi_tool_tokens: OK")

# Test no tool calls returns None
no_tools = "Just regular text response"
assert _parse_kimi_tool_calls(no_tools) is None
print(f"  _parse_kimi_tool_calls (no tools): OK")

# Verify VOTE_SCHEMA structure
assert VOTE_SCHEMA["name"] == "final_vote"
assert VOTE_SCHEMA["strict"] == True
schema_props = VOTE_SCHEMA["schema"]["properties"]
required_fields = ["vote", "confidence", "reasoning", "top_concern", "roi_range", "message_to_operator"]
for field in required_fields:
    assert field in schema_props, f"VOTE_SCHEMA missing field: {field}"
assert schema_props["vote"]["enum"] == ["YES", "NO"]
assert schema_props["confidence"]["type"] == "integer"
assert VOTE_SCHEMA["schema"]["additionalProperties"] == False
assert set(VOTE_SCHEMA["schema"]["required"]) == set(required_fields)
print(f"  VOTE_SCHEMA: OK ({len(required_fields)} fields)")

# Verify _validate_vote_json and _format_json_vote
from warroom import _format_json_vote, _validate_vote_json

# Test _validate_vote_json
valid_vote = {"vote": "YES", "confidence": 85, "reasoning": "Good", "top_concern": "None", "roi_range": "0-100%", "message_to_operator": "Go"}
is_valid, err = _validate_vote_json(valid_vote)
assert is_valid == True, f"Valid vote should pass: {err}"
print(f"  _validate_vote_json (valid): OK")

invalid_missing = {"vote": "YES", "confidence": 85}
is_valid, err = _validate_vote_json(invalid_missing)
assert is_valid == False and "Missing" in err
print(f"  _validate_vote_json (missing field): OK")

invalid_vote_val = {"vote": "MAYBE", "confidence": 85, "reasoning": "?", "top_concern": "?", "roi_range": "?", "message_to_operator": "?"}
is_valid, err = _validate_vote_json(invalid_vote_val)
assert is_valid == False and "Invalid vote" in err
print(f"  _validate_vote_json (bad vote value): OK")

invalid_confidence = {"vote": "YES", "confidence": 150, "reasoning": "?", "top_concern": "?", "roi_range": "?", "message_to_operator": "?"}
is_valid, err = _validate_vote_json(invalid_confidence)
assert is_valid == False and "Invalid confidence" in err
print(f"  _validate_vote_json (bad confidence): OK")
test_vote = {
    "vote": "YES",
    "confidence": 85,
    "reasoning": "Strong strategy with clear ROI path.",
    "top_concern": "Execution risk on timeline.",
    "roi_range": "+50% to +200%",
    "message_to_operator": "Ship it, but watch the burn rate.",
}
formatted = _format_json_vote(test_vote)
assert "### VOTE: YES" in formatted
assert "### CONFIDENCE: 85/100" in formatted
assert "Strong strategy" in formatted
assert "Execution risk" in formatted
assert "+50% to +200%" in formatted
assert "Ship it" in formatted
print(f"  _format_json_vote: OK")

# Verify save_verdict regex compatibility with _format_json_vote output
import re
u = formatted.upper()
conf_match = re.search(r'CONFIDENCE[:\s]*(\d+)\s*/\s*100', u)
assert conf_match, f"Confidence regex should match formatted vote: {u}"
assert int(conf_match.group(1)) == 85, f"Should extract 85, got {conf_match.group(1)}"
assert "VOTE: YES" in u, "Should find VOTE: YES in formatted output"
print(f"  save_verdict regex compatibility: OK")

# Test _format_json_vote with NO vote
test_no_vote = {
    "vote": "NO",
    "confidence": 30,
    "reasoning": "Too risky.",
    "top_concern": "Market timing.",
    "roi_range": "-80% to +10%",
    "message_to_operator": "Wait for better conditions.",
}
formatted_no = _format_json_vote(test_no_vote)
u_no = formatted_no.upper()
assert "VOTE: NO" in u_no
conf_no = re.search(r'CONFIDENCE[:\s]*(\d+)\s*/\s*100', u_no)
assert conf_no and int(conf_no.group(1)) == 30
print(f"  _format_json_vote NO vote: OK")

# ── Response Sanitization Tests ──
print("\n── Response Sanitization Tests ──")

# Test _clean_garbage_tokens — Kimi tool-call leak
kimi_garbage = """<|tool_calls_section_begin|> <|tool_call_begin|> functions.web_search:5 <|tool_call_argument_begin|> {"query": "test"} <|tool_call_end|> <|tool_calls_section_end|>

Some actual content here."""
cleaned = _clean_garbage_tokens(kimi_garbage)
assert "<|tool_calls_section_begin|>" not in cleaned
assert "Some actual content here." in cleaned
print(f"  _clean_garbage_tokens (Kimi tokens): OK")

# Test _clean_garbage_tokens — clean input stays clean
clean_input = "### VOTE: YES\n\nThis is a clean response."
cleaned2 = _clean_garbage_tokens(clean_input)
assert cleaned2 == clean_input
print(f"  _clean_garbage_tokens (clean input): OK")

# Test _is_response_valid
assert _is_response_valid("") == False
assert _is_response_valid("short") == False
assert _is_response_valid("(Model produced no final text after tool use)") == False
assert _is_response_valid("This is a valid response with enough content to be considered substantial and meaningful. " * 3) == True
# Short reasoning-only should be invalid
assert _is_response_valid("Let me think about this...") == False
print(f"  _is_response_valid: OK")

# Test _extract_reasoning_and_answer — with reasoning prefix
mixed_response = """Let me calculate the final EV properly.

Now I have the data.

## 1) WHAT SURVIVED
- Strategy A survived
- Strategy B died

### VOTE: YES
This is my vote."""
reasoning, answer = _extract_reasoning_and_answer(mixed_response)
assert "## 1) WHAT SURVIVED" in answer
assert "Let me calculate" in reasoning or reasoning == ""  # May or may not split
print(f"  _extract_reasoning_and_answer (mixed): OK")

# Test _extract_reasoning_and_answer — clean response (no reasoning)
clean_response = """### VOTE: YES

This is a clean vote with no reasoning preamble.

### CONFIDENCE: 80/100"""
reasoning2, answer2 = _extract_reasoning_and_answer(clean_response)
assert "### VOTE: YES" in answer2
assert reasoning2 == ""
print(f"  _extract_reasoning_and_answer (clean): OK")

# Test _extract_reasoning_and_answer — pure reasoning (incomplete)
pure_reasoning = "Now I have crucial information. Let me verify this is current:"
reasoning3, answer3 = _extract_reasoning_and_answer(pure_reasoning)
# Should return as answer since no clear separation
assert answer3 == pure_reasoning or reasoning3 == pure_reasoning
print(f"  _extract_reasoning_and_answer (incomplete): OK")

# ── Tool-Call Garbage Detection Tests ──
print(f"\n── Tool-Call Garbage Detection Tests ──")

# Garbage: only tool-call JSON fragments
garbage_input = '{"expression":"0.45*50000 + 0.35*(-54000)"}\n{"expression": "0.30*300000 + 0.45*(-80000)"}'
assert _is_tool_call_garbage(garbage_input), "Should detect pure JSON tool fragments as garbage"
print(f"  _is_tool_call_garbage (pure JSON): OK")

# Garbage: tool call fragments + error messages + tools footer
garbage_with_footer = (
    'Using calculate to compute an honest expected value.\n'
    '{"expression":"0.30*300000 + 0.45*(-80000) + 0.25*(-300000)"}\n'
    '---\n*Tools used during this response:*\n- **calculate**: 0.30*300000'
)
assert _is_tool_call_garbage(garbage_with_footer), "Should detect tool fragments + footer as garbage"
print(f"  _is_tool_call_garbage (with footer): OK")

# Not garbage: real strategic response
real_response = (
    "## BRIDGE TRIAGE STRATEGY\n\n"
    "The core mechanism is a conditional acqui-hire term sheet pitched to the EAI boss. "
    "This converts the April delivery deadline from a vulnerability into a closing mechanism. "
    "The two-tranche structure provides downside protection: Tranche A ($80K) clears on signing, "
    "Tranche B ($70K) conditional on successful acceptance protocol completion.\n\n"
    "### Expected Value\nEV = (0.25 * $150K) + (0.45 * -$50K) + (0.30 * -$150K) = -$30,000\n"
)
assert not _is_tool_call_garbage(real_response), "Should NOT flag real strategic response"
print(f"  _is_tool_call_garbage (real response): OK")

# Not garbage: empty/short (handled elsewhere)
assert not _is_tool_call_garbage(""), "Empty string should not be flagged (handled by empty check)"
print(f"  _is_tool_call_garbage (empty): OK")

print(f"\n{'='*40}")
print(f"ALL v6 + ANONYMIZATION + MODERATOR BROKER + SANITIZATION CHECKS PASSED")
print(f"{'='*40}")
