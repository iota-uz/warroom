# War Room

War Room is a CLI for a single-room, six-agent LLM debate.

## What happens when you run it

```bash
warroom
```

1. You submit a topic.
2. Six agents take turns in one shared chat room.
3. Agents can ask you questions, calculate, and search the full transcript.
4. Voting begins on unanimous `start_vote` intent (or user force-vote).
5. Ballots are hidden until reveal, then confidence-weighted majority decides.

## CLI flags

```bash
warroom
warroom --topic-file brief.md
warroom --resume latest
warroom --preset strategy|creative|lifestyle|polymarket
```

## Session output

Sessions are persisted as transcript-first `chat_v2` records in `sessions/<session-id>/session.json`.

## Docs

- **[How it works](flow.md)** — high-level runtime flow
- **[Development](development.md)** — build/test/release instructions
