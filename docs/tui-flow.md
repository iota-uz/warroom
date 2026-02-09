# TUI flow

Phase state machine and how the app moves from init to complete. All phase names match `internal/tui/model.go`.

---

## Phase state machine (Mermaid)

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

---

## Init paths (ASCII)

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

---

## Round loop (one round)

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

---

## Phase → UI / Cmd (table)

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

---

## Message → phase transition (key messages)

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
