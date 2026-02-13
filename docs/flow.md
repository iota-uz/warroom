# How it works

This doc walks through exactly what happens when you run War Room — every LLM call, every piece of data that flows between components, and why.

---

## The big picture

```
YOU ──→ Opus interviews you ──→ 6 models debate for 6 rounds ──→ VERDICT
         (discovery)              (research → vote)               (saved to disk)
```

Every LLM interaction goes through OpenRouter. Models never talk to each other directly — the system passes anonymized outputs between them. A model sees "Proposal Alpha" and "Proposal Beta", never "GPT said" or "Opus said".

---

## Phase 1: Discovery (Opus interviews you)

**Goal:** Turn a vague topic into a precise debate brief.

**What happens:**

1. You type a topic: *"Should we build or buy our auth system?"*
2. Opus gets a system prompt saying "you are a senior briefing officer" plus your topic
3. Opus can use two tools:
   - **`ask_user`** — shows you questions in the TUI (multiple choice or free text)
   - **`update_topic`** — edits the debate brief (find-and-replace or full overwrite)
4. This loops up to 5 turns. Opus asks questions, you answer, Opus refines the brief.
5. Discovery ends when: Opus stops calling tools, or the turn cap is hit.

**The data flow:**

```
You type topic
    │
    ▼
┌─────────────────────────────────────────────┐
│  Opus (via OpenRouter)                      │
│                                             │
│  System: "You are a briefing officer..."    │
│  User: "Topic: Should we build or buy..."   │
│                                             │
│  ──→ calls ask_user(questions)              │
│  ←── your answers                           │
│  ──→ calls update_topic(new brief text)     │
│  ──→ calls ask_user(follow-up questions)    │
│  ←── your answers                           │
│  ──→ calls update_topic(refined brief)      │
│  ... (up to 5 turns)                        │
│  ──→ returns with no tool calls (done)      │
└─────────────────────────────────────────────┘
    │
    ▼
Final brief locked. Session directory created.
Saved: topic.txt, discovery.md, discovery.json
```

**Skip it:** Use `--topic-file brief.md` to load a pre-written brief, or `--no-discovery` to use your topic string as-is.

---

## Phase 2: Smoke test

One quick API call to verify models are reachable. Opus is asked to reply with exactly "OK". If it fails, the debate stops with an error.

---

## Phase 3: The debate (6 rounds)

This is the core of War Room. Six models argue through six structured rounds. Each round has a different purpose and different rules.

### How a single round works

```
For each model in this round's speaking order:
    1. Build system prompt  (persona + topic + round instructions)
    2. Build user prompt    (prior rounds' outputs, anonymized)
    3. Call model via OpenRouter
    4. If model returns tool calls → execute tools → feed results back → repeat (max 3 loops)
    5. Store model's final response
    6. Save to session directory

After all models speak:
    7. Sonnet 4.5 summarizes the round
    8. Gemini Flash writes a moderator note
    9. Move to next round
```

### What each model sees (prompt structure)

Every model gets:

- **System prompt:** Their persona ("You are the Devil's Advocate...") + the debate topic + round-specific instructions + tool usage guidelines
- **User prompt:** Outputs from prior rounds (anonymized as "Proposal Alpha", "Proposal Beta", etc.)

Models **never** see:
- Which model wrote which proposal (anonymization)
- The round summary or automod notes (those are for your eyes only)
- Each other's identities

### Round-by-round breakdown

#### Round 0: Research (parallel)

All six models called **at the same time** — no dependencies.

Each model researches a different angle:

```
Gemini  → "Research LANDSCAPE & PRECEDENTS"
DeepSeek → "Research COSTS & TRADEOFFS"
Kimi    → "Research OPERATIONAL REQUIREMENTS"
GPT     → "Research IMPLEMENTATION PATHS"
Opus    → "Research RISKS & FAILURE MODES"
Grok    → "Research CONTRARIAN ANGLES"
```

**Tools available:** `warroom_search` (web search via Sonar), `calculate` (math), `warroom_recall` (search prior debate content). Models with native search (GPT, Opus, Grok) don't get `warroom_search`.

**Output:** Each model produces a research dossier. These become the foundation for Round 1.

#### Round 1: Pitch (sequential)

Models called **one at a time** — each later model sees the earlier models' pitches.

```
Kimi speaks first    → sees: own R0 research + topic
GPT speaks second    → sees: own R0 research + Kimi's pitch (as "Proposal Alpha")
Opus speaks third    → sees: own R0 research + Kimi's + GPT's pitches
... and so on
```

Each model proposes a full strategy: 800+ words, expected value calculations, implementation steps. Tools still available.

**Why sequential?** So later speakers can react to and build on (or counter) earlier pitches.

#### Round 2: Challenge (parallel)

All six called **at the same time**. Each sees all R1 pitches (anonymized).

The prompt says: *"Attack the weakest proposals. Cite specific numbers. If a proposal has a fatal flaw, prove it."*

Tools still available for fact-checking claims.

#### Round 3: Convergence (parallel)

All six called at the same time. Each sees R2 challenges.

The prompt says: *"Merge winning ideas. Drop dead proposals. If two proposals converge, combine them."*

#### Round 4: Synthesis (parallel, 2 models only)

Only **GPT and Opus** participate. They each write a consolidated plan incorporating the best ideas from all previous rounds.

They see: R1 pitches + R2 challenges + R3 convergence outputs.

#### Round 5: Vote (sequential, no tools)

All six called **one at a time**. Each sees the R4 synthesis.

**No tools** — just a structured JSON response:

```json
{
  "vote": "YES or NO",
  "confidence": 0-100,
  "reasoning": "why",
  "top_concern": "biggest risk",
  "roi_range": "e.g. -50% to +200%",
  "message_to_operator": "what you should know"
}
```

**Why sequential?** Later voters see earlier votes, which creates social pressure toward honest signaling (if you disagree, you have to explain why everyone else is wrong).

### Speaking order

Each round has a different speaking order so no model is always first or last:

```
R0 (Research):    Gemini → DeepSeek → Kimi → GPT → Opus → Grok
R1 (Pitch):       Kimi → GPT → Opus → Gemini → Grok → DeepSeek
R2 (Challenge):   DeepSeek → Grok → Gemini → Kimi → Opus → GPT
R3 (Convergence): Opus → GPT → Grok → Kimi → Gemini → DeepSeek
R4 (Synthesis):   GPT → Opus  (only 2 models)
R5 (Vote):        Gemini → Grok → Kimi → GPT → Opus → DeepSeek
```

---

## Between rounds: Summary + AutoMod

After every round, two things happen before the next round starts.

### Summary (Sonnet 4.5)

Sonnet reads all model outputs from the round and writes a **threaded summary** — organized by argument topic, not by model:

```
THREAD: Build vs. Buy
  Supporters: Alpha, Gamma — custom auth gives more control
  Opponents: Beta, Delta — maintenance cost too high
  Evidence: Alpha cited Okta breach stats, Beta cited TCO study
  Status: alive, merging toward "build core, buy edge cases"

ROUND STATUS:
  Strongest: hybrid approach (Alpha+Beta convergence)
  Dead: pure SaaS (destroyed by Delta's security analysis)
  Unresolved: team capacity for custom build
```

This summary is saved for you to read. It is **not** sent to the debating models — they work from raw outputs only.

### AutoMod (Gemini Flash)

Gemini Flash reads the round outputs and writes a short moderator note:

```
[AUTO-MODERATOR]: Epsilon's proposal was ignored by all challengers.
Round 3 should force engagement with their supply-chain argument.
```

Like the summary, this is saved for your review but **not** injected into the next round's prompts.

---

## Phase 4: Verdict

After Round 5, the system:

1. Collects all votes (YES/NO + confidence 0-100)
2. Writes `VERDICT.md` with the R4 synthesis + all votes
3. Writes `cost_report.md` with token usage per round per model
4. Writes `knowledge_base.json` with all web search results

The verdict file contains raw votes — you read and decide. There's no automated "winner" calculation.

---

## Tool system

During rounds 0-4, models can call tools. Here's what's available:

### warroom_search

**What:** Web search via Perplexity Sonar Pro.
**When:** Rounds 0-4 only. Not available to models with native search (GPT, Opus, Grok — they use their own built-in search).
**How:** Model calls `warroom_search(query, context)` → Sonar searches the web → results cached in KnowledgeBase → returned to model.
**Caching:** Duplicate queries (normalized: lowercased, whitespace-collapsed) return cached results instead of making another API call.

### calculate

**What:** Evaluates math expressions.
**When:** Rounds 0-4.
**How:** Model calls `calculate("1000000 * 0.05 * 12")` → result returned.
**Why:** For EV calculations, ROI projections, compound growth — forces models to show their math.

### warroom_recall

**What:** Search over prior debate rounds.
**When:** Rounds 0-4.
**How:** Model calls `warroom_recall(query)` → returns matching excerpts from earlier rounds.
**Why:** So models can reference specific earlier arguments without the full history in their context.

### Tool call loop

When a model returns tool calls:

```
LLM response (with tool calls)
    │
    ├── execute warroom_search → cache result → return to LLM
    ├── execute calculate → return result to LLM
    └── execute warroom_recall → return excerpts to LLM
    │
    ▼
LLM gets tool results, generates new response
(repeat up to 3 iterations, max 3 tool calls per response)
```

---

## Anonymization

Models are assigned random codenames at the start of each session:

```
Session 1: GPT = "Alpha", Opus = "Beta", Gemini = "Gamma", ...
Session 2: GPT = "Delta", Opus = "Alpha", Gemini = "Epsilon", ...
```

When Round 2 models see Round 1 outputs, they see:

```
=== Proposal Alpha ===
We should build a hybrid auth system...

=== Proposal Beta ===
The SaaS approach is clearly superior...
```

Never "GPT said..." or "Opus argued...". This prevents models from having biases toward or against specific other models.

---

## Resume

If a session is interrupted (`ctrl+c`, crash, network error), you can resume:

```
warroom --resume sessions/20260208_214722/
```

The system loads the saved state (topic, completed rounds, summaries, anonymization map) and picks up from where it stopped.

---

## Pipeline architecture (for contributors)

Under the hood, the debate runs as a linear pipeline of steps:

```
LoadSession (if resuming)
    → LoadTopic (if --topic-file)
    → Discovery (if not skipped)
    → SmokeTest
    → Setup (create session dir, assign codenames)
    → Round 0 → Summary → AutoMod
    → Round 1 → Summary → AutoMod
    → Round 2 → Summary → AutoMod
    → Round 3 → Summary → AutoMod
    → Round 4 → Summary → AutoMod
    → Round 5 (no summary/automod — goes straight to verdict)
    → Verdict
```

Each step is a state machine that emits Actions (like "call this LLM" or "write this file") and handles Results. The TUI's `Runner` executes actions and routes results back to the current step.

Key abstractions:
- **`Pipeline`** — ordered list of steps
- **`Runner`** — executes the pipeline, bridges steps ↔ TUI
- **`Provider`** — LLM API interface (OpenRouter in prod, mock in tests)
- **`PromptBuilder`** — assembles system/user prompts from state
- **`State`** — all debate state (topic, round results, summaries, costs, KB, anonymizer)
