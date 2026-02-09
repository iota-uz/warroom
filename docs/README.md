# War Room — Documentation

- **[Flow](flow.md)** — TUI phases, session run, and data flow.
- **[Development](development.md)** — Building from source, Justfile recipes, releasing.

---

## At a glance

```
┌─────────────────────────────────────────────────────────────────────────┐
│  YOU                                                                     │
│  warroom [--topic-file | --no-discovery | --resume]                   │
└─────────────────────────────────────────────────────────────────────────┘
                                    │
                                    ▼
┌─────────────────────────────────────────────────────────────────────────┐
│  TUI (Bubble Tea)  init → topic → discovery → smoke                      │
│  Model + phases    → round 0..5 → summary/automod → complete              │
└─────────────────────────────────────────────────────────────────────────┘
                                    │
                                    ▼
┌──────────────────┐      ┌──────────────────┐      ┌────────────────────┐
│  OpenRouter API  │─────▶│  debate (tools,   │─────▶│  session (files in  │
│  (6 models +     │      │  KB, anonymizer) │      │  sessions/TIMESTAMP)│
│  Sonar, etc.)    │      └──────────────────┘      └────────────────────┘
└──────────────────┘
```

---

## Architecture

### Component overview

```mermaid
flowchart TB
    subgraph CLI["cmd/warroom"]
        Main[main.go]
        Cobra[Cobra flags]
        Main --> Cobra
    end

    subgraph TUI["internal/tui"]
        Model[Model + phases]
        Msg[tea.Cmd / messages]
        View[View]
        Model --> Msg
        Model --> View
    end

    subgraph External["External"]
        OpenRouterAPI[OpenRouter API]
    end

    subgraph Internal["internal/"]
        Config[config]
        OpenRouter[openrouter]
        Prompts[prompts]
        Debate[debate]
        Session[session]
    end

    CLI --> TUI
    TUI --> Config
    TUI --> OpenRouter
    TUI --> Session
    OpenRouter --> OpenRouterAPI
    OpenRouter --> Debate
    Debate --> OpenRouter
    TUI --> Prompts
```

**In one line:** CLI starts the TUI → TUI drives OpenRouter + debate + session; debate uses OpenRouter for tools (e.g. Sonar).

### Package map (ASCII)

```
                    ┌─────────────┐
                    │ cmd/warroom │
                    │  (Cobra)    │
                    └──────┬──────┘
                           │
                           ▼
    ┌──────────────────────────────────────────────────────────────┐
    │                     internal/tui                              │
    │  Model, phases, Cmds, View, msg types                         │
    └──┬─────────────┬─────────────┬─────────────┬──────────────────┘
       │             │             │             │
       ▼             ▼             ▼             ▼
┌──────────┐  ┌────────────┐  ┌──────────┐  ┌────────────┐
│ config   │  │ openrouter │  │ prompts  │  │ session    │
│ models,  │  │ API, Call, │  │ personas │  │ Dir,       │
│ pricing  │  │ discovery  │  │ rounds   │  │ LoadState  │
└──────────┘  └─────┬──────┘  └──────────┘  └────────────┘
                    │
                    │  tools (search, etc.)
                    ▼
             ┌────────────┐
             │ debate     │
             │ Executor,  │
             │ KB, Anon   │
             └────────────┘
```

### API boundary (OpenRouter)

```mermaid
flowchart LR
    subgraph TUI
        Model[Model]
    end

    subgraph OpenRouterPackage["internal/openrouter"]
        Interface[OpenRouterAPI]
        Live[LiveAPI]
        Call[Call]
        Discovery[CallDiscoveryStep]
        Tools[CallWithTools]
        Live --> Call
        Live --> Discovery
        Live --> Tools
    end

    subgraph Real["Production"]
        HTTP[HTTPS → openrouter.ai]
    end

    Model -->|"uses"| Interface
    Interface --> Live
    Call --> HTTP
    Discovery --> HTTP
    Tools --> HTTP
```

- **TUI** depends only on the **OpenRouterAPI** interface (injected into Model).
- **LiveAPI** implements it with real HTTP; tests use **MockOpenRouterAPI**.

### Debate subsystem

```mermaid
flowchart TB
    subgraph TUI
        Exec[Executor ref]
    end

    subgraph Debate["internal/debate"]
        Executor[Executor]
        KB[KnowledgeBase]
        Anon[Anonymizer]
        Cost[CostTracker]
        Tools[warroom_search\ncalculate\nwarroom_recall]
        Executor --> KB
        Executor --> Anon
        Executor --> Cost
        Executor --> Tools
    end

    subgraph OpenRouter
        Sonar[Sonar Pro]
        Caller[ChatCaller]
    end

    TUI --> Executor
    Tools -->|"search"| Caller
    Caller --> Sonar
```

- **Executor** is created in TUI and passed into **CallWithTools**.
- **warroom_search** uses **ChatCaller** (Sonar) and **KnowledgeBase** (cache).
- **Anonymizer** supplies codenames (Alpha–Zeta) for round content.

### Session output (files)

```mermaid
flowchart LR
    subgraph SessionDir["sessions/YYYYMMDD_HHMMSS/"]
        topic[topic.txt]
        discovery[discovery.md\n.discovery.json]
        anon[anonymization_map.json]
        rounds[round_0_*.txt\nround_*_summary.md\nround_*.md]
        verdict[VERDICT.md]
        cost[cost_report.md]
        kb[knowledge_base.json]
        debug[debug/*.jsonl]
    end

    TUI --> topic
    TUI --> discovery
    TUI --> anon
    TUI --> rounds
    TUI --> verdict
    TUI --> cost
    TUI --> kb
    OpenRouter --> debug
```

All session writes go through **session.Dir** (or equivalent) from the TUI layer.

---

## Quick reference

| Concept | Where it lives |
|--------|----------------|
| Model IDs, pricing, round names | `internal/config/` |
| Prompts (personas, rounds, discovery) | `internal/prompts/` |
| OpenRouter client + API interface | `internal/openrouter/` |
| Tools (search, calculate, recall), executor, KB | `internal/debate/` |
| Session I/O, resume, Dir writes | `internal/session/` |
| TUI phases, Model, Cmds, messages | `internal/tui/` |
| Entrypoint, Cobra flags | `cmd/warroom/` |
