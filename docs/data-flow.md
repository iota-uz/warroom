# Data flow

How data moves from CLI → TUI → OpenRouter → session. Sequence and ASCII.

---

## Startup (CLI → TUI)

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

---

## One API round (TUI → OpenRouter → back)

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

---

## Discovery (multi-turn with tools)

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

---

## End-to-end (ASCII)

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

---

## Key types (who holds what)

| Holder   | Data |
|----------|------|
| **Model** | Phase, Topic, CurrentRound, CurrentModelIx, RoundResults, RoundSummaries, DiscoveryMessages, SessionDir |
| **Session.Dir** | Path; writes topic.txt, discovery.*, round_*, VERDICT.md, cost_report, knowledge_base.json |
| **OpenRouterAPI** | No state; Call / CallDiscoveryStep / CallWithTools take args and return results |
| **Executor** | KB, CostTracker, DebateHistory; executes warroom_search, calculate, warroom_recall |
