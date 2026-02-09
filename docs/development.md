# Development

Instructions for building, testing, and releasing War Room from source.

## Requirements

- **Go 1.25+**
- **[just](https://github.com/casey/just)** — command runner (optional but used for all recipes below)
- [OpenRouter](https://openrouter.ai) API key for live runs (see main README)

Install just: `brew install just` (macOS), or see [just.systems](https://just.systems).

## Building from source

With the project [Justfile](https://github.com/casey/just):

```bash
just build    # → ./warroom
just install  # → $GOPATH/bin or $HOME/go/bin
```

Without just:

```bash
go install github.com/iota-uz/warroom2/cmd/warroom@latest
```

Ensure `$GOPATH/bin` or `$HOME/go/bin` is in your `PATH`.

## Justfile recipes

From the repo root:

| Command | Description |
|--------|-------------|
| `just` or `just --list` | List recipes |
| `just build` | Build `./warroom` |
| `just run` | Run without building (`go run ./cmd/warroom`) |
| `just install` | Install to `$GOPATH/bin` or `$HOME/go/bin` |
| `just test` | Run tests |
| `just vet` | Run go vet |
| `just lint` | Run golangci-lint (installs to `.bin/` if needed) |
| `just deps` | Tidy and download modules |
| `just release-snapshot` | Local snapshot build (no tag, outputs to `dist/`) |
| `just release` | Create release (requires git tag; publishes to GitHub Releases) |
| `just clean` | Remove binary and `dist/` |

## Releasing

Releases are built via **GoReleaser** and GitHub Actions. Pushing a version tag runs the release workflow:

```bash
git tag v1.0.0
git push --tags
```

CI runs `just release`, which publishes the GitHub Release with binaries for Linux (amd64, arm64) and macOS (universal). The one-line install script (`install.sh`) in the repo root points users at the latest release.

## For coding agents

- **[AGENTS.md](../AGENTS.md)** — Repository and layout, conventions, commands.
- **[CLAUDE.md](../CLAUDE.md)** — Extended instructions including simulation testing and I/O abstractions.
