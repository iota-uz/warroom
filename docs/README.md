# War Room

War Room is a CLI that runs a structured debate between six frontier LLMs. You give it a topic. Six AI models research it, argue about it, challenge each other, merge the best ideas, and vote on a final recommendation. Everything is saved to a session directory.

## What happens when you run it

```
warroom
```

1. **You type a topic** — "Should we migrate our monolith to microservices?"
2. **Opus interviews you** — asks clarifying questions, builds a detailed brief
3. **Six models debate for six rounds** — research, pitch, challenge, converge, synthesize, vote
4. **You get a verdict** — every model's vote with confidence scores, plus the full debate transcript

The whole thing takes 5-15 minutes depending on topic complexity. Output lands in `sessions/YYYYMMDD_HHMMSS/`.

## The six debaters

| Model     | Role              | What they focus on                |
|-----------|-------------------|-----------------------------------|
| Gemini    | The Researcher    | Evidence, data, historical context |
| DeepSeek  | Devil's Advocate  | Costs, tradeoffs, stress-testing  |
| Kimi      | The Operator      | Ops reality, pipelines, failure modes |
| GPT       | The Strategist    | Execution plans, critical path    |
| Opus      | The Risk Analyst  | Tail risks, failure cascades      |
| Grok      | The Provocateur   | Contrarian angles, asymmetric bets |

Plus three supporting models:
- **Sonar Pro** — web search broker (models that lack native search use this)
- **Sonnet 4.5** — summarizes each round
- **Gemini Flash** — auto-moderator between rounds

## The six rounds

```
RESEARCH → PITCH → CHALLENGE → CONVERGENCE → SYNTHESIS → VOTE
```

| Round | Name         | What happens                                             |
|-------|--------------|----------------------------------------------------------|
| 0     | Research     | Each model investigates its assigned angle               |
| 1     | Pitch        | Each proposes a full strategy (800+ words, with numbers) |
| 2     | Challenge    | Models attack each other's proposals with evidence       |
| 3     | Convergence  | Merge winning ideas, drop dead proposals                 |
| 4     | Synthesis    | GPT + Opus write one consolidated plan                   |
| 5     | Vote         | All six vote YES/NO with confidence 0-100                |

## CLI flags

```
warroom                          # interactive — type topic, Opus interviews you
warroom --topic-file brief.md    # skip typing — load topic from file
warroom --no-discovery           # skip Opus interview — use topic as-is
warroom --resume sessions/...    # resume an interrupted session
warroom --cheap-mode             # use cheaper models (for testing)
```

## What you get

After a run, your session directory contains:

```
sessions/20260208_214722/
  topic.txt                 ← the final debate brief
  discovery.md              ← Opus interview transcript
  round_0_research.txt      ← each model's research output
  round_0_summary.md        ← threaded summary of round 0
  round_1_pitch.txt         ← ... and so on for all 6 rounds
  VERDICT.md                ← final votes + synthesized plan
  cost_report.md            ← token usage and cost breakdown
  knowledge_base.json       ← all web search results (cached)
  debug/*.jsonl             ← raw API request/response logs
```

## Docs

- **[How it works](flow.md)** — the full flow of data and LLM interactions
- **[Development](development.md)** — building, testing, and releasing
