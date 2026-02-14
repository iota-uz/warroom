# War Room — Justfile (https://github.com/casey/just)
# Run `just` or `just --list` to see recipes.

# Build the warroom binary (default output: ./warroom)
build:
  go build -o warroom ./cmd/warroom

# Run warroom locally in cheap mode (go run under the hood)
run *args='--cheap':
  WARROOM_DEBUG_PANIC=1 go run ./cmd/warroom {{ args }}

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

# Run eval benchmark (e.g., just eval, just eval --mode all, just eval --scenario-ids 0,1)
eval *args='--benchmark decisions':
  go run ./cmd/eval {{ args }}

# Run eval with all modes (debate + single + voting + judge)
eval-all *args='':
  go run ./cmd/eval --mode all {{ args }}

# Run eval with caching disabled
eval-nocache *args='--benchmark decisions':
  go run ./cmd/eval --cache-dir="" {{ args }}

# Score eval results (e.g., just score .eval/results/decisions_20260101_120000.json)
score path:
  python .eval/scoring/score.py {{ path }}

# Run in web server dev mode (Go manages Vite)
web *args='--cheap':
  go run ./cmd/warroom --web {{ args }}

# Build production binary with embedded web UI
build-web:
  cd web && npm install && npm run build
  rm -rf internal/web/dist
  cp -r web/dist internal/web/dist
  go build -tags embed -o warroom ./cmd/warroom

# --- Electron desktop app ---

# Install Electron app dependencies
electron-install:
  cd electron && pnpm install

# Run Electron app in dev mode (requires `just build` first for Go binary)
electron-dev: build electron-install
  cd electron && pnpm start

# Cross-compile Go binaries for Electron packaging
electron-bins:
  GOOS=darwin GOARCH=arm64 go build -o electron/resources/bin/darwin-arm64/warroom ./cmd/warroom
  GOOS=darwin GOARCH=amd64 go build -o electron/resources/bin/darwin-amd64/warroom ./cmd/warroom
  mkdir -p electron/resources/bin/darwin-universal
  lipo -create -output electron/resources/bin/darwin-universal/warroom \
    electron/resources/bin/darwin-arm64/warroom electron/resources/bin/darwin-amd64/warroom
  GOOS=windows GOARCH=amd64 go build -o electron/resources/bin/windows-amd64/warroom.exe ./cmd/warroom

# Package Electron app (macOS)
electron-make-mac: electron-bins electron-install
  cd electron && pnpm run make -- --platform darwin

# Package Electron app (Windows)
electron-make-win: electron-install
  GOOS=windows GOARCH=amd64 go build -o electron/resources/bin/windows-amd64/warroom.exe ./cmd/warroom
  cd electron && pnpm run make -- --platform win32

# Publish Electron app to GitHub Releases
electron-publish: electron-bins electron-install
  cd electron && pnpm run publish

# Remove build artifacts
clean:
  rm -f warroom
  rm -rf dist
  rm -rf web/dist web/node_modules
  rm -rf electron/resources/bin electron/out electron/node_modules

# Default: show recipes
default:
  @just --list
