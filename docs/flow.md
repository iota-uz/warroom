# Flow: TUI, session run, data flow

Phase state machine, what happens in a run, and how data moves. Phase names match `internal/tui/model.go`.

---

## TUI phase state machine

```mermaid
stateDiagram-v2
    [*] --> init

    init --> api_key_setup : no API key
    init --> resume_loading : --resume set
    init --> loading_topic : --topic-file set
    init --> topic_input : else

    api_key_setup --> init : key stored
    resume_loading --> smoke_test : SessionLoadedMsg OK
    resume_loading --> error : SessionLoadedMsg err
    loading_topic --> smoke_test : topic loaded
    loading_topic --> error : load failed
    topic_input --> discovery : submit, !no-discovery
    topic_input --> smoke_test : submit, no-discovery

    discovery --> ask_user : tool ask_user
    discovery --> smoke_test : Opus calls update_topic or cap
    ask_user --> discovery : UserInput

    smoke_test --> round : SmokeTestResult OK
    smoke_test --> error : SmokeTestResult err

    round --> round_summary : all 6 spoke
    round_summary --> round_automod : RoundSummaryDone
    round_automod --> round : AutoModDone (next round)
    round_automod --> complete : AutoModDone (round 5 done)

    error --> [*]
    complete --> [*]
```

### Init paths (ASCII)

```
                    ┌───────┐
                    │ init  │
                    └───┬───┘
                        │
        ┌───────────────┼───────────────┬─────────────────┐
        ▼               ▼               ▼                 ▼
  ┌─────────────┐ ┌─────────────┐ ┌─────────────┐ ┌─────────────┐
  │ no API key  │ │ --resume    │ │ --topic-file │ │ default     │
  └──────┬──────┘ └──────┬──────┘ └──────┬──────┘ └──────┬──────┘
         ▼               ▼               ▼               ▼
  api_key_setup   resume_loading   loading_topic   topic_input
         │               │               │               │
         └───────────────┴───────┬───────┴───────────────┘
                                 ▼
                          smoke_test
```

### Round loop (one round)

```mermaid
flowchart LR
    subgraph Round["phaseRound"]
        R1[runCurrentModelCmd]
        R2[APICallResult / CallWithTools]
        R3[next model or next phase]
        R1 --> R2 --> R3
    end

    R3 -->|"6 models done"| Summary[phaseRoundSummary]
    R3 -->|"more models"| R1
    Summary --> AutoMod[phaseRoundAutoMod]
    AutoMod -->|"round < 5"| R1
    AutoMod -->|"round == 5"| Complete[phaseComplete]
```

### Phase → UI / Cmd (table)

| Phase | User sees / Cmd |
|-------|------------------|
| `init` | Log line "Starting..."; then `startPhase()` runs |
| `api_key_setup` | Text input for OpenRouter key |
| `topic_input` | Text input "Enter your mission or topic..." |
| `loading_topic` | "Loading topic from file..." |
| `resume_loading` | "Loading session to resume..." |
| `discovery` | "Opus thinking..." / "Opus finalizing brief..." (calls update_topic to lock) |
| `ask_user` | AskModel (questions from discovery) |
| `smoke_test` | One API call "Reply with exactly: OK" |
| `round` | "Model X speaking..." (round 0..5) |
| `round_summary` | Sonnet summarizing round |
| `round_automod` | Gemini Flash automod note |
| `complete` | "Debate complete" + verdict |
| `error` | Err message |

### Message → phase transition (key messages)

```
initMsg              → startPhase() → one of: topic_input, resume_loading, loading_topic, api_key_setup
UserInput            → (ask_user)   → discovery
DiscoveryStepResult  → discovery or finishDiscovery → smoke_test
SmokeTestResult      → round or error
APICallResult        → next model or round_summary
RoundSummaryDone     → round_automod
AutoModDone          → round (next) or complete
SessionLoadedMsg     → smoke_test or error
```

---

## Session run: timeline and rounds

### Timeline (ASCII)

```
 0. START
     │
     ▼
 ┌──────────────────────────────────────────────────────────────────┐
 │  1. BRIEFING (discovery)                                          │
 │     Opus interviews you; locks the brief by calling update_topic  │
 │     (or --topic-file / --no-discovery). Session dir then created  │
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

### Rounds at a glance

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
| 2     | CHALLENGE   | Models attack each other's proposals with evidence |
| 3     | CONVERGENCE | Merge winning ideas, drop dead proposals |
| 4     | SYNTHESIS   | GPT + Opus write consolidated plan |
| 5     | FINAL VOTE  | All 6 vote YES/NO with confidence 0–100 |

### Speaker order (per round)

Order is fixed per round (see `config.SpeakingOrderByRound`). One turn = one model.

```
R0:  gemini → deepseek → kimi → gpt → opus → grok
R1:  kimi   → gpt      → opus → gemini → grok → deepseek
R2:  deepseek → grok   → gemini → kimi → opus → gpt
...  (etc.)
```

### Models and personas

| Short    | Persona           | Research angle           |
|----------|-------------------|--------------------------|
| deepseek | Devil's Advocate  | Costs & tradeoffs        |
| kimi     | The Operator      | Operational requirements |
| gpt      | The Strategist    | Implementation paths     |
| opus     | The Risk Analyst  | Risks & failure modes    |
| gemini   | The Researcher    | Landscape & precedents   |
| grok     | The Provocateur   | Contrarian angles        |

Supporting: **Sonar Pro** (search broker), **Gemini Flash** (automod), **Sonnet 4.5** (round summarizer).

### Session directory layout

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

---

## Data flow

### Startup (CLI → TUI)

```mermaid
sequenceDiagram
    participant User
    participant CLI as cmd/warroom
    participant Tea as Bubble Tea
    participant Model as TUI Model

    User->>CLI: warroom [--topic-file|--no-discovery|--resume]
    CLI->>CLI: Parse flags
    CLI->>Model: NewModel(opts)
    CLI->>Tea: NewProgram(model)
    Tea->>Model: Init() → initMsg
    Model->>Model: startPhase()
    Model->>Tea: Cmd (e.g. Focus / LoadResumeCmd)
    Tea->>Model: Update(msg)
    Note over Model: phase = topic_input or resume_loading or ...
```

### One API round (TUI → OpenRouter → back)

```mermaid
sequenceDiagram
    participant Model as TUI Model
    participant Msg as msg.go Cmds
    participant API as OpenRouterAPI
    participant OR as openrouter.ai
    participant Session as session Dir

    Model->>Msg: APICallCmd(api, modelKey, messages, maxTok)
    Tea->>Msg: run Cmd
    Msg->>API: Call(modelKey, messages, maxTok)
    API->>OR: HTTPS POST /chat/completions
    OR-->>API: content, tokens
    API-->>Msg: content, promptTok, completeTok
    Msg-->>Model: APICallResult
    Model->>Model: Update(APICallResult)
    Model->>Session: WriteRound(...) when round done
```

### Discovery (multi-turn with tools)

The brief is **not** a separate summarization step: Opus locks it by calling the **update_topic** tool (tool payload becomes the debate brief).

```mermaid
sequenceDiagram
    participant Model
    participant Msg as DiscoveryStepCmd
    participant API as OpenRouterAPI
    participant OR as openrouter.ai

    loop until Opus calls update_topic or turn cap
        Model->>Msg: DiscoveryStepCmd(api, messages, tools)
        Msg->>API: CallDiscoveryStep(messages, tools)
        API->>OR: POST with tools
        OR-->>API: content + tool_calls
        API-->>Model: DiscoveryStepResult
        alt tool: ask_user
            Model->>Model: phase = ask_user, show AskModel
            Model->>Msg: UserInput → back to discovery
        else tool: update_topic
            Model->>Model: set Topic from tool payload, finishDiscovery
        else no tools (final answer)
            Model->>Model: finishDiscovery
        end
    end
```

### End-to-end (ASCII)

```
  YOU
   │
   │  warroom
   ▼
┌────────────┐     opts      ┌────────────┐     initMsg      ┌────────────┐
│ Cobra CLI  │──────────────▶│ NewModel   │◀─────────────────│ tea.Program│
└────────────┘               └─────┬──────┘                   └────────────┘
                                  │
                    ┌─────────────┼─────────────┐
                    ▼             ▼             ▼
             ┌──────────┐  ┌──────────┐  ┌──────────┐
             │ config   │  │ session  │  │ openrouter│
             │ (read)   │  │ (Dir)    │  │ (API)    │
             └──────────┘  └────┬─────┘  └────┬─────┘
                                │             │
                                │    ┌────────┴────────┐
                                │    ▼                 ▼
                                │  Call()      CallWithTools()
                                │    │                 │
                                │    └────────┬────────┘
                                │             ▼
                                │     openrouter.ai
                                │             │
                                ▼             ▼
                         sessions/TIMESTAMP/
                         (topic, rounds, VERDICT, cost, kb, debug)
```

### Key types (who holds what)

| Holder   | Data |
|----------|------|
| **Model** | Phase, Topic, CurrentRound, CurrentModelIx, RoundResults, RoundSummaries, DiscoveryMessages, SessionDir |
| **Session.Dir** | Path; writes topic.txt, discovery.*, round_*, VERDICT.md, cost_report, knowledge_base.json |
| **OpenRouterAPI** | No state; Call / CallDiscoveryStep / CallWithTools take args and return results |
| **Executor** | KB, CostTracker, DebateHistory; executes warroom_search, calculate, warroom_recall |
