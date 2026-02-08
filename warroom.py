#!/usr/bin/env python3
"""
War Room v6 — Automated Multi-LLM Strategy Debate System

6 models · 6 rounds (0-5) · Persona-driven · Progressive summarization
DeepSeek as permanent Devil's Advocate · Smart auto-moderator
Confidence-weighted voting · Opus-driven topic discovery
"""

import asyncio
import json
import os
import re
import sys
import time
from datetime import datetime, timezone
from pathlib import Path

from rich.console import Console
from rich.markdown import Markdown
from rich.panel import Panel

# Rich console for markdown rendering
CONSOLE = Console(highlight=False)

from models import (
    MODELS, MODEL_COLORS, RESET, BOLD, DIM, MODERATOR_MODEL, SUMMARIZER_MODEL,
    call_model, cost_tracker, smoke_test,
    summarize_with_moderator, VOTE_SCHEMA,
    set_debug_dir, set_debate_history, KNOWLEDGE_BASE,
    _is_tool_call_garbage,
)
from prompts import (
    get_system_prompt, get_round_0_prompt, get_round_1_prompt,
    get_round_2_prompt, get_round_3_prompt, get_round_4_prompt,
    get_round_5_prompt, format_proposals, format_moderator_injection,
    DEFAULT_TOPIC, DISCOVERY_SYSTEM, DISCOVERY_FIRST_MESSAGE, INFRA_BLOCK,
    SUMMARY_SYSTEM, PER_MODEL_SUMMARY_SYSTEM, AUTO_MOD_SYSTEM,
    build_memory_block, RESEARCH_ASSIGNMENTS, ALL_MODEL_NAMES,
    Anonymizer, PERSONAS,
    # Configurable limits
    MAX_RESEARCH_DOSSIER_CHARS, MAX_ROUND_SUMMARY_INPUT, MAX_AUTO_MOD_INPUT,
    MAX_SUMMARIZER_INPUT,
)

# Default: sessions/ next to this script so it works from any CWD and on any OS
BASE_DIR = Path(os.environ.get("WARROOM_DIR", Path(__file__).resolve().parent / "sessions"))
ALL_MODELS = list(MODELS.keys())
SYNTHESIZERS = ["gpt", "opus"]

# Each run gets its own timestamped directory
SESSION_ID = datetime.now().strftime("%Y%m%d_%H%M%S")
ROUNDS_DIR = BASE_DIR / SESSION_ID

# Session state
SESSION_TOPIC: str | None = None

# Anonymizer — maps real model names to codenames, shuffles per judge
ANONYMIZER: Anonymizer = Anonymizer()

# Stores full responses per round for memory/summarization
# {round_n: {model_name: response_text}}
DEBATE_HISTORY: dict[int, dict[str, str]] = {}

# Stores round summaries (argument-threaded)
# {round_n: summary_text}
ROUND_SUMMARIES: dict[int, str] = {}

# Speaking order rotates each round so no model always goes first/last
SPEAKING_ORDERS = {
    0: ["gemini", "deepseek", "kimi", "gpt", "opus", "grok"],  # research
    1: ["kimi", "gpt", "opus", "gemini", "grok", "deepseek"],  # deepseek last (DA watches all)
    2: ["deepseek", "grok", "gemini", "kimi", "opus", "gpt"],  # deepseek first (DA sets tone)
    3: ["opus", "gpt", "grok", "kimi", "gemini", "deepseek"],  # deepseek last (final assessment)
    4: ["gpt", "opus"],  # synthesizers only
    5: ["gemini", "grok", "kimi", "gpt", "opus", "deepseek"],  # deepseek last (DA verdict)
}

ROUND_NAMES = {
    0: "RESEARCH",
    1: "PITCH",
    2: "CHALLENGE",
    3: "CONVERGENCE",
    4: "SYNTHESIS",
    5: "FINAL VOTE",
}


def banner():
    print(f"""
{BOLD}\033[97m
 ╔═══════════════════════════════════════════════╗
 ║          W A R   R O O M   v5                 ║
 ║   6 Models · 6 Rounds · Persona-Driven        ║
 ║   Devil's Advocate · Smart Moderator           ║
 ╚═══════════════════════════════════════════════╝
{RESET}""")


def print_header(round_n: int):
    name = ROUND_NAMES[round_n]
    models = ", ".join(SPEAKING_ORDERS[round_n])
    print(f"\n{BOLD}\033[97m{'═'*55}")
    print(f"  ROUND {round_n} — {name}")
    print(f"  Speaking order: {models}")
    print(f"{'═'*55}{RESET}")


def print_model_done(model_name: str, summary: str, position: int, total: int):
    """Print model completion with markdown rendering."""
    color = MODEL_COLORS.get(model_name, "\033[97m")
    archetype = PERSONAS.get(model_name, {}).get("archetype", "")
    label = f"{model_name.upper()}" + (f" ({archetype})" if archetype else "")
    print(f"\n{color}{BOLD}  [{position}/{total}] {label}{RESET}")

    # Convert • bullets to markdown-compatible - bullets
    md_text = summary.strip().replace("• ", "- ").replace("•", "- ")

    # Render summary as markdown with rich (constrained width)
    try:
        md = Markdown(md_text)
        CONSOLE.print(Panel(md, border_style="dim", padding=(0, 1), width=min(100, CONSOLE.width - 4)))
    except Exception:
        # Fallback to plain text if markdown fails
        for line in summary.strip().split("\n"):
            print(f"{color}  {line}{RESET}")


def print_cost():
    print(f"{DIM}  💰 ${cost_tracker.total_cost():.4f} spent{RESET}")


# Live steering — operator can inject guidance mid-round
LIVE_STEERING: str = ""


def _has_questions_for_operator(results: dict[str, str]) -> bool:
    """Check if any model asked questions for the operator."""
    question_markers = [
        "question for the operator",
        "questions for the operator",
        "question to the operator",
        "questions to the operator",
        "ask the operator",
        "operator should clarify",
        "need clarification",
        "unclear from the brief",
    ]
    all_text = "\n".join(results.values()).lower()
    return any(marker in all_text for marker in question_markers)


def intra_round_check(round_n: int, position: int, total: int, last_model: str) -> str:
    """Quick check between models within a round.

    Non-blocking by default — auto-continues after 2 seconds.
    User can type 's' + ENTER within that window to enter steering mode.

    Returns steering instruction if provided, empty string otherwise.
    """
    import select as _select

    global LIVE_STEERING

    remaining = total - position
    if remaining == 0:
        return LIVE_STEERING  # Last model done, no more steering needed

    # Non-blocking: wait up to 2 seconds for user input
    print(f"\n{DIM}  [{position}/{total}] 's' to steer {remaining} remaining ({2}s)...{RESET}", end=" ", flush=True)

    try:
        # Use select for non-blocking stdin check (Unix)
        ready, _, _ = _select.select([sys.stdin], [], [], 2.0)
        if not ready:
            # Timeout — auto-continue
            print(f"\r{' '*70}\r", end="")  # clear the prompt line
            return LIVE_STEERING

        user_input = sys.stdin.readline().strip()

        if not user_input:
            return LIVE_STEERING

        if user_input.lower() in ('s', 'steer'):
            # Enter steering mode (this part IS blocking — user explicitly asked)
            print(f"{BOLD}\033[93m  STEERING: What guidance for remaining models?{RESET}")
            print(f"{DIM}  (This will be injected into prompts for the rest of this round){RESET}")
            try:
                steering = input("  > ").strip()
                if steering:
                    LIVE_STEERING = steering
                    print(f"{BOLD}\033[92m  ✓ Steering set: \"{steering[:70]}{'...' if len(steering) > 70 else ''}\"{RESET}")
                    return steering
            except (EOFError, KeyboardInterrupt):
                pass
        else:
            # Direct steering input
            LIVE_STEERING = user_input
            print(f"{BOLD}\033[92m  ✓ Steering: \"{user_input[:70]}{'...' if len(user_input) > 70 else ''}\"{RESET}")
            return user_input

    except (EOFError, KeyboardInterrupt, OSError):
        # select not available or stdin not a terminal — just continue
        pass

    return LIVE_STEERING


def clear_live_steering():
    """Clear live steering at round end."""
    global LIVE_STEERING
    LIVE_STEERING = ""


def moderator_pause(next_round: int, auto_mod_note: str = "", last_round_results: dict[str, str] | None = None) -> str:
    """Pause between rounds. Auto-continue if no questions, otherwise wait for input."""
    print(f"\n{BOLD}\033[97m  ─── Round {next_round-1} complete ───{RESET}")
    print_cost()

    if auto_mod_note:
        print(f"\n{BOLD}\033[93m  AUTO-MODERATOR:{RESET}")
        try:
            md_text = auto_mod_note.strip().replace("• ", "- ").replace("•", "- ")
            md = Markdown(md_text)
            CONSOLE.print(Panel(md, border_style="yellow", padding=(0, 1), width=min(100, CONSOLE.width - 4)))
        except Exception:
            for line in auto_mod_note.strip().split("\n"):
                print(f"\033[93m  {line}{RESET}")

    # Check if models asked questions for operator
    has_questions = last_round_results and _has_questions_for_operator(last_round_results)

    if has_questions:
        print(f"\n{BOLD}\033[93m  ⚠️  Models have questions for you.{RESET}")
        print(f"{BOLD}  Type response or ENTER to continue to Round {next_round} ({ROUND_NAMES[next_round]}):{RESET}")
        try:
            user_input = input("  > ").strip()
        except (EOFError, KeyboardInterrupt):
            print("\n  Aborted.")
            sys.exit(0)
        return user_input
    else:
        # Auto-continue after brief pause
        print(f"\n{DIM}  → Auto-continuing to Round {next_round} ({ROUND_NAMES[next_round]})...{RESET}")
        return ""


# ─── File saving ─────────────────────────────────────────────

def save_round(round_n: int, results: dict[str, str]):
    ROUNDS_DIR.mkdir(parents=True, exist_ok=True)
    title = ROUND_NAMES[round_n]

    with open(ROUNDS_DIR / f"round_{round_n}.json", "w") as f:
        json.dump({
            "round": round_n, "title": title,
            "topic": SESSION_TOPIC or "(default)",
            "timestamp": datetime.now(timezone.utc).isoformat(),
            "results": results,
        }, f, indent=2, ensure_ascii=False)

    lines = [f"# Round {round_n} — {title}\n", f"*{datetime.now(timezone.utc).isoformat()}*\n"]
    for mn, resp in results.items():
        arch = PERSONAS.get(mn, {}).get("archetype", "")
        codename = ANONYMIZER.get_codename(mn) if ANONYMIZER.master_map else ""
        header = f"## {mn.upper()}" + (f" ({arch})" if arch else "")
        if codename:
            header += f" — was Proposal {codename}"
        # De-anonymize the response text so human reader sees real names
        deanoyed = ANONYMIZER.deanonymize_text(resp) if ANONYMIZER.master_map else resp
        lines.append(f"\n---\n\n{header}\n\n{deanoyed}\n")
    with open(ROUNDS_DIR / f"round_{round_n}.md", "w") as f:
        f.write("\n".join(lines))

    print(f"{DIM}  📁 round_{round_n}.md saved{RESET}")


def save_individual(round_n: int, model_name: str, text: str, reasoning: str = ""):
    """Save model's response. If reasoning provided, save it separately."""
    ROUNDS_DIR.mkdir(parents=True, exist_ok=True)
    with open(ROUNDS_DIR / f"round_{round_n}_{model_name}.txt", "w") as f:
        f.write(text)
    # Save reasoning separately if present
    if reasoning and reasoning.strip():
        with open(ROUNDS_DIR / f"round_{round_n}_{model_name}_reasoning.txt", "w") as f:
            f.write(reasoning)


def save_summary(round_n: int, summary: str):
    ROUNDS_DIR.mkdir(parents=True, exist_ok=True)
    with open(ROUNDS_DIR / f"round_{round_n}_summary.md", "w") as f:
        f.write(f"# Round {round_n} — Summary\n\n{summary}")


def _is_synthesis_garbage(text: str) -> bool:
    """Detect synthesis output that is just tool-call JSON fragments, no real prose."""
    return _is_tool_call_garbage(text)


def save_verdict(r4: dict, r5: dict):
    ROUNDS_DIR.mkdir(parents=True, exist_ok=True)
    topic_label = SESSION_TOPIC[:200] if SESSION_TOPIC else "(default topic)"
    lines = ["# WAR ROOM v6 — FINAL VERDICT\n", f"*{datetime.now(timezone.utc).isoformat()}*\n",
             f"**Topic:** {topic_label}\n"]

    # Include anonymization mapping for reference
    if ANONYMIZER.master_map:
        lines.append(f"\n{ANONYMIZER.get_mapping_text()}\n")

    lines.append("## Synthesized Strategy (Round 4)\n")
    for mn, resp in r4.items():
        # Detect failed/garbage synthesis (tool-call-only output, too short, or explicit failure)
        is_failed = (
            len(resp.strip()) < 500
            or resp.strip().startswith("(Model failed")
            or resp.strip().startswith("(Max tool iterations")
            or _is_synthesis_garbage(resp)
        )
        if is_failed:
            lines.append(f"### {mn.upper()}'s Synthesis\n\n"
                         f"*[{mn.upper()} failed to produce synthesis for this round — "
                         f"see debug logs for details]*\n\n---\n")
        else:
            deanoyed = ANONYMIZER.deanonymize_text(resp) if ANONYMIZER.master_map else resp
            lines.append(f"### {mn.upper()}'s Synthesis\n\n{deanoyed}\n\n---\n")

    lines.append("\n## Final Votes (Round 5) — Confidence Weighted\n")
    weighted_yes = 0.0
    weighted_no = 0.0
    vote_details = []

    for mn, resp in r5.items():
        u = resp.upper()
        # Extract confidence score
        confidence = 50  # default
        conf_match = re.search(r'CONFIDENCE[:\s]*(\d+)\s*/\s*100', u)
        if conf_match:
            confidence = int(conf_match.group(1))

        is_yes = "VOTE: YES" in u or "**YES**" in u or "VOTE:YES" in u
        is_no = "VOTE: NO" in u or "**NO**" in u or "VOTE:NO" in u

        if is_yes:
            weighted_yes += confidence
            vote_details.append(f"- **{mn.upper()}**: YES @ {confidence}/100 (weight: {confidence})")
        elif is_no:
            weighted_no += confidence
            vote_details.append(f"- **{mn.upper()}**: NO @ {confidence}/100 (weight: {confidence})")
        else:
            vote_details.append(f"- **{mn.upper()}**: UNCLEAR (confidence: {confidence}/100)")

        deanoyed = ANONYMIZER.deanonymize_text(resp) if ANONYMIZER.master_map else resp
        lines.append(f"### {mn.upper()}\n\n{deanoyed}\n\n---\n")

    lines.append(f"\n## Weighted Tally")
    lines.append(f"**YES weight: {weighted_yes:.0f}** | **NO weight: {weighted_no:.0f}**")
    total_weight = weighted_yes + weighted_no
    if total_weight > 0:
        pct = weighted_yes / total_weight * 100
        lines.append(f"**Approval: {pct:.1f}%**")
    lines.append("\n### Vote Details:")
    lines.extend(vote_details)
    lines.append(f"\n**Total debate cost: ${cost_tracker.total_cost():.4f}**")

    with open(ROUNDS_DIR / "VERDICT.md", "w") as f:
        f.write("\n".join(lines))
    print(f"\n{BOLD}\033[92m  📋 VERDICT.md saved{RESET}")


def save_cost_report():
    with open(ROUNDS_DIR / "cost_report.md", "w") as f:
        f.write(cost_tracker.generate_report())
    print(f"{DIM}  📁 cost_report.md saved{RESET}")


def save_knowledge_base():
    """Save the shared knowledge base (warroom_search cache) for this session."""
    kb_data = KNOWLEDGE_BASE.to_json()
    if kb_data["briefs"]:  # Only save if there's anything
        with open(ROUNDS_DIR / "knowledge_base.json", "w") as f:
            json.dump(kb_data, f, indent=2)
        print(f"{DIM}  📁 knowledge_base.json saved ({len(kb_data['briefs'])} briefs){RESET}")


def save_anonymization_mapping():
    """Save the codename-to-model mapping for this session."""
    ROUNDS_DIR.mkdir(parents=True, exist_ok=True)
    with open(ROUNDS_DIR / "anonymization_map.md", "w") as f:
        f.write(ANONYMIZER.get_mapping_text())
    with open(ROUNDS_DIR / "anonymization_map.json", "w") as f:
        json.dump({
            "master_map": ANONYMIZER.master_map,
            "reverse_map": ANONYMIZER.reverse_map,
        }, f, indent=2)
    print(f"{DIM}  📁 anonymization_map.md saved{RESET}")


# ─── Progressive Summarization ───────────────────────────────

async def generate_round_summary(round_n: int, results: dict[str, str]) -> str:
    """Generate an argument-threaded summary of a round.

    Uses SUMMARIZER_MODEL (Sonnet 4) for quality — these summaries become
    model-facing context in later rounds, so precision matters.
    """
    all_text = format_proposals(results)
    messages = [
        {"role": "system", "content": SUMMARY_SYSTEM},
        {"role": "user", "content": f"Round {round_n} ({ROUND_NAMES[round_n]}):\n\n{all_text[:MAX_ROUND_SUMMARY_INPUT]}"},
    ]
    print(f"{DIM}  🔍 generating round {round_n} summary (Sonnet)...{RESET}", end="", flush=True)
    summary = await call_model(
        "summarizer", messages, round_n=round_n,
        max_tokens_override=5000, model_id_override=SUMMARIZER_MODEL,
        skip_reasoning=True, enable_tools=False, skip_validation=True,
    )
    print(f"\r{' '*60}\r", end="")
    print(f"{DIM}  📊 Round {round_n} summary: {len(summary)} chars (Sonnet){RESET}")
    save_summary(round_n, summary)
    ROUND_SUMMARIES[round_n] = summary
    return summary


# ─── Smart Auto-Moderator ────────────────────────────────────

async def auto_moderate(round_n: int, results: dict[str, str]) -> str:
    """Analyze a completed round and produce a nudge for the next round."""
    # Anonymize the results for the auto-moderator
    if ANONYMIZER.master_map:
        anon_text, _ = ANONYMIZER.format_anonymous(results, judge_seed=f"automod_{round_n}")
    else:
        anon_text = format_proposals(results)

    messages = [
        {"role": "system", "content": AUTO_MOD_SYSTEM},
        {"role": "user", "content": f"Round {round_n} ({ROUND_NAMES[round_n]}):\n\n{anon_text[:MAX_AUTO_MOD_INPUT]}"},
    ]
    print(f"{DIM}  🤖 auto-moderator analyzing...{RESET}", end="", flush=True)
    note = await call_model(
        "moderator", messages, round_n=round_n,
        max_tokens_override=500, model_id_override=MODERATOR_MODEL,
        skip_reasoning=True, enable_tools=False, skip_validation=True,
    )
    print(f"\r{' '*50}\r", end="")
    return note.strip()


# ─── Core: run one model, save output, show summary ──────────

async def run_one(
    model_name: str, messages: list[dict],
    round_n: int, position: int, total: int,
    enable_tools: bool = True,
) -> str:
    color = MODEL_COLORS.get(model_name, "\033[97m")
    arch = PERSONAS.get(model_name, {}).get("archetype", "")
    label = model_name.upper() + (f" ({arch})" if arch else "")
    print(f"\n{color}  ⏳ {label} thinking...{RESET}", end="", flush=True)

    t0 = time.monotonic()
    response, reasoning = await call_model(
        model_name, messages, round_n,
        enable_tools=enable_tools, return_reasoning=True,
    )
    elapsed = time.monotonic() - t0

    save_individual(round_n, model_name, response, reasoning=reasoning)
    print(f"\r{color}  ✓ {label} done — {len(response):,} chars, {elapsed:.0f}s{RESET}")

    # Per-model summary for CLI
    print(f"{DIM}  🔍 summarizing...{RESET}", end="", flush=True)
    summary = await summarize_with_moderator(
        response, model_name, round_n,
        round_context=ROUND_NAMES[round_n],
        system_prompt=PER_MODEL_SUMMARY_SYSTEM,
    )
    print(f"\r{' '*40}\r", end="")
    print_model_done(model_name, summary, position, total)

    return response


# ─── Round runners ────────────────────────────────────────────

async def run_round_0(mod_note: str = "") -> dict[str, str]:
    """Round 0: RESEARCH — each model researches a specialized angle."""
    print_header(0)
    order = SPEAKING_ORDERS[0]
    results = {}

    for i, name in enumerate(order, 1):
        prompt = get_round_0_prompt(name)
        if mod_note:
            prompt += format_moderator_injection(mod_note)

        messages = [
            {"role": "system", "content": get_system_prompt(name, 0, topic=SESSION_TOPIC)},
            {"role": "user", "content": prompt},
        ]
        results[name] = await run_one(name, messages, 0, i, len(order))

    save_round(0, results)
    DEBATE_HISTORY[0] = results
    return results


def _build_research_dossier(r0: dict[str, str]) -> str:
    """Compile all R0 research into a shared dossier."""
    parts = []
    for name, text in r0.items():
        assignment = RESEARCH_ASSIGNMENTS.get(name, "")
        truncated = text[:MAX_RESEARCH_DOSSIER_CHARS]
        if len(text) > MAX_RESEARCH_DOSSIER_CHARS:
            truncated += "\n... [truncated — see full R0 output]"
        parts.append(f"**{name.upper()} — {assignment}:**\n{truncated}")
    return "\n\n---\n\n".join(parts)


async def run_round_1(r0: dict, mod_note: str = "") -> dict[str, str]:
    """Round 1: PITCH — each model proposes a strategy."""
    print_header(1)
    order = SPEAKING_ORDERS[1]
    results = {}
    dossier = _build_research_dossier(r0)
    clear_live_steering()  # Reset steering at round start

    for i, name in enumerate(order, 1):
        # Check for live steering between models
        if i > 1:
            steering = intra_round_check(1, i - 1, len(order), list(results.keys())[-1])
        else:
            steering = ""

        prior = results if results else None
        prompt = get_round_1_prompt(name, prior_pitches=prior, anon=ANONYMIZER)

        # Inject steering if present (mod_note from round start, or live steering)
        combined_note = mod_note
        if steering:
            combined_note = (combined_note + "\n" if combined_note else "") + steering
        if combined_note:
            prompt += format_moderator_injection(combined_note)

        prior_ctx = "You are the first to speak." if not results else \
            f"{len(results)} proposals have already been made. You must respond to them."

        memory = build_memory_block(name, DEBATE_HISTORY)

        messages = [
            {"role": "system", "content": get_system_prompt(
                name, 1, topic=SESSION_TOPIC,
                prior_context=prior_ctx, research_dossier=dossier,
                memory=memory,
            )},
            {"role": "user", "content": prompt},
        ]
        results[name] = await run_one(name, messages, 1, i, len(order))

    clear_live_steering()
    save_round(1, results)
    DEBATE_HISTORY[1] = results
    return results


async def run_round_2(
    r1: dict, r1_summary: str,
    auto_mod_note: str = "", mod_note: str = "",
) -> dict[str, str]:
    """Round 2: CHALLENGE — models attack proposals."""
    print_header(2)
    order = SPEAKING_ORDERS[2]
    results = {}
    clear_live_steering()

    base_auto_note = auto_mod_note
    if mod_note:
        base_auto_note = (base_auto_note + "\n" if base_auto_note else "") + \
            f"[OPERATOR]: {mod_note}"

    for i, name in enumerate(order, 1):
        # Check for live steering between models
        if i > 1:
            steering = intra_round_check(2, i - 1, len(order), list(results.keys())[-1])
        else:
            steering = ""

        # Combine auto-mod note with live steering
        combined_note = base_auto_note
        if steering:
            combined_note = (combined_note + "\n" if combined_note else "") + \
                f"[LIVE OPERATOR GUIDANCE]: {steering}"

        prior_chall = results if results else None
        prompt = get_round_2_prompt(
            name, r1, round1_summary=r1_summary,
            prior_challenges=prior_chall, auto_mod_note=combined_note,
            anon=ANONYMIZER,
        )

        memory = build_memory_block(name, DEBATE_HISTORY)

        messages = [
            {"role": "system", "content": get_system_prompt(
                name, 2, topic=SESSION_TOPIC, memory=memory,
            )},
            {"role": "user", "content": prompt},
        ]
        results[name] = await run_one(name, messages, 2, i, len(order))

    clear_live_steering()
    save_round(2, results)
    DEBATE_HISTORY[2] = results
    return results


async def run_round_3(
    r1_summary: str, r2_summary: str, r2: dict,
    auto_mod_note: str = "", mod_note: str = "",
) -> dict[str, str]:
    """Round 3: CONVERGENCE — concede/merge/defend/pivot."""
    print_header(3)
    order = SPEAKING_ORDERS[3]
    results = {}
    clear_live_steering()

    base_auto_note = auto_mod_note
    if mod_note:
        base_auto_note = (base_auto_note + "\n" if base_auto_note else "") + \
            f"[OPERATOR]: {mod_note}"

    for i, name in enumerate(order, 1):
        # Check for live steering between models
        if i > 1:
            steering = intra_round_check(3, i - 1, len(order), list(results.keys())[-1])
        else:
            steering = ""

        # Combine auto-mod note with live steering
        combined_note = base_auto_note
        if steering:
            combined_note = (combined_note + "\n" if combined_note else "") + \
                f"[LIVE OPERATOR GUIDANCE]: {steering}"

        prior_conv = results if results else None
        prompt = get_round_3_prompt(
            r1_summary, r2_summary, r2,
            prior_convergence=prior_conv, auto_mod_note=combined_note,
            anon=ANONYMIZER, judge_model=name,
        )

        memory = build_memory_block(name, DEBATE_HISTORY)

        messages = [
            {"role": "system", "content": get_system_prompt(
                name, 3, topic=SESSION_TOPIC, memory=memory,
            )},
            {"role": "user", "content": prompt},
        ]
        results[name] = await run_one(name, messages, 3, i, len(order))

    clear_live_steering()
    save_round(3, results)
    DEBATE_HISTORY[3] = results
    return results


async def run_round_4(
    r1_summary: str, r2_summary: str, r3: dict,
    auto_mod_note: str = "", mod_note: str = "",
) -> dict[str, str]:
    """Round 4: SYNTHESIS — two synthesizers produce one plan."""
    print_header(4)
    order = SPEAKING_ORDERS[4]
    results = {}

    # Build argument threads from all summaries
    threads = "\n\n".join(
        f"### Round {rn} threads:\n{s}"
        for rn, s in sorted(ROUND_SUMMARIES.items())
    )

    combined_auto_note = auto_mod_note
    if mod_note:
        combined_auto_note = (combined_auto_note + "\n" if combined_auto_note else "") + \
            f"[OPERATOR]: {mod_note}"

    for i, name in enumerate(order, 1):
        other = [s for s in SYNTHESIZERS if s != name][0]
        prompt = get_round_4_prompt(
            r1_summary, r2_summary, r3,
            round3_summary=ROUND_SUMMARIES.get(3, ""),
            argument_threads=threads, auto_mod_note=combined_auto_note,
            anon=ANONYMIZER, judge_model=name,
        )

        # Second synthesizer sees the first
        if results:
            first_name = list(results.keys())[0]
            prompt += f"\n\n[THE OTHER SYNTHESIZER'S PLAN]:\n"
            prompt += list(results.values())[0]

        messages = [
            {"role": "system", "content": get_system_prompt(
                name, 4, topic=SESSION_TOPIC, other_synthesizer=other,
            )},
            {"role": "user", "content": prompt},
        ]
        # R4 Synthesis: disable tools — synthesizers work from existing debate, not new research
        results[name] = await run_one(name, messages, 4, i, len(order), enable_tools=False)

    save_round(4, results)
    DEBATE_HISTORY[4] = results
    return results


def _validate_vote_json(vote_json: dict) -> tuple[bool, str]:
    """Validate JSON vote against schema. Returns (is_valid, error_message)."""
    required = ["vote", "confidence", "reasoning", "top_concern", "roi_range", "message_to_operator"]
    for field in required:
        if field not in vote_json:
            return False, f"Missing required field: {field}"
    if vote_json.get("vote") not in ["YES", "NO"]:
        return False, f"Invalid vote value: {vote_json.get('vote')} (must be YES or NO)"
    conf = vote_json.get("confidence")
    if not isinstance(conf, int) or conf < 0 or conf > 100:
        return False, f"Invalid confidence: {conf} (must be int 0-100)"
    return True, ""


def _format_json_vote(vote_json: dict) -> str:
    """Convert structured JSON vote into human-readable markdown text."""
    return (
        f"### VOTE: {vote_json.get('vote', 'UNCLEAR')}\n"
        f"{vote_json.get('reasoning', '')}\n\n"
        f"### SINGLE MOST IMPORTANT CONCERN OR IMPROVEMENT\n"
        f"{vote_json.get('top_concern', '')}\n\n"
        f"### CONFIDENCE: {vote_json.get('confidence', 50)}/100\n\n"
        f"### EXPECTED 3-MONTH ROI RANGE\n"
        f"{vote_json.get('roi_range', 'N/A')}\n\n"
        f"### MESSAGE TO THE OPERATOR\n"
        f"{vote_json.get('message_to_operator', '')}"
    )


async def run_round_5(
    r4: dict, mod_note: str = "",
) -> dict[str, str]:
    """Round 5: FINAL VOTE — confidence-weighted with structured JSON output."""
    print_header(5)
    order = SPEAKING_ORDERS[5]
    results = {}

    # Synthesis text — not anonymized (synthesizers are known, strategy is unified)
    synthesis = ""
    for mn, text in r4.items():
        synthesis += f"\n### Synthesis Plan:\n{text}\n\n---\n"

    json_format = {"type": "json_schema", "json_schema": VOTE_SCHEMA}

    for i, name in enumerate(order, 1):
        prior_v = results if results else None
        prompt = get_round_5_prompt(
            synthesis, prior_votes=prior_v,
            anon=ANONYMIZER, judge_model=name,
        )
        if mod_note:
            prompt += format_moderator_injection(mod_note)

        color = MODEL_COLORS.get(name, "\033[97m")
        arch = PERSONAS.get(name, {}).get("archetype", "")
        label = name.upper() + (f" ({arch})" if arch else "")
        print(f"\n{color}  ⏳ {label} voting...{RESET}", end="", flush=True)

        t0 = time.monotonic()
        messages = [
            {"role": "system", "content": get_system_prompt(name, 5, topic=SESSION_TOPIC)},
            {"role": "user", "content": prompt},
        ]

        # Try structured JSON first
        raw = await call_model(
            name, messages, round_n=5, enable_tools=False,
            response_format=json_format,
        )
        elapsed = time.monotonic() - t0

        # Parse JSON response, validate, and convert to readable text
        try:
            vote_data = json.loads(raw)
            is_valid, err = _validate_vote_json(vote_data)
            if is_valid:
                response = _format_json_vote(vote_data)
                print(f"\r{color}  ✓ {label} voted {vote_data.get('vote', '?')} "
                      f"@ {vote_data.get('confidence', '?')}/100 — {elapsed:.0f}s{RESET}")
            else:
                # JSON parsed but failed validation — use raw with warning
                response = raw
                print(f"\r{color}  ⚠ {label} invalid JSON ({err}) — {len(response):,} chars, {elapsed:.0f}s{RESET}")
        except (json.JSONDecodeError, TypeError):
            # Fallback: model returned text despite json_schema request
            response = raw
            print(f"\r{color}  ✓ {label} voted (text) — {len(response):,} chars, {elapsed:.0f}s{RESET}")

        save_individual(5, name, response)

        # Per-model summary for CLI
        print(f"{DIM}  🔍 summarizing...{RESET}", end="", flush=True)
        summary = await summarize_with_moderator(
            response, name, round_n=5,
            round_context=ROUND_NAMES[5],
            system_prompt=PER_MODEL_SUMMARY_SYSTEM,
        )
        print(f"\r{' '*40}\r", end="")
        print_model_done(name, summary, i, len(order))

        results[name] = response

    save_round(5, results)
    DEBATE_HISTORY[5] = results
    return results


# ─── Partial Round Runners (for resume) ──────────────────────

async def run_round_0_partial(existing: dict[str, str], missing: list[str]) -> dict[str, str]:
    """Resume Round 0 with only missing models."""
    print_header(0)
    print(f"{DIM}  (resuming — {len(existing)} done, {len(missing)} remaining){RESET}")

    order = SPEAKING_ORDERS[0]
    results = dict(existing)  # Start with what we have

    remaining = [m for m in order if m in missing]
    for i, name in enumerate(remaining, len(existing) + 1):
        prompt = get_round_0_prompt(name)
        messages = [
            {"role": "system", "content": get_system_prompt(name, 0, topic=SESSION_TOPIC)},
            {"role": "user", "content": prompt},
        ]
        results[name] = await run_one(name, messages, 0, i, len(order))

    save_round(0, results)
    DEBATE_HISTORY[0] = results
    return results


async def run_round_1_partial(
    r0: dict, existing: dict[str, str], missing: list[str], mod_note: str = ""
) -> dict[str, str]:
    """Resume Round 1 with only missing models."""
    print_header(1)
    print(f"{DIM}  (resuming — {len(existing)} done, {len(missing)} remaining){RESET}")

    order = SPEAKING_ORDERS[1]
    results = dict(existing)
    dossier = _build_research_dossier(r0)

    remaining = [m for m in order if m in missing]
    for i, name in enumerate(remaining, len(existing) + 1):
        prior = results if results else None
        prompt = get_round_1_prompt(name, prior_pitches=prior, anon=ANONYMIZER)
        if mod_note:
            prompt += format_moderator_injection(mod_note)

        prior_ctx = "You are the first to speak." if not results else \
            f"{len(results)} proposals have already been made. You must respond to them."

        memory = build_memory_block(name, DEBATE_HISTORY)

        messages = [
            {"role": "system", "content": get_system_prompt(
                name, 1, topic=SESSION_TOPIC,
                prior_context=prior_ctx, research_dossier=dossier,
                memory=memory,
            )},
            {"role": "user", "content": prompt},
        ]
        results[name] = await run_one(name, messages, 1, i, len(order))

    save_round(1, results)
    DEBATE_HISTORY[1] = results
    return results


async def run_round_2_partial(
    r1: dict, r1_summary: str, existing: dict[str, str], missing: list[str],
    auto_mod_note: str = "", mod_note: str = "",
) -> dict[str, str]:
    """Resume Round 2 with only missing models."""
    print_header(2)
    print(f"{DIM}  (resuming — {len(existing)} done, {len(missing)} remaining){RESET}")

    order = SPEAKING_ORDERS[2]
    results = dict(existing)

    combined_auto_note = auto_mod_note
    if mod_note:
        combined_auto_note = (combined_auto_note + "\n" if combined_auto_note else "") + \
            f"[OPERATOR]: {mod_note}"

    remaining = [m for m in order if m in missing]
    for i, name in enumerate(remaining, len(existing) + 1):
        prior_chall = results if results else None
        prompt = get_round_2_prompt(
            name, r1, round1_summary=r1_summary,
            prior_challenges=prior_chall, auto_mod_note=combined_auto_note,
            anon=ANONYMIZER,
        )

        memory = build_memory_block(name, DEBATE_HISTORY)

        messages = [
            {"role": "system", "content": get_system_prompt(
                name, 2, topic=SESSION_TOPIC, memory=memory,
            )},
            {"role": "user", "content": prompt},
        ]
        results[name] = await run_one(name, messages, 2, i, len(order))

    save_round(2, results)
    DEBATE_HISTORY[2] = results
    return results


async def run_round_3_partial(
    r1_summary: str, r2_summary: str, r2: dict,
    existing: dict[str, str], missing: list[str],
    auto_mod_note: str = "", mod_note: str = "",
) -> dict[str, str]:
    """Resume Round 3 with only missing models."""
    print_header(3)
    print(f"{DIM}  (resuming — {len(existing)} done, {len(missing)} remaining){RESET}")

    order = SPEAKING_ORDERS[3]
    results = dict(existing)

    combined_auto_note = auto_mod_note
    if mod_note:
        combined_auto_note = (combined_auto_note + "\n" if combined_auto_note else "") + \
            f"[OPERATOR]: {mod_note}"

    remaining = [m for m in order if m in missing]
    for i, name in enumerate(remaining, len(existing) + 1):
        prior_conv = results if results else None
        prompt = get_round_3_prompt(
            r1_summary, r2_summary, r2,
            prior_convergence=prior_conv, auto_mod_note=combined_auto_note,
            anon=ANONYMIZER, judge_model=name,
        )

        memory = build_memory_block(name, DEBATE_HISTORY)

        messages = [
            {"role": "system", "content": get_system_prompt(
                name, 3, topic=SESSION_TOPIC, memory=memory,
            )},
            {"role": "user", "content": prompt},
        ]
        results[name] = await run_one(name, messages, 3, i, len(order))

    save_round(3, results)
    DEBATE_HISTORY[3] = results
    return results


async def run_round_4_partial(
    r1_summary: str, r2_summary: str, r3: dict,
    existing: dict[str, str], missing: list[str],
    auto_mod_note: str = "", mod_note: str = "",
) -> dict[str, str]:
    """Resume Round 4 with only missing synthesizers."""
    print_header(4)
    print(f"{DIM}  (resuming — {len(existing)} done, {len(missing)} remaining){RESET}")

    order = SPEAKING_ORDERS[4]
    results = dict(existing)

    threads = "\n\n".join(
        f"### Round {rn} threads:\n{s}"
        for rn, s in sorted(ROUND_SUMMARIES.items())
    )

    combined_auto_note = auto_mod_note
    if mod_note:
        combined_auto_note = (combined_auto_note + "\n" if combined_auto_note else "") + \
            f"[OPERATOR]: {mod_note}"

    remaining = [m for m in order if m in missing]
    for i, name in enumerate(remaining, len(existing) + 1):
        other = [s for s in SYNTHESIZERS if s != name][0]
        prompt = get_round_4_prompt(
            r1_summary, r2_summary, r3,
            round3_summary=ROUND_SUMMARIES.get(3, ""),
            argument_threads=threads, auto_mod_note=combined_auto_note,
            anon=ANONYMIZER, judge_model=name,
        )

        if results:
            first_name = list(results.keys())[0]
            prompt += f"\n\n[THE OTHER SYNTHESIZER'S PLAN]:\n"
            prompt += list(results.values())[0]

        messages = [
            {"role": "system", "content": get_system_prompt(
                name, 4, topic=SESSION_TOPIC, other_synthesizer=other,
            )},
            {"role": "user", "content": prompt},
        ]
        results[name] = await run_one(name, messages, 4, i, len(order))

    save_round(4, results)
    DEBATE_HISTORY[4] = results
    return results


# ─── Topic Discovery & Startup ───────────────────────────────

def _parse_cli_topic() -> str | None:
    for i, arg in enumerate(sys.argv[1:], 1):
        if arg == "--topic" and i < len(sys.argv) - 1:
            return sys.argv[i + 1]
        if arg.startswith("--topic="):
            return arg.split("=", 1)[1]
    non_flag_args = [a for a in sys.argv[1:] if not a.startswith("--")]
    if non_flag_args:
        return " ".join(non_flag_args)
    return None


def _has_skip_discovery() -> bool:
    return "--no-discovery" in sys.argv


def _get_topic_file() -> str | None:
    """Get --topic-file argument if provided."""
    for i, arg in enumerate(sys.argv[1:], 1):
        if arg == "--topic-file" and i < len(sys.argv) - 1:
            return sys.argv[i + 1]
        if arg.startswith("--topic-file="):
            return arg.split("=", 1)[1]
    return None


def _get_resume_session() -> str | None:
    """Get --resume argument if provided. Can be session ID or 'latest'."""
    for i, arg in enumerate(sys.argv[1:], 1):
        if arg == "--resume" and i < len(sys.argv) - 1:
            return sys.argv[i + 1]
        if arg.startswith("--resume="):
            return arg.split("=", 1)[1]
    return None


def _get_streaming_mode() -> tuple[bool, bool]:
    """Check for --stream flag. Returns (stream_reasoning, stream_content).

    --stream or --stream=reasoning  → stream reasoning tokens only
    --stream=all                    → stream both reasoning and content
    --stream=content                → stream content only
    """
    for arg in sys.argv[1:]:
        if arg == "--stream" or arg == "--stream=reasoning":
            return (True, False)
        if arg == "--stream=all":
            return (True, True)
        if arg == "--stream=content":
            return (False, True)
    return (False, False)


def _detect_resume_point(session_dir: Path) -> tuple[int, list[str]]:
    """Detect where a session failed and what's missing.

    Returns: (round_to_resume, missing_models)
    """
    # Check each round in order
    for round_n in range(6):
        expected_models = SPEAKING_ORDERS[round_n]

        # Check if round JSON exists (means round completed)
        round_json = session_dir / f"round_{round_n}.json"
        if round_json.exists():
            continue

        # Round didn't complete - check which models finished
        completed = []
        for model in expected_models:
            model_file = session_dir / f"round_{round_n}_{model}.txt"
            if model_file.exists():
                completed.append(model)

        missing = [m for m in expected_models if m not in completed]
        if missing:
            return round_n, missing

        # All models done but no round JSON - need to generate summary
        return round_n, []

    # All rounds complete
    return -1, []


def _load_session_state(session_dir: Path) -> dict:
    """Load saved session state from files."""
    state = {
        "topic": None,
        "anonymizer_map": {},
        "history": {},  # {round_n: {model: response}}
        "summaries": {},  # {round_n: summary}
    }

    # Load topic
    topic_file = session_dir / "topic.txt"
    if topic_file.exists():
        state["topic"] = topic_file.read_text().strip()

    # Load anonymization mapping
    anon_file = session_dir / "anonymization_map.json"
    if anon_file.exists():
        with open(anon_file) as f:
            state["anonymizer_map"] = json.load(f)

    # Load completed rounds
    for round_n in range(6):
        round_json = session_dir / f"round_{round_n}.json"
        loaded_from_json = False

        if round_json.exists() and round_json.stat().st_size > 0:
            try:
                with open(round_json) as f:
                    data = json.load(f)
                    state["history"][round_n] = data.get("results", {})
                    loaded_from_json = True
            except json.JSONDecodeError:
                # Corrupted JSON, fall back to individual files
                pass

        if not loaded_from_json:
            # Load individual model files
            state["history"][round_n] = {}
            for model in SPEAKING_ORDERS[round_n]:
                model_file = session_dir / f"round_{round_n}_{model}.txt"
                if model_file.exists() and model_file.stat().st_size > 0:
                    state["history"][round_n][model] = model_file.read_text()

        # Load summary if exists
        summary_file = session_dir / f"round_{round_n}_summary.md"
        if summary_file.exists():
            text = summary_file.read_text()
            # Strip header if present
            if text.startswith("# Round"):
                text = "\n".join(text.split("\n")[2:])
            state["summaries"][round_n] = text.strip()

    return state


def _extract_setup_block(text: str) -> str | None:
    marker = "```SETUP_BLOCK"
    if marker in text:
        start = text.index(marker) + len(marker)
        end = text.find("```", start)
        if end != -1:
            return text[start:end].strip()
    if "SETUP_BLOCK" in text and "DEBATE TOPIC" in text:
        for marker_alt in ["```SETUP_BLOCK\n", "```\nDEBATE TOPIC", "DEBATE TOPIC / MISSION:"]:
            if marker_alt in text:
                idx = text.index(marker_alt)
                if marker_alt.startswith("```"):
                    idx += len(marker_alt)
                block = text[idx:]
                end = block.find("```")
                if end != -1:
                    block = block[:end]
                return block.strip()
    return None


async def run_discovery(seed_topic: str | None = None) -> str:
    global SESSION_TOPIC
    OPUS_COLOR = MODEL_COLORS.get("opus", "\033[95m")

    print(f"\n{BOLD}\033[97m{'═'*55}")
    print(f"  BRIEFING — Opus Moderator")
    print(f"  Opus will interview you to build the debate brief.")
    print(f"  Type your answers. Opus decides when it's enough.")
    print(f"{'═'*55}{RESET}\n")

    if seed_topic:
        user_input = seed_topic
        print(f"{BOLD}  Mission (from CLI):{RESET}")
        print(f"  > {user_input}")
    else:
        print(f"{BOLD}  What's the mission? Tell Opus what you want to debate:{RESET}")
        try:
            user_input = input("  > ").strip()
        except (EOFError, KeyboardInterrupt):
            print("\n  Aborted.")
            sys.exit(0)
        if not user_input:
            user_input = "I want to find the best autonomous online business I can run on my server."

    system_msg = DISCOVERY_SYSTEM.format(infra=INFRA_BLOCK)
    messages = [
        {"role": "system", "content": system_msg},
        {"role": "user", "content": DISCOVERY_FIRST_MESSAGE.format(user_input=user_input)},
    ]

    max_turns = 10
    for turn in range(max_turns):
        print(f"\n{OPUS_COLOR}  ⏳ Opus thinking...{RESET}", end="", flush=True)
        response = await call_model(
            "opus", messages, round_n=0,
            max_tokens_override=2000, enable_tools=False,
        )
        print(f"\r{' '*40}\r", end="")

        setup_block = _extract_setup_block(response)

        if setup_block:
            marker_pos = response.find("```SETUP_BLOCK")
            if marker_pos == -1:
                marker_pos = response.find("DEBATE TOPIC")
            if marker_pos > 0:
                preamble = response[:marker_pos].strip()
                if preamble:
                    for line in preamble.split("\n"):
                        print(f"{OPUS_COLOR}  {line}{RESET}")

            print(f"\n{BOLD}\033[97m{'─'*55}")
            print(f"  PROPOSED DEBATE BRIEF:")
            print(f"{'─'*55}{RESET}")
            for line in setup_block.split("\n"):
                print(f"  {line}")
            print(f"{BOLD}\033[97m{'─'*55}{RESET}")

            print(f"\n{BOLD}  Launch debate with this brief?{RESET}")
            print(f"{DIM}  ENTER to confirm, or type changes:{RESET}")
            try:
                confirm = input("  > ").strip()
            except (EOFError, KeyboardInterrupt):
                print("\n  Aborted.")
                sys.exit(0)

            if not confirm:
                SESSION_TOPIC = setup_block
                messages.append({"role": "assistant", "content": response})
                _save_discovery_log(messages)
                return setup_block
            else:
                messages.append({"role": "assistant", "content": response})
                messages.append({"role": "user", "content": (
                    f"The operator wants changes to the brief: {confirm}\n\n"
                    "Revise the SETUP_BLOCK and output it again in the same format."
                )})
                continue
        else:
            # Render Opus response as markdown
            try:
                md = Markdown(response)
                CONSOLE.print(Panel(md, border_style="magenta", title="[bold]OPUS[/bold]", padding=(0, 1), width=min(100, CONSOLE.width - 4)))
            except Exception:
                for line in response.split("\n"):
                    print(f"{OPUS_COLOR}  {line}{RESET}")
            messages.append({"role": "assistant", "content": response})

            print(f"\n{BOLD}  Your answer:{RESET}")
            try:
                user_reply = input("  > ").strip()
            except (EOFError, KeyboardInterrupt):
                print("\n  Aborted.")
                sys.exit(0)
            if not user_reply:
                user_reply = "That's all I have. Wrap up the brief with what you know."
            messages.append({"role": "user", "content": user_reply})

    messages.append({"role": "user", "content": "Produce the final SETUP_BLOCK now."})
    print(f"\n{OPUS_COLOR}  ⏳ Opus finalizing...{RESET}", end="", flush=True)
    response = await call_model("opus", messages, round_n=0, max_tokens_override=2000, enable_tools=False)
    print(f"\r{' '*40}\r", end="")

    setup_block = _extract_setup_block(response)
    if setup_block:
        SESSION_TOPIC = setup_block
        print(f"\n{BOLD}\033[97m{'─'*55}")
        print(f"  FINAL DEBATE BRIEF:")
        print(f"{'─'*55}{RESET}")
        for line in setup_block.split("\n"):
            print(f"  {line}")
        print(f"{BOLD}\033[97m{'─'*55}{RESET}")
        _save_discovery_log(messages)
        return setup_block

    SESSION_TOPIC = response.strip()
    _save_discovery_log(messages)
    return SESSION_TOPIC


def _save_discovery_log(messages: list[dict]):
    ROUNDS_DIR.mkdir(parents=True, exist_ok=True)
    with open(ROUNDS_DIR / "discovery.json", "w") as f:
        json.dump(messages, f, indent=2, ensure_ascii=False)
    lines = ["# War Room — Discovery Interview\n"]
    for msg in messages:
        role = msg["role"].upper()
        if role == "SYSTEM":
            continue
        label = "OPUS" if role == "ASSISTANT" else "OPERATOR"
        lines.append(f"\n### {label}\n\n{msg['content']}\n")
    with open(ROUNDS_DIR / "discovery.md", "w") as f:
        f.write("\n".join(lines))
    print(f"{DIM}  📁 discovery.md saved{RESET}")


def save_topic_file():
    ROUNDS_DIR.mkdir(parents=True, exist_ok=True)
    with open(ROUNDS_DIR / "topic.txt", "w") as f:
        if SESSION_TOPIC:
            f.write(SESSION_TOPIC)
        else:
            f.write("(default) " + DEFAULT_TOPIC)


# ─── Main ─────────────────────────────────────────────────────

async def main():
    global SESSION_TOPIC, SESSION_ID, ROUNDS_DIR
    banner()

    from models import API_KEY, set_streaming
    if not API_KEY:
        print(f"  {BOLD}\033[91m✗ OPENROUTER_API_KEY not set.{RESET}")
        sys.exit(1)

    # Reset cost tracker for clean session state
    cost_tracker.reset()

    # Check for streaming mode
    stream_reasoning, stream_content = _get_streaming_mode()
    if stream_reasoning or stream_content:
        set_streaming(reasoning=stream_reasoning, content=stream_content)
        stream_mode = "reasoning+content" if (stream_reasoning and stream_content) else \
                      "reasoning" if stream_reasoning else "content"
        print(f"{DIM}  Streaming: {stream_mode}{RESET}")

    # Check for resume mode
    resume_session = _get_resume_session()
    if resume_session:
        await main_resume(resume_session)
        return

    print(f"{DIM}  Key: {API_KEY[:8]}...{API_KEY[-4:]}{RESET}")
    print(f"{DIM}  Models: {', '.join(MODELS.keys())}{RESET}")
    print(f"{DIM}  Moderator: Gemini 3 Flash{RESET}")
    print(f"{DIM}  Session: {SESSION_ID}{RESET}")
    print(f"{DIM}  Output: {ROUNDS_DIR}{RESET}")
    print(f"{DIM}  Reasoning: MEDIUM (deepseek, opus) / HIGH (others){RESET}")
    print(f"{DIM}  Tools: warroom_search, calculate, warroom_recall{RESET}")
    print(f"{DIM}  Devil's Advocate: DeepSeek{RESET}")
    ROUNDS_DIR.mkdir(parents=True, exist_ok=True)
    set_debug_dir(ROUNDS_DIR)
    set_debate_history(DEBATE_HISTORY)

    # ── Topic Discovery ──
    cli_topic = _parse_cli_topic()
    skip_discovery = _has_skip_discovery()
    topic_file = _get_topic_file()

    if topic_file:
        # Load full topic from file — skip interview entirely
        topic_path = Path(topic_file)
        if not topic_path.exists():
            print(f"  {BOLD}\033[91m✗ Topic file not found: {topic_file}{RESET}")
            sys.exit(1)
        SESSION_TOPIC = topic_path.read_text().strip()
        print(f"\n{BOLD}  📄 Topic loaded from: {topic_file}{RESET}")
        print(f"{DIM}  {SESSION_TOPIC[:100]}{'...' if len(SESSION_TOPIC) > 100 else ''}{RESET}")
    elif cli_topic and skip_discovery:
        SESSION_TOPIC = cli_topic
        print(f"\n{BOLD}  Topic (no discovery): {cli_topic[:80]}{'...' if len(cli_topic) > 80 else ''}{RESET}")
    elif cli_topic:
        SESSION_TOPIC = await run_discovery(seed_topic=cli_topic)
    else:
        SESSION_TOPIC = await run_discovery()

    save_topic_file()

    # Initialize anonymization — assign codenames to all models
    ANONYMIZER.assign(ALL_MODEL_NAMES)
    save_anonymization_mapping()
    print(f"\n{BOLD}  📋 Brief locked. Starting debate.{RESET}")
    print(f"{DIM}  🎭 Anonymization: {', '.join(f'{r}={c}' for r, c in ANONYMIZER.master_map.items())}{RESET}")
    print_cost()

    # Symlink "latest"
    latest_link = BASE_DIR / "latest"
    latest_link.unlink(missing_ok=True)
    latest_link.symlink_to(ROUNDS_DIR.name)

    ok = await smoke_test()
    if not ok:
        print(f"  {BOLD}\033[91m✗ Smoke test failed.{RESET}")
        sys.exit(1)

    # ── Round 0: Research ──
    r0 = await run_round_0()
    r0_summary = await generate_round_summary(0, r0)
    auto_note_0 = await auto_moderate(0, r0)
    mod0 = moderator_pause(1, auto_note_0, r0)

    # ── Round 1: Pitch ──
    r1 = await run_round_1(r0, mod_note=mod0)
    r1_summary = await generate_round_summary(1, r1)
    auto_note_1 = await auto_moderate(1, r1)
    mod1 = moderator_pause(2, auto_note_1, r1)

    # ── Round 2: Challenge ──
    r2 = await run_round_2(r1, r1_summary, auto_mod_note=auto_note_1, mod_note=mod1)
    r2_summary = await generate_round_summary(2, r2)
    auto_note_2 = await auto_moderate(2, r2)
    mod2 = moderator_pause(3, auto_note_2, r2)

    # ── Round 3: Convergence ──
    r3 = await run_round_3(r1_summary, r2_summary, r2, auto_mod_note=auto_note_2, mod_note=mod2)
    r3_summary = await generate_round_summary(3, r3)
    auto_note_3 = await auto_moderate(3, r3)
    mod3 = moderator_pause(4, auto_note_3, r3)

    # ── Round 4: Synthesis ──
    r4 = await run_round_4(r1_summary, r2_summary, r3, auto_mod_note=auto_note_3, mod_note=mod3)
    auto_note_4 = await auto_moderate(4, r4)
    mod4 = moderator_pause(5, auto_note_4, r4)

    # ── Round 5: Final Vote ──
    r5 = await run_round_5(r4, mod_note=mod4)

    # ── Finalize ──
    save_verdict(r4, r5)
    save_cost_report()
    save_knowledge_base()

    print(f"\n{BOLD}\033[97m{'═'*55}")
    print(f"  WAR ROOM v6 COMPLETE — session {SESSION_ID}")
    print(f"{'═'*55}{RESET}")
    print(f"  📋 {ROUNDS_DIR / 'VERDICT.md'}")
    print(f"  💰 {ROUNDS_DIR / 'cost_report.md'}")
    print(f"  Total: ${cost_tracker.total_cost():.4f}")
    print()


async def main_resume(session_id: str):
    """Resume a failed session from where it left off."""
    global SESSION_TOPIC, SESSION_ID, ROUNDS_DIR, DEBATE_HISTORY, ROUND_SUMMARIES

    from models import set_streaming

    # Check for streaming mode (applies to resume too)
    stream_reasoning, stream_content = _get_streaming_mode()
    if stream_reasoning or stream_content:
        set_streaming(reasoning=stream_reasoning, content=stream_content)
        stream_mode = "reasoning+content" if (stream_reasoning and stream_content) else \
                      "reasoning" if stream_reasoning else "content"
        print(f"{DIM}  Streaming: {stream_mode}{RESET}")

    # Resolve session directory
    if session_id == "latest":
        latest_link = BASE_DIR / "latest"
        if not latest_link.exists():
            print(f"  {BOLD}\033[91m✗ No 'latest' session found.{RESET}")
            sys.exit(1)
        session_dir = latest_link.resolve()
        session_id = session_dir.name
    else:
        session_dir = BASE_DIR / session_id

    if not session_dir.exists():
        print(f"  {BOLD}\033[91m✗ Session not found: {session_id}{RESET}")
        sys.exit(1)

    # Detect resume point
    resume_round, missing_models = _detect_resume_point(session_dir)

    if resume_round == -1:
        print(f"  {BOLD}\033[92m✓ Session {session_id} is already complete.{RESET}")
        return

    # Load session state
    state = _load_session_state(session_dir)
    SESSION_TOPIC = state["topic"]
    SESSION_ID = session_id
    ROUNDS_DIR = session_dir
    set_debug_dir(ROUNDS_DIR)
    DEBATE_HISTORY = state["history"]
    set_debate_history(DEBATE_HISTORY)
    ROUND_SUMMARIES = state["summaries"]

    # Restore anonymizer
    if state["anonymizer_map"]:
        anon_data = state["anonymizer_map"]
        # Handle both formats: {master_map: {...}, reverse_map: {...}} or flat {model: codename}
        if "master_map" in anon_data:
            ANONYMIZER.master_map = anon_data["master_map"]
            ANONYMIZER.reverse_map = anon_data.get("reverse_map", {v: k for k, v in anon_data["master_map"].items()})
        else:
            ANONYMIZER.master_map = anon_data
            ANONYMIZER.reverse_map = {v: k for k, v in anon_data.items()}
    else:
        ANONYMIZER.assign(ALL_MODEL_NAMES)

    print(f"\n{BOLD}\033[93m  ═══ RESUMING SESSION {session_id} ═══{RESET}")
    print(f"{DIM}  Topic: {SESSION_TOPIC[:80] if SESSION_TOPIC else '(none)'}...{RESET}")
    print(f"{DIM}  Resume point: Round {resume_round} ({ROUND_NAMES[resume_round]}){RESET}")
    if missing_models:
        print(f"{DIM}  Missing models: {', '.join(missing_models)}{RESET}")
    else:
        print(f"{DIM}  Need to: generate summary & continue{RESET}")
    print(f"{DIM}  🎭 Anonymization: {', '.join(f'{r}={c}' for r, c in ANONYMIZER.master_map.items())}{RESET}")
    print()

    # Run from resume point
    await run_from_round(resume_round, missing_models)


async def run_from_round(start_round: int, missing_models: list[str]):
    """Run the debate from a specific round, optionally completing missing models first."""
    # Get any existing data for the current round
    r0 = DEBATE_HISTORY.get(0, {})
    r1 = DEBATE_HISTORY.get(1, {})
    r2 = DEBATE_HISTORY.get(2, {})
    r3 = DEBATE_HISTORY.get(3, {})
    r4 = DEBATE_HISTORY.get(4, {})

    r0_summary = ROUND_SUMMARIES.get(0, "")
    r1_summary = ROUND_SUMMARIES.get(1, "")
    r2_summary = ROUND_SUMMARIES.get(2, "")
    r3_summary = ROUND_SUMMARIES.get(3, "")

    # ── Complete current round if needed ──
    if start_round == 0:
        if missing_models:
            r0 = await run_round_0_partial(r0, missing_models)
        if not r0_summary:
            r0_summary = await generate_round_summary(0, r0)
        auto_note_0 = await auto_moderate(0, r0)
        mod0 = moderator_pause(1, auto_note_0, r0)
        start_round = 1
        missing_models = SPEAKING_ORDERS[1]  # Full round
    else:
        mod0 = ""
        auto_note_0 = ""

    if start_round == 1:
        if missing_models:
            r1 = await run_round_1_partial(r0, r1, missing_models)
        if not r1_summary:
            r1_summary = await generate_round_summary(1, r1)
        auto_note_1 = await auto_moderate(1, r1)
        mod1 = moderator_pause(2, auto_note_1, r1)
        start_round = 2
        missing_models = SPEAKING_ORDERS[2]
    else:
        mod1 = ""
        auto_note_1 = ""

    if start_round == 2:
        if missing_models:
            r2 = await run_round_2_partial(r1, r1_summary, r2, missing_models, auto_mod_note=auto_note_1)
        if not r2_summary:
            r2_summary = await generate_round_summary(2, r2)
        auto_note_2 = await auto_moderate(2, r2)
        mod2 = moderator_pause(3, auto_note_2, r2)
        start_round = 3
        missing_models = SPEAKING_ORDERS[3]
    else:
        mod2 = ""
        auto_note_2 = ""

    if start_round == 3:
        if missing_models:
            r3 = await run_round_3_partial(r1_summary, r2_summary, r2, r3, missing_models, auto_mod_note=auto_note_2)
        if not r3_summary:
            r3_summary = await generate_round_summary(3, r3)
        auto_note_3 = await auto_moderate(3, r3)
        mod3 = moderator_pause(4, auto_note_3, r3)
        start_round = 4
        missing_models = SPEAKING_ORDERS[4]
    else:
        mod3 = ""
        auto_note_3 = ""

    if start_round == 4:
        if missing_models:
            r4 = await run_round_4_partial(r1_summary, r2_summary, r3, r4, missing_models, auto_mod_note=auto_note_3)
        auto_note_4 = await auto_moderate(4, r4)
        mod4 = moderator_pause(5, auto_note_4, r4)
        start_round = 5
        missing_models = SPEAKING_ORDERS[5]
    else:
        mod4 = ""
        auto_note_4 = ""

    if start_round == 5:
        r5 = await run_round_5(r4, mod_note=mod4)
    else:
        r5 = DEBATE_HISTORY.get(5, {})

    # ── Finalize ──
    save_verdict(r4, r5)
    save_cost_report()
    save_knowledge_base()

    print(f"\n{BOLD}\033[97m{'═'*55}")
    print(f"  WAR ROOM v6 COMPLETE — session {SESSION_ID} (resumed)")
    print(f"{'═'*55}{RESET}")
    print(f"  📋 {ROUNDS_DIR / 'VERDICT.md'}")
    print(f"  💰 {ROUNDS_DIR / 'cost_report.md'}")
    print(f"  Total: ${cost_tracker.total_cost():.4f}")
    print()


if __name__ == "__main__":
    asyncio.run(main())
