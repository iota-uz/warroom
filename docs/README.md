# War Room — Documentation

Visual, low-cognitive-load docs for the codebase. Start here, then follow the links.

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

## Doc index

| Doc | What you’ll see |
|-----|------------------|
| [**Architecture**](architecture.md) | Component diagram, package map, API boundary |
| [**TUI flow**](tui-flow.md) | Phase state machine, init paths, round loop |
| [**Session run**](session-run.md) | Timeline of one run, rounds, models, output layout |
| [**Data flow**](data-flow.md) | CLI → TUI → OpenRouter → session (sequence + ASCII) |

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
