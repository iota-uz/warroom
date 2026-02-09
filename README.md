# War Room v6

Automated multi-LLM strategy debate system. 6 frontier models argue through 6 structured rounds to produce a consensus strategy for any business problem.

**Repository:** [github.com/iota-uz/warroom2](https://github.com/iota-uz/warroom2) — clone, open issues, and open PRs here.

## Install

**One-line install (macOS & Linux):**

```bash
curl -fsSL https://raw.githubusercontent.com/iota-uz/warroom2/main/install.sh | bash
```

Installs the latest release to `/usr/local/bin/warroom` (override with `INSTALL_PATH=/path/to/bin curl -fsSL ...`). Uses SHA256 checksums from the release.

**Download a binary manually:**

Go to [Releases](https://github.com/iota-uz/warroom2/releases), pick the latest version and the archive for your OS (e.g. `warroom_Darwin_all_*` for macOS universal, `warroom_Linux_amd64_*` or `warroom_Linux_arm64_*` for Linux). Unpack and put `warroom` in your `PATH`.

**From source (with [just](https://github.com/casey/just) and the project Justfile):**

```bash
just build    # → ./warroom
just install  # → $GOPATH/bin or $HOME/go/bin
```

Or without just: `go install github.com/iota-uz/warroom2/cmd/warroom@latest`. Ensure `$GOPATH/bin` or `$HOME/go/bin` is in your `PATH`.

## Quick Start

```bash
warroom
warroom --topic-file path/to/brief.txt
warroom --resume latest
```

If `OPENROUTER_API_KEY` is not set, the TUI will prompt you once and store it in your system keychain (macOS Keychain). You then enter your mission or topic in the TUI. Opus uses that to build a detailed brief (or you can skip discovery with `--no-discovery` and use the topic as-is). Once the brief is locked, the 6-round debate begins automatically.

The whole run takes ~2 hours and costs $5-10 on OpenRouter.

## CLI Parameters

```
./warroom [OPTIONS]
```

The topic or mission is always entered in the TUI (or loaded from a file). There is no topic CLI argument.

| Parameter | Description |
|-----------|-------------|
| `--topic-file path` | Load the full debate brief from a text file. Skips the topic prompt and Opus interview. |
| `--no-discovery` | After you enter the topic in the TUI, use it as-is and skip the Opus interview. |
| `--resume SESSION` | Resume a crashed/interrupted session. Pass the session folder name (e.g. `20260208_214722`) or `latest`. |

### Examples

```bash
# Interactive — enter topic in TUI, then Opus builds the brief
./warroom

# Pre-written brief from file — no topic prompt, no interview
./warroom --topic-file briefs/eai_situation.txt

# Enter topic in TUI, then use as-is (no Opus interview)
./warroom --no-discovery

# Resume a crashed session
./warroom --resume latest
./warroom --resume 20260208_214722
```

## How a Session Runs

```
1. BRIEFING        Opus interviews you (3-10 turns) to build the debate brief
2. SMOKE TEST      Quick API call to verify models are reachable
3. R0: RESEARCH    Each model researches its assigned angle with web search
4. R1: PITCH       Each model proposes a full strategy (800+ words, EV calcs)
5. R2: CHALLENGE   Models attack each other's proposals with evidence
6. R3: CONVERGENCE Models merge winning ideas, kill dead proposals
7. R4: SYNTHESIS   GPT + Opus write the final consolidated plan
8. R5: VOTE        All 6 models vote YES/NO with confidence scores (0-100)
9. VERDICT         Confidence-weighted tally → VERDICT.md with action plan
```

## Architecture

### Models & Personas

| Short Name | Model | Persona | Research Assignment |
|------------|-------|---------|-------------------|
| `deepseek` | DeepSeek V3.2 | The Devil's Advocate | Costs & Tradeoffs |
| `kimi` | Kimi K2.5 | The Operator | Operational Requirements |
| `gpt` | GPT 5.2 | The Strategist | Implementation Paths |
| `opus` | Claude Opus 4.6 | The Risk Analyst | Risks & Failure Modes |
| `gemini` | Gemini 3 Pro | The Researcher | Landscape & Precedents |
| `grok` | Grok 4 | The Provocateur | Contrarian Angles |

**Supporting models:** Gemini Flash (auto-moderator), Sonnet 4.5 (round summarizer), Perplexity Sonar Pro (web search broker).

### Key Features

- **Anonymization**: Models see codenames (Alpha–Zeta), not real model names.
- **Hybrid search**: GPT/Opus/Grok use native web search; DeepSeek/Kimi/Gemini use Sonar Pro via broker.
- **Knowledge base**: Shared research cache for repeated queries.
- **Progressive summarization**: Sonnet 4.5 compresses each round.
- **Tool calling**: `warroom_search`, `calculate`, `warroom_recall` — agentic loop with nudge recovery.
- **Debug logging**: JSONL per API call (tokens, costs, tool calls).

## Output

Each session creates a timestamped directory under `sessions/` (or `$WARROOM_DIR` if set):

```
sessions/20260208_214722/
  topic.txt
  discovery.md, discovery.json
  anonymization_map.json, anonymization_map.md
  round_0.json, round_0.md, round_0_<model>.txt, round_0_summary.md, ...
  VERDICT.md
  cost_report.md
  knowledge_base.json
  debug/round_*.jsonl
```

## Build pipeline (Justfile)

The project uses [just](https://github.com/casey/just) as the command runner. From the repo root:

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

Install just: `brew install just` (macOS), or see [just.systems](https://just.systems).

## Releasing

Releases are built via `just release` (GoReleaser) and GitHub Actions. Pushing a version tag runs the release workflow:

```bash
git tag v1.0.0
git push --tags
```

CI installs [just](https://github.com/casey/just) and runs `just release`, which publishes the GitHub Release with binaries for Linux (amd64, arm64) and macOS (universal binary). The `install.sh` script in the repo root is used for the one-line install (`curl -fsSL ... | bash`).

## Requirements

- Go 1.25+
- [OpenRouter](https://openrouter.ai) API key (all 6 debate models + Sonar Pro + Gemini Flash + Sonnet 4.5)
