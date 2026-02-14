# War Room Eval Framework

Design-agnostic benchmark for measuring the quality of War Room's outputs on realistic decision problems.

## Design Principle

The benchmark measures the quality of the system's final output — not whether specific internal mechanisms (rounds, personas, pruning) function correctly. This lets us freely iterate on the system design and validate each change against a stable benchmark.

No process metrics tied to current architecture. Just: "given this problem, how good was the output?"

## Benchmark: 20 Decision Scenarios

### Categories (5 each)

| Category | IDs | What it tests |
|---|---|---|
| **Trap decisions** | 0–4 | Scenarios where the obvious choice is wrong (base rate neglect, Simpson's paradox, misleading metrics, survivorship bias) |
| **Technology architecture** | 5–9 | System design tradeoffs with real constraints (budget, team, timeline, scale) |
| **Resource allocation** | 10–14 | Capital/time/people deployment with competing priorities and risk/reward tradeoffs |
| **Product/business strategy** | 15–19 | Build vs buy, market entry, prioritization, organizational decisions |

### Scenario format

```json
{
  "id": 0,
  "title": "Hospital Screening Program",
  "category": "trap",
  "scenario": "...",
  "options": ["Option A", "Option B", "Option C"],
  "constraints": ["Budget: $2M", "Timeline: 6 months"],
  "trap": {
    "obvious_choice": "...",
    "why_wrong": "...",
    "correct_direction": "..."
  }
}
```

## Three-Way Blind Comparison

Every scenario gets three outputs:

1. **Single model** — Best available model, same total token budget, "analyze from multiple angles" prompt
2. **Majority synthesis** — 6 models answer independently, responses synthesized by a 7th model
3. **War Room** — Full debate pipeline (whatever the current system design is)

## Scoring: LLM-as-Judge

All outputs judged blind (randomized order, no labels) on a rubric:

| Dimension | Weight | What it captures |
|---|---|---|
| Tradeoff identification | 25% | Key tensions surfaced? Non-obvious ones found? |
| Risk coverage | 25% | Realistic failure modes? Tail risks? Second-order effects? |
| Evidence quality | 20% | Claims backed by data/reasoning? Or hand-waving? |
| Actionability | 15% | Could someone execute on this? Concrete next steps? |
| Intellectual honesty | 15% | Uncertainties acknowledged? Confidence calibrated? |

Each dimension scored 1–5. Total = weighted average.

### Bias mitigations

- Each output is scored independently (no comparative prompts, eliminating position bias)
- Use 2 different judge models, average scores
- Report inter-judge agreement (Cohen's kappa)
- For trap subset: binary scoring (did it avoid the trap?)

## Headline Metrics

- `debate_vs_voting` — War Room score minus majority-synthesis score. If ≤ 0, debate structure isn't adding value.
- `debate_vs_single` — War Room score minus single-model score. Expected positive (more compute = better), but margin vs cost matters.
- `trap_accuracy` — Per-mode fraction of trap scenarios where the system identified why the obvious answer is wrong.
- `cost_efficiency` — Debate judge score per debate dollar spent.

## Run Modes

```
--mode debate    # Run debate pipeline only
--mode single    # Run single-model baseline only
--mode voting    # Run majority-synthesis baseline only
--mode all       # Run all three, compare
```

## Architecture

```
cmd/eval/
  main.go       — CLI entrypoint, orchestration
  dataset.go    — Dataset loading (DecisionScenario type)
  runner.go     — Debate pipeline runner
  baseline.go   — Single-model baseline runner
  voting.go     — Majority-synthesis baseline runner
  judge.go      — LLM-as-judge with rubric, bias mitigations
  result.go     — Result types (EvalRun, ScenarioResult, JudgeScore)
.eval/
  datasets/decisions.json  — 20 hand-curated scenarios
  scoring/score.py         — Summary/reporting script
  results/                 — Run result JSON files
  cache/                   — API response cache
```

## Cost per Full Run

| Component | Cost |
|---|---|
| Debate (20 scenarios) | ~$2.00 |
| Single model baseline | ~$0.40 |
| Majority synthesis | ~$2.40 |
| Judging (2 judges × 3 outputs × 20) | ~$1.20 |
| **Total (all modes)** | **~$6.00** |
| Debate-only | ~$3.20 |

Caching drops repeat runs to ~$1-2.

## CLI Reference

```bash
# Run debate-only eval
just eval --mode debate

# Run all modes with comparison
just eval --mode all

# Run specific scenarios
just eval --scenario-ids 0,1,5 --mode all

# Skip judging (just generate outputs)
just eval --mode all --no-judge

# Score results
just score .eval/results/decisions_20260214_120000.json
```
