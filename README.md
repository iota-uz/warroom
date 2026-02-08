# War Room v6

Automated multi-LLM strategy debate system. 6 frontier models argue through 6 structured rounds to produce a consensus strategy for any business problem.

## Installing uv (macOS)

The recommended way to run this project is with [uv](https://docs.astral.sh/uv/). On macOS you can install it with:

**Homebrew:**
```bash
brew install uv
```

**Official installer (no Homebrew):**
```bash
curl -LsSf https://astral.sh/uv/install.sh | sh
```

Then restart your terminal or run `source $HOME/.local/bin/env` (or add it to your shell profile).

## Quick Start

```bash
# 1. Install dependencies
uv sync

# 2. Set your OpenRouter API key
export OPENROUTER_API_KEY="sk-or-..."

# 3. Run a self-test (no API calls)
uv run python test_setup.py

# 4. Start a debate
uv run python warroom.py "Should we pivot from B2B SaaS to marketplace model?"
```

Alternatively with pip: `pip install -r requirements.txt`, then use `python` instead of `uv run python`.

On launch, Opus interviews you to build a detailed brief (3-10 back-and-forth questions about your situation, constraints, resources). Once Opus has enough context, it locks the brief and the 6-round debate begins automatically.

The whole run takes ~2 hours and costs $5-10 on OpenRouter.

## CLI Parameters

```
python warroom.py [TOPIC] [OPTIONS]
```

| Parameter | Description |
|-----------|-------------|
| `TOPIC` | Free-text topic passed directly. Opus will interview you to expand it into a full brief. |
| `--topic "..."` | Same as positional topic, explicit flag form. |
| `--topic-file path` | Load the full debate brief from a text file. Skips the Opus interview entirely — use this when you've already written a detailed brief or want to re-run with the same topic. |
| `--no-discovery` | Skip the Opus interview. Uses the topic string as-is without expansion. Useful for quick runs where you don't need the interview phase. |
| `--resume SESSION` | Resume a crashed/interrupted session. Pass the session folder name (e.g. `20260208_214722`) or `latest`. Detects which round failed and picks up from there. |
| `--stream` | Stream model reasoning tokens to terminal in real-time. Shows the chain-of-thought as models think. |
| `--stream=all` | Stream both reasoning and content tokens live. |
| `--stream=content` | Stream only content tokens (final answer), not reasoning. |

### Examples

```bash
# Interactive — Opus interviews you
python warroom.py

# One-liner topic — Opus still interviews for details
python warroom.py "How to get our first 10 enterprise customers"

# Pre-written brief from file — no interview
python warroom.py --topic-file briefs/eai_situation.txt

# Quick run — topic used as-is, no Opus interview
python warroom.py --topic "Should we raise a seed round?" --no-discovery

# Resume a crashed session from where it left off
python warroom.py --resume latest
python warroom.py --resume 20260208_214722

# Watch the models think in real-time
python warroom.py --stream "Best GTM strategy for dev tools"
```

## How a Session Runs

```
1. BRIEFING        Opus interviews you (3-10 turns) to build the debate brief
2. SMOKE TEST      Quick API call to verify all models are reachable
3. R0: RESEARCH    Each model researches its assigned angle with web search
4. R1: PITCH       Each model proposes a full strategy (800+ words, EV calcs)
5. R2: CHALLENGE   Models attack each other's proposals with evidence
6. R3: CONVERGENCE Models merge winning ideas, kill dead proposals
7. R4: SYNTHESIS   GPT + Opus write the final consolidated plan
8. R5: VOTE        All 6 models vote YES/NO with confidence scores (0-100)
9. VERDICT         Confidence-weighted tally → VERDICT.md with action plan
```

### Live Steering

Between models within any round, you have a 2-second window to press `s` to enter steering mode. This lets you inject operator guidance mid-debate — correct a factual error, push models toward a specific angle, or tell them to drop a dead-end argument. The steering note gets injected into the next model's prompt as an `[OPERATOR]` message.

## Architecture

### Models & Personas

| Short Name | Model | Persona | Research Assignment |
|------------|-------|---------|-------------------|
| `deepseek` | DeepSeek V3.2 | The Devil's Advocate | Costs & Tradeoffs |
| `kimi` | Kimi K2.5 | The Operator | Operational Requirements |
| `gpt` | GPT 5.2 | The Strategist | Implementation Paths |
| `opus` | Claude Opus 4.6 | The Risk Analyst | Risks & Failure Modes |
| `gemini` | Gemini 3 Pro | The Researcher | Landscape & Precedents |
| `grok` | Grok 4 | The Provocateur | Contrarian Angles |

**Supporting models:**
- **Gemini 3 Flash** — auto-moderator (extracts argument threads between rounds)
- **Sonnet 4.5** — round summarizer (compresses each round to prevent context explosion)
- **Perplexity Sonar Pro** — web search broker for models without native search

### Key Features

- **Anonymization**: Models see codenames (Alpha-Zeta), not real model names — prevents brand loyalty bias
- **Hybrid search**: GPT/Opus/Grok use native web search (free, fast); DeepSeek/Kimi/Gemini use Perplexity Sonar Pro via broker
- **Knowledge base**: Shared research cache — if one model already searched a query, others get the cached result
- **Progressive summarization**: Sonnet 4.5 compresses each round, keeping context under control
- **Tool calling**: `warroom_search`, `calculate`, `warroom_recall` — agentic loop with nudge recovery for empty/short responses
- **Debug logging**: Full JSONL per API call — tokens, costs, finish reasons, tool calls, nudge counts

## Output

Each session creates a timestamped directory under `sessions/`:

```
sessions/20260208_214722/
  topic.txt                  # The locked debate brief
  discovery.md / .json       # Opus interview transcript + structured topic
  anonymization_map.json     # Codename assignments (Alpha=opus, Beta=grok, etc.)
  round_0_gemini.txt         # Individual model output per round
  round_0_summary.md         # Sonnet-generated round summary with argument threads
  round_0.md / .json         # Combined round output (markdown + structured)
  ...
  VERDICT.md                 # Final verdict — synthesis + votes + weighted tally
  cost_report.md             # Per-model, per-round cost breakdown
  knowledge_base.json        # All web research performed (queries, summaries, costs)
  debug/
    round_0.jsonl            # API call log (tokens, timing, errors)
    round_0_gpt_reasoning_live.txt  # Real-time reasoning capture
    ...
```

## Cost

Typical 6-round debate: **$5-10** on OpenRouter.

Opus dominates cost (~50% of total). DeepSeek and Kimi are nearly free. Web search adds ~$0.20.

## Files

| File | Purpose |
|------|---------|
| `warroom.py` | Main orchestrator — round flow, UI, file I/O, live steering |
| `models.py` | OpenRouter API, tool execution, knowledge base, cost tracking, response sanitization |
| `prompts.py` | All prompt templates, 6 personas, context assembly, anonymization engine |
| `test_setup.py` | Self-test — validates models, prompts, tools, anonymization, sanitization |
| `pyproject.toml` | Project metadata and dependencies (uv/pip) |
| `requirements.txt` | Legacy pip dependencies; prefer `uv sync` |

## Requirements

- Python 3.11+
- [OpenRouter](https://openrouter.ai) API key with access to all 6 debate models + Sonar Pro + Gemini Flash + Sonnet 4.5
- Terminal with color support (Rich markdown rendering)
