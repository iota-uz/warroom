# War Room Eval Framework

Design document for the benchmark / eval suite. Purpose: test debate harness performance on predefined challenging tasks with known answers, and spot regressions after design changes.

## Goals & Constraints

- **Performance testing**: Run the debate harness against well-known benchmarks with ground-truth answers
- **Regression detection**: After changes to prompts, round structure, model config, or hyperparameters — verify quality hasn't degraded
- **Cost target**: Under $10 per full eval run (~140 questions)
- **Caching**: API-level response cache to make incremental re-runs cheap ($1–4 for partial changes)
- **Workflow**: On-demand, iterative — change → eval → observe results → iterate
- **Config comparison**: Compare runs across different configs (round counts, model sets, prompt variants, etc.)

## Benchmarks

Three benchmarks, ~140 questions total, ~$7 per full uncached run.

| Benchmark | Source | Questions | Scoring | Purpose |
|-----------|--------|-----------|---------|---------|
| **MMLU-Pro (Hard)** | `TIGER-Lab/MMLU-Pro`, hard categories only | 50 | Multiple-choice exact match (A-J) | 10-option MC where cheap models score 35-55% — debate should help |
| **GPQA Diamond** | `Idavidrein/gpqa`, `Subset == "diamond"` | 50 | Multiple-choice exact match (A/B/C/D) | Hard graduate-level science — where debate should help |
| **MATH Level 5** | `hendrycks/math` test split, `level == 5` | 40 | Symbolic equivalence (sympy) + numeric fallback | Competition-hard math — debate value signal |

### Why these three

- **MMLU-Pro (Hard)** is a 10-option multiple-choice benchmark where cheap models score 35-55%. We filter to the hardest categories (engineering, physics, math, chemistry, law) where reasoning-heavy debate provides the most signal. Unlike GSM8K (which is saturated — even cheap models solve near 100%), MMLU-Pro has room for debate to demonstrate measurable lift.
- **GPQA Diamond** is PhD-level science (physics/chem/bio). Multiple-choice with clear ground truth. Hard enough that aggregating reasoning from multiple models should provide measurable lift.
- **MATH Level 5** is competition-level math requiring multi-step reasoning. Clear correct answers. Debate adds value on reasoning-heavy tasks.

### What we deferred

- **Coding benchmarks** (HumanEval, LiveCodeBench): Need code execution sandboxing, debate format maps less naturally to "write this function." Add later if needed.
- **BigBench-Hard**: Overlaps with MATH/GPQA in what it tests.

## Architecture

```
internal/engine/        ← Debate engine (extracted from TUI code)
internal/tui/           ← Bubble Tea TUI, imports engine
internal/openrouter/    ← OpenRouter client + API-level cache
.eval/
  datasets/             ← Curated benchmark JSON files (committed to repo)
  results/              ← Run result JSON files
  scoring/              ← Python scoring scripts (sympy for MATH)
  viewer/               ← Static HTML viewer
  cmd/                  ← Go eval runner CLI
  scripts/              ← One-time dataset curation scripts (Python)
```

### Component breakdown

**Go engine library** (`internal/engine/`)
- Extracted from TUI — the core debate orchestration (rounds, tool dispatch, model calls)
- Exposes a programmatic API, roughly:
  ```
  Engine.Run(ctx, topic, RunConfig) → RunResult
  RunConfig: models, rounds, tools, temperature, ...
  RunResult: verdict, transcript, costs, per-model stats, ...
  ```
- TUI becomes a consumer that drives the engine via Bubble Tea messages/callbacks
- Eval harness is another consumer that drives it in a tight loop

**Go eval orchestrator** (`.eval/cmd/`)
- Imports the engine library directly (no subprocess overhead, no serialization boundary)
- Loops over benchmark questions, calls engine, collects results
- Writes structured JSON result files
- Handles parallelism, progress reporting, deterministic mode (temperature=0)

**API-level cache** (`internal/openrouter/`)
- Lives inside the shared OpenRouter client — transparent to all consumers (TUI, eval)
- Content-addressable: `key = hash(model_id, messages, temperature, tools)`
- Storage: SQLite (~7,200 entries for a full 200-question run, tiny)
- Deterministic mode required for cache to be meaningful (temperature=0, fixed seed)
- Partial invalidation is automatic: if you change Round 4 prompts, Rounds 1–3 are served from cache

**Python scoring** (`.eval/scoring/`)
- MATH scoring uses sympy for symbolic equivalence
- MMLU-Pro and GPQA use simple letter exact match (implementable in Go, but Python script handles all three for consistency)
- Called from Go orchestrator via subprocess

**Static HTML viewer** (`.eval/viewer/`)
- Single HTML file + JS that reads result JSON
- No server needed — just `open viewer.html`
- Features: run summaries, per-question drill-down, run-to-run comparison, config diffs

## Dataset Sourcing

One-time curation from HuggingFace, exported to static JSON, committed to repo. No runtime HF dependency.

### MMLU-Pro Hard (50 questions)
- Source: `TIGER-Lab/MMLU-Pro`, test split
- Curation: Filter to hard categories (engineering, physics, math, chemistry, law), random sample 50 with seed=42
- Fields: `id`, `question`, `choices` (A-J with text), `ground_truth` (correct letter), `category`

### GPQA Diamond (50 questions)
- Source: `Idavidrein/gpqa`, filter `Subset == "diamond"`
- Curation: Random sample 50 from the ~198 diamond questions
- Fields: `id`, `question`, `choices` (A/B/C/D with text), `ground_truth` (correct letter)

### MATH Level 5 (40 questions)
- Source: `hendrycks/math`, test split, filter `level == 5`
- Curation: Random sample 40 from ~300–400 Level 5 problems
- Fields: `id`, `problem`, `ground_truth` (extracted from `\boxed{...}` in solution)

### Curation script pattern
```python
from datasets import load_dataset
import json, random

ds = load_dataset("TIGER-Lab/MMLU-Pro", split="test")
hard = [ex for ex in ds if ex["category"] in {"engineering", "physics", "math", "chemistry", "law"}]
random.seed(42)
random.shuffle(hard)
samples = hard[:50]
# ... build choices dict, write to .eval/datasets/mmlu_pro_50.json
```

## Scoring

### MMLU-Pro
- Extract letter answer (A-J) from debate verdict
- Compare: exact string match (case-insensitive)

### GPQA Diamond
- Extract letter answer (A/B/C/D) from debate verdict
- Compare: exact string match

### MATH Level 5
- Extract answer from `\boxed{...}` in debate verdict
- Normalize: strip LaTeX, convert fractions/decimals, handle commas/percentages
- Compare: `sympy.simplify(pred - gt) == 0`, with numeric fallback `abs(float(pred) - float(gt)) < 1e-6`, with string fallback
- Edge cases (<5% expected): flag for manual review or cheap LLM judge

```python
from sympy import sympify, simplify
import re

def normalize_answer(s: str) -> str:
    s = s.strip().lower()
    s = re.sub(r"\\boxed\{", "", s)
    s = re.sub(r"\}.*$", "", s)
    s = s.replace(",", "").replace("%", "/100")
    return s

def math_equiv(pred: str, gt: str) -> bool:
    pred, gt = normalize_answer(pred), normalize_answer(gt)
    try:
        return simplify(sympify(pred) - sympify(gt)) == 0
    except:
        try:
            return abs(float(pred) - float(gt)) < 1e-6
        except:
            return pred == gt
```

## Run Result Format

Each eval run produces a JSON file:

```json
{
  "run_id": "20260212_001",
  "timestamp": "2026-02-12T14:30:00Z",
  "config": {
    "models": ["deepseek-r1", "gpt-4o", "claude-opus", "gemini-2.5-pro", "grok-3", "kimi-k2"],
    "rounds": 6,
    "temperature": 0,
    "tools_enabled": true,
    "prompt_version": "v2.1"
  },
  "change_tags": ["baseline", "6_rounds", "all_tools"],
  "benchmarks": {
    "mmlu_pro": {
      "total": 50,
      "correct": 30,
      "accuracy": 0.60,
      "cost_usd": 2.50,
      "duration_seconds": 120,
      "results": [
        {
          "id": 0,
          "question": "...",
          "ground_truth": "E",
          "prediction": "E",
          "correct": true,
          "cost_usd": 0.05,
          "duration_seconds": 2.4,
          "transcript_file": "results/20260212_001/mmlu_pro/q_0_transcript.json"
        }
      ]
    },
    "gpqa_diamond": { "..." : "..." },
    "math_level5": { "..." : "..." }
  },
  "totals": {
    "accuracy": 0.87,
    "cost_usd": 7.20,
    "duration_seconds": 340
  }
}
```

## Caching Strategy

### API-level cache (OpenRouter client)

Cache sits inside the OpenRouter client, transparent to all callers.

```
key   = sha256(model_id + json(messages) + temperature + json(tools))
value = full API response (content, tool_calls, usage)
store = SQLite file (e.g., .eval/cache/api_cache.db)
```

**Why API-level and not higher:**
- If you change Round 4 prompt but Rounds 1–3 are identical for a given question, cache serves Rounds 1–3 instantly
- If you swap one model but keep the other 5, all calls for the unchanged 5 are cached
- Partial invalidation is automatic — no need to reason about "which questions need re-running"

**Requirements:**
- Eval runs use deterministic mode: `temperature=0`, fixed seed
- Cache is opt-in (flag or env var) — don't cache during normal TUI usage
- Cache can be cleared per-run or entirely

**Cost impact:**
- Full run (no cache): ~$7
- Re-run after late-round prompt change: ~$2–3 (Rounds 1–3 cached)
- Re-run after single-model swap: ~$1–2 (5/6 models cached)

## Config Comparison

Each run stores full config + explicit change tags.

**Tags**: Short human-readable labels for quick filtering/grouping.
```
"change_tags": ["baseline+branching", "depth=4", "no_search_tool"]
```

**Auto-diff**: Viewer can diff full config objects between any two runs to show exactly what changed.

**Workflow:**
1. Run baseline eval → tag as "baseline"
2. Change prompt → re-run → tag as "new_round3_prompt"
3. Viewer shows accuracy delta + config diff side-by-side

## Cost Estimation

| Scenario | Est. cost | Notes |
|----------|-----------|-------|
| Full run (140 questions, no cache) | ~$7 | 6 models × 6 rounds × 140 questions |
| Re-run after late-round change (cache hit on rounds 1–3) | ~$2–3 | ~60% cache hit rate |
| Re-run after single model swap | ~$1–2 | ~83% cache hit rate |
| Re-run with no changes (full cache) | ~$0 | Everything cached |

## Metrics

Primary:
- **Accuracy** per benchmark (correct / total)
- **Total cost** per run (USD)
- **Total duration** per run

Secondary:
- **Per-model contribution**: How often does each model's answer align with the final correct verdict?
- **Round convergence**: At which round does the final answer stabilize?
- **Cost per correct answer**: Efficiency metric (lower is better)
- **Model agreement rate**: How often do all models converge on the same answer?
