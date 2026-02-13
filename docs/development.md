# Development

Building, testing, and releasing War Room from source.

## Prerequisites

- **Go 1.25+**
- **[just](https://github.com/casey/just)** — command runner (`brew install just` on macOS)
- **OpenRouter API key** for live runs (set `OPENROUTER_API_KEY`)

## Build and run

```bash
just build          # compile → ./warroom
just run            # go run (no binary)
just install        # install to $GOPATH/bin
```

Without just:

```bash
go install github.com/iota-uz/warroom/cmd/warroom@latest
```

## Test and lint

```bash
just test           # run all tests
just vet            # go vet
just lint           # golangci-lint (auto-installs to .bin/ if missing)
```

## All Justfile recipes

| Command | What it does |
|---------|-------------|
| `just build` | Compile `./warroom` binary |
| `just run` | Run without compiling (`go run`) |
| `just install` | Install to `$GOPATH/bin` |
| `just test` | Run tests |
| `just vet` | Run `go vet` |
| `just lint` | Run golangci-lint |
| `just deps` | Tidy and download modules |
| `just release-snapshot` | Local test build (no tag needed) |
| `just release` | Full release (requires git tag) |
| `just clean` | Remove binary and `dist/` |

## Releasing

Tag and push — CI handles the rest:

```bash
git tag v1.0.0
git push --tags
```

GoReleaser builds binaries for Linux (amd64, arm64) and macOS (universal), then publishes to GitHub Releases. The `install.sh` script in the repo root points users at the latest release.

## Project layout

```
cmd/warroom/          CLI entrypoint (Cobra)
internal/
  config/             Model IDs, pricing, speaking orders, personas
  openrouter/         OpenRouter API client (go-openai + custom transport)
  prompts/            All prompt text (personas, round instructions, discovery)
  prompt/             Prompt pipeline and builder (assembles prompts from state)
  debate/             Debate engine — runner, steps, tools, KB, anonymizer, cost
  session/            Session I/O — read/write topic, rounds, verdict, debug logs
  tui/                Bubble Tea TUI — phases, model, view, messages
  sim/                Simulation testing framework
```

## For coding agents

See [CLAUDE.md](../CLAUDE.md) for conventions, lint rules, and simulation testing details.
