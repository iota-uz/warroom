# War Room — justfile (https://github.com/casey/just)
# Run `just` or `just --list` to see recipes.

# Build the warroom binary (default output: ./warroom)
build:
  go build -o warroom ./cmd/warroom

# Run warroom locally without building (go run under the hood)
run:
  go run ./cmd/warroom

# Install the binary to $GOPATH/bin or $HOME/go/bin
install:
  go install ./cmd/warroom

# Run tests
test:
  go test ./...

# Run go vet
vet:
  go vet ./...

# Run golangci-lint (install with: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest)
lint:
  golangci-lint run ./...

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

# Remove build artifacts
clean:
  rm -f warroom
  rm -rf dist

# Default: show recipes
default:
  @just --list
