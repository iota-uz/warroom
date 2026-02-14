# War Room

Automated multi-LLM decision room. Six frontier models collaborate in a single shared chat, ask clarifying questions, research, and cast hidden final ballots.

**Repository:** [github.com/iota-uz/warroom](https://github.com/iota-uz/warroom)

## Install

**One-line install (macOS & Linux):**

```bash
curl -fsSL https://raw.githubusercontent.com/iota-uz/warroom/main/install.sh | bash
```

Installs the latest release to `/usr/local/bin/warroom` (override with `INSTALL_PATH=/path/to/bin curl -fsSL ...`). Uses SHA256 checksums from the release.

**Download a binary manually:**

Go to [Releases](https://github.com/iota-uz/warroom/releases), pick the latest version and the archive for your OS (e.g. `warroom_Darwin_all_*` for macOS universal, `warroom_Linux_amd64_*` or `warroom_Linux_arm64_*` for Linux). Unpack and put `warroom` in your `PATH`.

**From source:** See [docs/development.md](docs/development.md).

## Quick Start

```bash
warroom
warroom --topic-file path/to/brief.txt
warroom --resume latest
```

If `OPENROUTER_API_KEY` is not set, the TUI will prompt you once and can store it in your system keychain (macOS Keychain). Enter your mission or topic in the TUI (or load it from `--topic-file`). The chat room starts immediately.

A full run is about 2 hours and typically costs $5–10 on OpenRouter.

## CLI

| Parameter | Description |
|-----------|-------------|
| `--topic-file path` | Load the topic/brief from a file. |
| `--preset MODE` | Debate mode: `strategy` (default), `creative`, `lifestyle`, or `polymarket`. Each preset changes personas, round names, prompts, and vote format while the core engine stays the same. |
| `--resume SESSION` | Resume a session. Use the session folder name (e.g. `20260208_214722`) or `latest`. Preset is restored automatically. |

Topic is always entered in the TUI or loaded from a file; there is no topic argument.

**Examples:**

```bash
./warroom                                    # Interactive: topic in TUI
./warroom --preset creative                  # Creative mode (art, writing, ideas)
./warroom --preset lifestyle                 # Lifestyle mode (life choices, career, values)
./warroom --preset polymarket                # Prediction market analysis with live Polymarket data
./warroom --topic-file briefs/eai.txt        # Pre-written topic/brief
./warroom --resume latest                    # Resume last session
./warroom --resume 20260208_214722            # Resume by folder name
```

## How a session runs

1. Session starts immediately from your topic.
2. Six equal agents take sequential turns in one shared room.
3. Agents can use `ask_user`, `calculate`, `transcript_search`, and `start_vote`.
4. If any agent calls `ask_user`, the room pauses until you answer.
5. Voting starts when all six signal intent with `start_vote`, or when you force vote.
6. Ballots are collected privately, revealed together, and tallied by confidence-weighted majority.

## Models & personas

| Short name | Model | Persona | Research angle |
|------------|-------|---------|----------------|
| deepseek | DeepSeek V3.2 | Devil's Advocate | Costs & tradeoffs |
| kimi | Kimi K2.5 | Operator | Operational requirements |
| gpt | GPT 5.2 | Strategist | Implementation paths |
| opus | Claude Opus 4.6 | Risk Analyst | Risks & failure modes |
| gemini | Gemini 3 Pro | Researcher | Landscape & precedents |
| grok | Grok 4 | Provocateur | Contrarian angles |

**Features:** Anonymization (pseudonyms only), transcript-first persistence (`chat_v2`), deterministic running anchor notes, and shared tool access across all six agents.

## Presets

Presets change the debate's "skin" — personas, round names, prompts, and vote format — while the core 6-model engine stays identical.

| Preset | Use case | Rounds |
|--------|----------|--------|
| `strategy` (default) | Business, capital allocation, GTM | Research → Pitch → Challenge → Converge → Synthesize → Final Vote |
| `creative` | Art, writing, ideas, design | Explore → Inspire → Critique → Fuse → Refine → Decide |
| `lifestyle` | Life choices, career, values | Discover → Propose → Stress-Test → Harmonize → Crystallize → Commit |
| `polymarket` | Prediction markets, portfolio construction | Market Scan → Thesis → Challenge → Convergence → Portfolio → Final Call |

### Polymarket preset

`--preset polymarket` connects to the [Polymarket](https://polymarket.com) Gamma API for live market data and uses BET/PASS vote labels.

## Output

Each session gets a directory under `sessions/` (or `$WARROOM_DIR` if set):

```
sessions/<session-id>/
  session.json   # schema: chat_v2
```

## Requirements

- [OpenRouter](https://openrouter.ai) API key

---

**Contributing / developing:** See [docs/development.md](docs/development.md) and [docs/README.md](docs/README.md).
