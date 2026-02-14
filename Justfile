# War Room — Justfile (https://github.com/casey/just)
# Run `just` or `just --list` to see recipes.

# Build the warroom binary (default output: ./warroom)
build:
  go build -o warroom ./cmd/warroom

# Run warroom locally in cheap mode (go run under the hood)
run *args='--cheap':
  go run ./cmd/warroom {{ args }}

# Install the binary to $GOPATH/bin or $HOME/go/bin
install:
  go install ./cmd/warroom

# Run tests
test:
  go test ./...

# Run go vet
vet:
  go vet ./...

# Project-local tools dir (version pinned in go.mod via tools/tools.go)
bindir := ".bin"

# Install golangci-lint into .bin/ (local to this project)
install-lint:
  GOBIN="{{ justfile_directory() / bindir }}" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint

# Run golangci-lint (installs to .bin/ if needed, then runs)
lint: install-lint
  "{{ justfile_directory() / bindir }}/golangci-lint" run ./...

# Tidy and download dependencies
deps:
  go mod tidy
  go mod download

# Verify GoReleaser config (requires: brew install goreleaser/tap/goreleaser)
goreleaser-check:
  goreleaser check

# Create a snapshot release (no git tag; outputs to dist/)
release-snapshot:
  goreleaser release --snapshot --clean

# Create a real release (requires git tag e.g. v1.0.0; publishes to GitHub Releases)
# Usage: git tag v1.0.0 && just release
release:
  goreleaser release --clean

# Run simulation tests (all seeds, zero faults)
sim:
  go test ./internal/sim/ -v -run TestSimulation -count=1 -timeout 120s

# Run view safety and property tests (View() called every step, no panics, correct content)
sim-view:
  go test ./internal/sim/ -v -run TestSimulation_View -count=1 -timeout 60s

# Run swarm fault-injection simulation tests
sim-swarm:
  go test ./internal/sim/ -v -run TestSimulation_SwarmFaults_NoStuck -count=1 -timeout 120s

# Run liveness-mode core-quorum simulation tests
sim-liveness:
  go test ./internal/sim/ -v -run TestSimulation_LivenessMode_CoreQuorumCompletes -count=1 -timeout 120s

# Run a single simulation with a specific seed (e.g., just sim-seed 42)
sim-seed seed:
  go test ./internal/sim/ -v -run "TestSimulation_ZeroFaults_MultipleSeeds/seed_{{seed}}" -count=1 -timeout 30s

# Update golden snapshot files (run after intentional view changes)
sim-update-snapshots:
  go test ./internal/sim/ -v -run TestSimulation_ViewSnapshots -count=1 -timeout 30s -update

# Record a debate to a cassette file (e.g., just record cassettes/demo.jsonl)
record path *args='--cheap':
  go run ./cmd/warroom --record {{ path }} {{ args }}

# Replay a cassette interactively (e.g., just replay cassettes/demo.jsonl)
replay path *args='':
  go run ./cmd/warroom --replay {{ path }} {{ args }}

# Replay a cassette headless — print view snapshots (e.g., just replay-headless cassettes/demo.jsonl)
replay-headless path *args='':
  go run ./cmd/warroom --replay {{ path }} --headless {{ args }}

# Run eval benchmark (e.g., just eval, just eval --question-ids 0,1)
eval *args='--benchmark warroom':
  go run ./cmd/eval {{ args }}

# Run eval with caching disabled
eval-nocache *args='--benchmark warroom':
  go run ./cmd/eval --cache-dir="" {{ args }}

# Score eval results (e.g., just score .eval/results/warroom_20260101_120000.json)
score path:
  uv run --with-requirements .eval/requirements.txt python .eval/scoring/score.py {{ path }}

# Curate the warroom eval dataset (run once, commit output)
eval-curate:
  uv run --with-requirements .eval/requirements.txt python .eval/scripts/curate_warroom.py

# Build the warroom-server binary for Electron
build-server:
  go build -o warroom-server ./cmd/warroom-server

# Install Electron dependencies
electron-deps:
  cd electron && npm install

# Run the Electron app in development (builds server first)
electron: build-server electron-deps
  cd electron && npm start

# Build the Electron app for distribution (macOS DMG)
electron-build: build-server electron-deps
  cd electron && npm run build

# Remove build artifacts
clean:
  rm -f warroom warroom-server
  rm -rf dist electron/dist electron/node_modules

# Default: show recipes
default:
  @just --list
