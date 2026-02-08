# War Room v6

Automated multi-LLM strategy debate system. 6 frontier models argue through 6 structured rounds to produce a consensus strategy for any business problem.

## What It Does

You give it a business problem. It orchestrates a structured debate between DeepSeek, Kimi, GPT, Opus, Gemini, and Grok — each with a distinct persona and research assignment. After 6 rounds of research, pitching, challenging, converging, synthesis, and voting, you get a confidence-weighted verdict with a concrete action plan.

## Architecture

```
Topic Input
    |
    v
R0: RESEARCH — each model researches its assigned angle (costs, risks, ops, etc.)
    |
R1: PITCH — each model proposes a strategy (800+ words, EV calculations)
    |
R2: CHALLENGE — models attack each other's proposals with evidence
    |
R3: CONVERGENCE — models merge/kill proposals, form consensus
    |
R4: SYNTHESIS — GPT + Opus produce the final plan
    |
R5: VOTE — all 6 models vote YES/NO with confidence scores
    |
    v
VERDICT.md — confidence-weighted result + full action plan
```

### Key Features

- **6 personas**: Devil's Advocate (DeepSeek), Operator (Kimi), Strategist (GPT), Risk Analyst (Opus), Researcher (Gemini), Provocateur (Grok)
- **Anonymization**: Models see codenames (Alpha-Zeta), not real model names — prevents brand bias
- **Hybrid search**: GPT/Opus/Grok use native web search; DeepSeek/Kimi/Gemini use Perplexity Sonar Pro
- **Knowledge base**: Shared research cache with deduplication across models
- **Progressive summarization**: Sonnet 4.5 compresses each round, preventing context explosion
- **Auto-moderator**: Gemini Flash extracts argument threads and injects them into later rounds
- **Tool calling**: `warroom_search`, `calculate`, `warroom_recall` — agentic loop with nudge recovery
- **Live steering**: Press `s` between models to inject operator guidance mid-debate
- **Debug logging**: Full JSONL per API call — tokens, costs, finish reasons, tool calls, nudges

## Setup

```bash
pip install -r requirements.txt
export OPENROUTER_API_KEY="your-key-here"
python warroom.py
```

You'll be prompted for a topic (or it uses the default hardcoded one). The system runs a smoke test, then executes all 6 rounds automatically.

## Output

Each session creates a timestamped directory under `sessions/` containing:

```
sessions/YYYYMMDD_HHMMSS/
  topic.txt                  # The debate topic
  discovery.md               # Opus-generated topic analysis
  anonymization_map.json     # Codename assignments
  round_0_*.txt              # Individual model outputs per round
  round_0_summary.md         # Sonnet-generated round summary
  round_0.json               # Structured round data
  ...
  VERDICT.md                 # Final verdict with votes and action plan
  cost_report.md             # Per-model, per-round cost breakdown
  knowledge_base.json        # All web research performed
  debug/                     # JSONL logs + live reasoning captures
```

## Cost

Typical 6-round debate: $5-10 on OpenRouter. Opus dominates cost (~50%). DeepSeek/Kimi are negligible.

## Files

| File | Purpose |
|------|---------|
| `warroom.py` | Main orchestrator — round flow, UI, file saving |
| `models.py` | API calling, tools, knowledge base, cost tracking, sanitization |
| `prompts.py` | All prompt templates, personas, context assembly, anonymization |
| `test_setup.py` | Self-test suite — validates config, prompts, tools, sanitization |

## Environment

- Python 3.11+
- OpenRouter API key (supports all 6 models + Sonar Pro + Gemini Flash + Sonnet 4.5)
- ~2 hours per full session
