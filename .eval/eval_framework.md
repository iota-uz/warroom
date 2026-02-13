# War Room Eval Framework

Design document for the benchmark / eval suite. Purpose: test debate harness performance on predefined challenging tasks with known answers, and spot regressions after design changes.

## Goals & Constraints

- **Performance testing**: Run the debate harness against hard questions with ground-truth answers
- **Regression detection**: After changes to prompts, round structure, model config, or hyperparameters — verify quality hasn't degraded
- **Council-optimized**: 15 extremely hard questions chosen to test whether 6-model debate improves over any single model
- **Caching**: API-level response cache to make incremental re-runs cheap
- **Workflow**: On-demand, iterative — change → eval → observe results → iterate
- **Config comparison**: Compare runs across different configs (round counts, model sets, prompt variants, etc.)

## Benchmark: `warroom`

Single unified benchmark: 15 questions from 3 sources, hardest by category.

| Source | Count | Type | Selection criteria |
|--------|-------|------|--------------------|
| **GPQA Diamond** | 5 | MC (A-D) | PhD-level science; physics, chemistry |
| **MATH Level 5** | 5 | Open-ended | Hardest subtopics: intermediate algebra, precalculus, number theory |
| **MMLU-Pro** | 5 | MC (A-J) | Lowest-accuracy categories: physics, engineering, chemistry |

### Why these questions

- **GPQA Diamond** — PhD-level science where aggregating reasoning from multiple models provides measurable lift
- **MATH Level 5** — Competition-hard math requiring multi-step reasoning; debate adds value on reasoning-heavy tasks
- **MMLU-Pro (Hard)** — 10-option MC where cheap models score 35-55%; reasoning-heavy debate provides signal

### Type-based routing

Questions are routed by **type** (multiple-choice vs open-ended), inferred from the presence of `choices` in the question data. There is no per-benchmark switching anywhere in the pipeline:

- `formatTopic()` — builds choices list for MC, plain prompt for open-ended
- `ExtractAnswer()` — "extract letter" prompt for MC, "extract value" prompt for open-ended
- `score.py` — letter match for MC, sympy/numeric/string for open-ended

### Dataset curation

Single script: `python .eval/scripts/curate_warroom.py`

- Loads from 3 HuggingFace sources
- Filters each to hardest subsets
- Samples 5 from each (seed 42, deterministic)
- Sets `source` ("gpqa" / "math" / "mmlu_pro") and question type
- Writes `.eval/datasets/warroom.json`

## Architecture

```
.eval/
  datasets/             ← warroom.json (committed to repo)
  results/              ← Run result JSON files
  scoring/              ← Python scoring script (sympy for math)
  cmd/                  ← Go eval runner CLI
  scripts/              ← Dataset curation script (Python)
```

### Component breakdown

**Go eval orchestrator** (`.eval/cmd/`)
- Imports the debate engine directly (no subprocess overhead)
- Loops over benchmark questions, calls engine, collects results
- Writes structured JSON result files
- Handles parallelism, progress reporting, cost limits

**API-level cache** (`internal/openrouter/`)
- Transparent to all consumers (TUI, eval)
- Content-addressable: `key = hash(model_id, messages, temperature, tools)`
- Partial invalidation is automatic

**Python scoring** (`.eval/scoring/`)
- Routes by question type: MC → letter match, open-ended → sympy + numeric + string fallback
- Per-source accuracy breakdown in output

## Scoring

Per-question scoring routes by type:

**Multiple-choice** (has `choices`):
- Extract letter answer from debate verdict
- Compare: exact string match (case-insensitive)

**Open-ended** (no `choices`):
- Extract answer value from debate verdict
- Compare: `sympy.simplify(pred - gt) == 0`, with numeric fallback `abs(float(pred) - float(gt)) < 1e-6`, with string fallback

## Run Result Format

Each eval run produces a JSON file:

```json
{
  "benchmark": "warroom",
  "started_at": "2026-02-13T14:30:00Z",
  "finished_at": "2026-02-13T14:35:00Z",
  "tags": ["baseline"],
  "total_cost_usd": 1.50,
  "accuracy": -1,
  "questions": [
    {
      "id": 0,
      "question": "...",
      "ground_truth": "A",
      "predicted_answer": "A",
      "correct": null,
      "verdict": "...",
      "source": "gpqa",
      "type": "multiple_choice",
      "cost_usd": 0.10,
      "prompt_tokens": 5000,
      "completion_tokens": 2000,
      "duration_secs": 12.5
    }
  ]
}
```

## Caching Strategy

### API-level cache (OpenRouter client)

```
key   = sha256(model_id + json(messages) + temperature + json(tools))
value = full API response (content, tool_calls, usage)
store = SQLite file (e.g., .eval/cache/api_cache.db)
```

**Why API-level:** If you change Round 4 prompt but Rounds 1-3 are identical, cache serves Rounds 1-3 instantly. Partial invalidation is automatic.

## Metrics

Primary:
- **Accuracy** overall and per-source
- **Total cost** per run (USD)
- **Total duration** per run

Secondary:
- **Per-model contribution**: How often does each model's answer align with the final correct verdict?
- **Round convergence**: At which round does the final answer stabilize?
- **Cost per correct answer**: Efficiency metric
