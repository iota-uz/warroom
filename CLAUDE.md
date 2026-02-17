# War Room — Instructions for coding agents

**Repository:** [github.com/iota-uz/warroom](https://github.com/iota-uz/warroom). Push and open PRs to this repo only.

## What this project is

**War Room** is a Go CLI that runs a structured multi-LLM debate. Six frontier models (DeepSeek, Kimi, GPT, Opus, Gemini, Grok) argue over six rounds (research → pitch → challenge → convergence → synthesis → vote). The app is a Bubble Tea TUI; it calls OpenRouter with the [go-openai](https://github.com/sashabaranov/go-openai) client (BaseURL: `https://openrouter.ai/api/v1`). Output is written to timestamped session dirs under `sessions/`.

## Layout

- **`cmd/warroom/`** — Entrypoint; Cobra CLI (`--topic-file`, `--no-discovery`, `--resume`). Subcommands: `warroom stdio` (JSON-RPC server for Electron).
- **`internal/config/`** — Model IDs, pricing, native search flags, env (e.g. `OPENROUTER_API_KEY`).
- **`internal/openrouter/`** — OpenRouter client (go-openai + custom transport for headers), `Call`, `CallWithTools`, `CallWithResponseFormat`; token/cost tracking.
- **`internal/jsonrpc/`** — JSON-RPC 2.0 stdio server for Electron IPC. Newline-delimited JSON protocol.
- **`internal/prompts/`** — All prompt text (infra, tools, personas, discovery, round 0/1/5 system and user prompts); parity with the original Python prompts.
- **`internal/debate/`** — Tools (warroom_search, calculate, warroom_recall), executor, knowledge base, anonymizer (codenames), cost tracker.
- **`internal/session/`** — Session I/O: topic, discovery, round outputs, summaries, anonymization map, verdict, cost report, knowledge base JSON, debug logs; `LoadState` for resume.
- **`internal/tui/`** — Bubble Tea app: phases (init → discovery → smoke → round 0..5 → summary/automod → complete), model ordering, API cmd wiring, resume via `LoadResumeCmd` / `SessionLoadedMsg`.
- **`internal/web/`** — HTTP server + WebSocket for `--web` mode. Shared protocol types used by jsonrpc.
- **`electron/`** — Electron desktop app (Forge + Vite + React). Communicates with Go via JSON-RPC over stdio.

## Conventions

- **Go:** Module `github.com/iota-uz/warroom`. Go 1.25+. Build/run via **just** (`just build`, `just test`, `just release`).
- **Lint fixes:** When addressing golangci-lint (or other linter) issues, apply **canonical fixes**—fix the underlying cause and improve the code. Do not patch symptoms (e.g. avoid adding `//nolint` or minimal tweaks that only silence the linter). Prefer proper error handling, clearer control flow, and idiomatic Go.
- **Prompts:** Single source of truth is `internal/prompts/prompts.go`. Keep wording in sync with any external spec (e.g. original Python prompts). **Do NOT list available tools in system prompts** — the OpenAI/OpenRouter API automatically injects tool schemas when tools are registered. System prompts should only contain *usage guidelines* for tools (how to use them, constraints, formatting), not their names, descriptions, or parameter schemas.
- **OpenRouter:** Use the shared client (BaseURL + auth/referer headers). No raw `net/http` calls to the API.
- **Session paths:** Default base is `./sessions` or `$WARROOM_DIR`; each run gets a timestamped subdir.

## Commands

- `just` / `just --list` — List recipes.
- `just build` — Build `./warroom`.
- `just test` — Run tests.
- `just release` — GoReleaser release (use after tagging, e.g. `git tag v1.0.0`).
- `just electron-dev` — Run Electron app in dev mode (builds Go binary first).
- `just electron-bins` — Cross-compile Go binaries for Electron packaging.
- `just electron-make-mac` — Package Electron app for macOS.
- `just electron-make-win` — Package Electron app for Windows.

## Releasing

Tag a version and push; CI runs `just release` (GoReleaser) and publishes to GitHub Releases. Electron builds are triggered by the `electron-release.yml` workflow on tag push.

## Architecture: Electron IPC

The Electron app communicates with the Go backend via **JSON-RPC 2.0 over stdio**:
- Go side: `warroom stdio` command starts the JSON-RPC server reading from stdin, writing to stdout.
- Electron main process: `go-bridge.ts` spawns the Go binary, sends requests on stdin, reads responses/notifications from stdout.
- Renderer: communicates with main process via IPC (`contextBridge`), no direct access to Go.
- Protocol: newline-delimited JSON (one JSON-RPC message per line). Methods: `initialize`, `submitTopic`, `answerUser`, `getConfig`, `listSessions`, `getSession`, `shutdown`. Server sends notifications: `state`, `phaseChange`, `stream`, `askUser`, `roundComplete`, `complete`, `error`.
