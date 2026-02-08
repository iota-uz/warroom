# War Room v6

Automated multi-LLM strategy debate system. 6 frontier models argue through 6 structured rounds to produce a consensus strategy for any business problem.

## Install

**Homebrew (macOS, one command):**

```bash
brew install iota-uz/warroom/warroom
```

*(Requires the [Homebrew tap](https://github.com/iota-uz/homebrew-warroom) to be set up. After the first release, tap the repo once: `brew tap iota-uz/warroom` then install as above.)*

**Download a binary (macOS & Linux):**

Go to [Releases](https://github.com/iota-uz/warroom2/releases), pick the latest version and the archive for your OS/arch (e.g. `warroom_Darwin_arm64_v1.0.0.tar.gz` for Apple Silicon). Unpack and put `warroom` in your `PATH`.

**From source (with [just](https://github.com/casey/just)):**

```bash
just build    # → ./warroom
just install  # → $HOME/go/bin/warroom
```

Or without just: `go install github.com/iota-uz/warroom2/cmd/warroom@latest`. Ensure `$GOPATH/bin` or `$HOME/go/bin` is in your `PATH`.

## Quick Start

```bash
export OPENROUTER_API_KEY="sk-or-..."
warroom "Your topic"
warroom --topic-file path/to/brief.txt
warroom --resume latest
```

On launch, Opus interviews you to build a detailed brief (3-10 back-and-forth questions about your situation, constraints, resources). Once Opus has enough context, it locks the brief and the 6-round debate begins automatically.

The whole run takes ~2 hours and costs $5-10 on OpenRouter.

## CLI Parameters

```
./warroom [OPTIONS] [TOPIC]
```

| Parameter | Description |
|-----------|-------------|
| `TOPIC` | Free-text topic (positional). Opus will interview you to expand it into a full brief. |
| `--topic "..."` | Same as positional topic, explicit flag form. |
| `--topic-file path` | Load the full debate brief from a text file. Skips the Opus interview entirely. |
| `--no-discovery` | Skip the Opus interview. Uses the topic string as-is. |
| `--resume SESSION` | Resume a crashed/interrupted session. Pass the session folder name (e.g. `20260208_214722`) or `latest`. |

### Examples

```bash
# Interactive — Opus interviews you
./warroom

# One-liner topic — Opus still interviews for details
./warroom "How to get our first 10 enterprise customers"

# Pre-written brief from file — no interview
./warroom --topic-file briefs/eai_situation.txt

# Quick run — topic used as-is, no Opus interview
./warroom --topic "Should we raise a seed round?" --no-discovery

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

Each session creates a timestamped directory under `sessions/`:

```
sessions/20260208_214722/
  topic.txt
  discovery.md / .json
  anonymization_map.json
  round_0_*.txt, round_0_summary.md, round_0.md, ...
  VERDICT.md
  cost_report.md
  knowledge_base.json
  debug/*.jsonl
```

## Build pipeline (justfile)

The project uses [just](https://github.com/casey/just) as the command runner. From the repo root:

| Command | Description |
|--------|-------------|
| `just` or `just --list` | List recipes |
| `just build` | Build `./warroom` |
| `just install` | Install to `$GOPATH/bin` |
| `just test` | Run tests |
| `just vet` | Run go vet |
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

CI installs [just](https://github.com/casey/just) and runs `just release`, which publishes the GitHub Release with binaries for Linux and macOS (amd64 and arm64).

To publish the Homebrew formula to the tap from CI: create the repo `iota-uz/homebrew-warroom`, set `skip_upload: false` under `homebrew:` in `.goreleaser.yaml`, add a repo-scoped PAT as `HOMEBREW_TAP_TOKEN`, and in the workflow set `GITHUB_TOKEN: ${{ secrets.HOMEBREW_TAP_TOKEN }}` so the job can push to both repos.

## Requirements

- Go 1.25+
- [OpenRouter](https://openrouter.ai) API key (all 6 debate models + Sonar Pro + Gemini Flash + Sonnet 4.5)
