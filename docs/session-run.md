# Session run

What happens in one full run: timeline, rounds, models, and output layout.

---

## Timeline (ASCII)

```
 0. START
     │
     ▼
 ┌──────────────────────────────────────────────────────────────────┐
 │  1. BRIEFING (discovery)                                          │
 │     Opus interviews you (or --topic-file / --no-discovery)        │
 │     → topic locked, session dir created                           │
 └──────────────────────────────────────────────────────────────────┘
     │
     ▼
 ┌──────────────────────────────────────────────────────────────────┐
 │  2. SMOKE TEST                                                    │
 │     One API call to verify models reachable                       │
 └──────────────────────────────────────────────────────────────────┘
     │
     ▼
 ┌──────────────────────────────────────────────────────────────────┐
 │  3. ROUNDS 0 → 5                                                  │
 │     Each round: 6 models speak in fixed order; then summary+automod│
 └──────────────────────────────────────────────────────────────────┘
     │
     ▼
 ┌──────────────────────────────────────────────────────────────────┐
 │  4. VERDICT                                                       │
 │     Confidence-weighted vote tally → VERDICT.md                   │
 └──────────────────────────────────────────────────────────────────┘
     │
     ▼
  END (phaseComplete)
```

---

## Rounds at a glance

```mermaid
flowchart LR
    R0[R0 RESEARCH]
    R1[R1 PITCH]
    R2[R2 CHALLENGE]
    R3[R3 CONVERGENCE]
    R4[R4 SYNTHESIS]
    R5[R5 VOTE]

    R0 --> R1 --> R2 --> R3 --> R4 --> R5 --> V[VERDICT]
```

| Round | Name        | What happens |
|-------|-------------|--------------|
| 0     | RESEARCH    | Each model researches its angle (tools: search, calculate, recall) |
| 1     | PITCH       | Each model proposes full strategy (800+ words, EV calcs) |
| 2     | CHALLENGE   | Models attack each other’s proposals with evidence |
| 3     | CONVERGENCE | Merge winning ideas, drop dead proposals |
| 4     | SYNTHESIS   | GPT + Opus write consolidated plan |
| 5     | FINAL VOTE  | All 6 vote YES/NO with confidence 0–100 |

---

## Speaker order (per round)

Order is fixed per round (see `config.SpeakingOrderByRound`). One turn = one model.

```
R0:  gemini → deepseek → kimi → gpt → opus → grok
R1:  kimi   → gpt      → opus → gemini → grok → deepseek
R2:  deepseek → grok   → gemini → kimi → opus → gpt
...  (etc.)
```

---

## Models and personas

| Short    | Persona           | Research angle           |
|----------|-------------------|--------------------------|
| deepseek | Devil's Advocate  | Costs & tradeoffs        |
| kimi     | The Operator      | Operational requirements |
| gpt      | The Strategist    | Implementation paths     |
| opus     | The Risk Analyst  | Risks & failure modes    |
| gemini   | The Researcher    | Landscape & precedents   |
| grok     | The Provocateur   | Contrarian angles        |

Supporting: **Sonar Pro** (search broker), **Gemini Flash** (automod), **Sonnet 4.5** (round summarizer).

---

## Session directory layout

```
sessions/20260208_214722/
├── topic.txt
├── discovery.md
├── discovery.json
├── anonymization_map.json
├── round_0_research.txt      (per-model outputs)
├── round_0_summary.md
├── round_0.md                (combined)
├── round_1_*.md, ...
├── VERDICT.md
├── cost_report.md
├── knowledge_base.json
└── debug/
    └── *.jsonl
```

```mermaid
flowchart TB
    subgraph Session["sessions/TIMESTAMP/"]
        A[topic.txt]
        B[discovery.*]
        C[anonymization_map.json]
        D[round_*]
        E[VERDICT.md]
        F[cost_report.md]
        G[knowledge_base.json]
        H[debug/*.jsonl]
    end
```
