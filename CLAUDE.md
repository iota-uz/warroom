# War Room — Instructions for coding agents

**Repository:** [github.com/iota-uz/warroom2](https://github.com/iota-uz/warroom2). Push and open PRs to this repo only.

## What this project is

**War Room** is a Go CLI that runs a structured multi-LLM debate. Six frontier models (DeepSeek, Kimi, GPT, Opus, Gemini, Grok) argue over six rounds (research → pitch → challenge → convergence → synthesis → vote). The app is a Bubble Tea TUI; it calls OpenRouter with the [go-openai](https://github.com/sashabaranov/go-openai) client (BaseURL: `https://openrouter.ai/api/v1`). Output is written to timestamped session dirs under `sessions/`.

## Layout

- **`cmd/warroom/`** — Entrypoint; Cobra CLI (`--topic-file`, `--no-discovery`, `--resume`). Topic is entered in the TUI.
- **`internal/config/`** — Model IDs, pricing, native search flags, env (e.g. `OPENROUTER_API_KEY`).
- **`internal/openrouter/`** — OpenRouter client (go-openai + custom transport for headers), `Call`, `CallWithTools`, `CallWithResponseFormat`; token/cost tracking.
- **`internal/prompts/`** — All prompt text (infra, tools, personas, discovery, round 0/1/5 system and user prompts); parity with the original Python prompts.
- **`internal/debate/`** — Tools (warroom_search, calculate, warroom_recall), executor, knowledge base, anonymizer (codenames), cost tracker.
- **`internal/session/`** — Session I/O: topic, discovery, round outputs, summaries, anonymization map, verdict, cost report, knowledge base JSON, debug logs; `LoadState` for resume. Uses `sim.FS` / `sim.Clock` interfaces — no direct `os.*` calls.
- **`internal/tui/`** — Bubble Tea app: phases (init → discovery → smoke → round 0..5 → summary/automod → complete), model ordering, API cmd wiring, resume via `LoadResumeCmd` / `SessionLoadedMsg`. Model holds `*sim.Env` for all I/O.
- **`internal/sim/`** — Deterministic simulation testing (TigerBeetle-style). Environment abstractions (`Env`, `FS`, `Clock`), in-memory filesystem (`MemFS`), scripted LLM responses (`ScriptedAPI`), fault injection (`FaultyAPI`, `FaultyFS`), property-based invariant checking, and a simulation runner that drives the full Bubble Tea state machine.

## Conventions

- **Go:** Module `github.com/iota-uz/warroom2`. Go 1.25+. Build/run via **just** (`just build`, `just test`, `just release`).
- **Lint fixes:** When addressing golangci-lint (or other linter) issues, apply **canonical fixes**—fix the underlying cause and improve the code. Do not patch symptoms (e.g. avoid adding `//nolint` or minimal tweaks that only silence the linter). Prefer proper error handling, clearer control flow, and idiomatic Go.
- **No direct I/O in business logic:** All external I/O (filesystem, time, env vars, randomness) goes through `*sim.Env` on the TUI Model. Use `m.Env.FS`, `m.Env.Clock`, `m.Env.Getenv`, `m.Env.Rand` — never `os.*`, `time.Now()`, or `os.Getenv` directly. Session `Dir` struct holds `FS` and `Clock` for the same reason.
- **Prompts:** Single source of truth is `internal/prompts/prompts.go`. Keep wording in sync with any external spec (e.g. original Python prompts). **Do NOT list available tools in system prompts** — the OpenAI/OpenRouter API automatically injects tool schemas when tools are registered. System prompts should only contain *usage guidelines* for tools (how to use them, constraints, formatting), not their names, descriptions, or parameter schemas.
- **OpenRouter:** Use the shared client (BaseURL + auth/referer headers). No raw `net/http` calls to the API.
- **Session paths:** Default base is `./sessions` or `$WARROOM_DIR`; each run gets a timestamped subdir.

## Commands

- `just` / `just --list` — List recipes.
- `just build` — Build `./warroom`.
- `just test` — Run tests.
- `just sim` — Run simulation tests (100 seeds, zero faults, property checks).
- `just sim-seed SEED` — Run a single simulation with a specific seed for debugging.
- `just release` — GoReleaser release (use after tagging, e.g. `git tag v1.0.0`).

## Simulation Testing

The project uses **deterministic simulation testing** (inspired by TigerBeetle's VOPR) to verify the entire debate state machine without any real I/O or LLM calls.

### How it works

All I/O is abstracted behind injectable interfaces in `internal/sim/`:

| Abstraction | Production | Simulation |
|---|---|---|
| LLM API | `openrouter.LiveAPI` | `sim.ScriptedAPI` — pre-queued deterministic responses |
| Filesystem | `sim.OSFS` | `sim.MemFS` — in-memory `map[string][]byte` |
| Clock | `sim.WallClock` | `sim.FixedClock` — deterministic time |
| Env vars | `os.Getenv` | Custom `func(string) string` |
| Randomness | Global `rand` | Seeded `rand.New(rand.NewSource(seed))` |

The simulation runner (`sim.RunSimulation`) drives the real Bubble Tea `Model.Update()` loop by executing `tea.Cmd` closures and feeding resulting messages back — exactly like Bubble Tea does, but without a terminal. After every state transition, **safety properties** are checked (valid phase, round bounds, discovery turn cap, etc.). At simulation end, **liveness properties** are checked (terminal state reached, all rounds completed, no infinite loops).

### Fault injection

`sim.FaultyAPI` and `sim.FaultyFS` wrap the scripted implementations to inject transient errors at configurable rates: API errors, empty responses, malformed tool call arguments, filesystem read/write failures. Fault rates are derived from the seed ("swarm testing") to maximize coverage across runs.

### Key invariants

**Safety (after every `Update`):** valid phase constant, round in [0,5], result counts within speaking order bounds, discovery turns ≤ cap, error phase has non-nil Err.

**Liveness (at simulation end):** reaches terminal state, terminates within step limit, zero faults → complete, complete → all 6 rounds have expected speaker count.

### Adding new features

When adding new phases, I/O operations, or state transitions:
1. Route all I/O through `*sim.Env` — never call `os.*`, `time.Now()`, etc. directly
2. Add scripted responses to `ScriptedAPI` for the new behavior
3. Update `ValidPhases` in `properties.go` if adding a new phase
4. Add safety/liveness invariants for the new state
5. Run `just sim` to verify no violations

## Releasing

Tag a version and push; CI runs `just release` (GoReleaser) and publishes to GitHub Releases. See README "Releasing" and "Build pipeline (justfile)".
