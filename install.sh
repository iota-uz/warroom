#!/usr/bin/env bash
set -euo pipefail

OWNER="iota-uz"
REPO="warroom2"
BINARY_NAME="warroom"
INSTALL_PATH="${INSTALL_PATH:-/usr/local/bin/$BINARY_NAME}"
TMP_DIR=$(mktemp -d)
cleanup() { rm -rf "$TMP_DIR"; }
trap cleanup EXIT

echo "Fetching latest release info..."
LATEST=$(curl -s "https://api.github.com/repos/$OWNER/$REPO/releases/latest")
TAG=$(echo "$LATEST" | grep '"tag_name"' | sed -E 's/.*"([^"]+)".*/\1/')
echo "Latest version: $TAG"

# Detect OS and arch for asset selection
OS=$(uname -s)
ARCH=$(uname -m)
case "$OS" in
  Darwin)
    ASSET_PATTERN="darwin_all"
    ;;
  Linux)
    case "$ARCH" in
      x86_64|amd64) ASSET_PATTERN="linux_amd64" ;;
      aarch64|arm64) ASSET_PATTERN="linux_arm64" ;;
      *)
        echo "Error: Unsupported Linux arch: $ARCH"
        exit 1
        ;;
    esac
    ;;
  *)
    echo "Error: Unsupported OS: $OS"
    exit 1
    ;;
esac

# Download checksums
curl -sL -o "$TMP_DIR/checksums.txt" "https://github.com/$OWNER/$REPO/releases/download/$TAG/checksums.txt"
ASSET=$(grep -i "$ASSET_PATTERN" "$TMP_DIR/checksums.txt" | awk '{print $2}')
if [ -z "$ASSET" ]; then
  echo "Error: No asset found for $ASSET_PATTERN. Check https://github.com/$OWNER/$REPO/releases"
  exit 1
fi

ASSET_URL="https://github.com/$OWNER/$REPO/releases/download/$TAG/$ASSET"
echo "Downloading $ASSET..."
curl -sL -o "$TMP_DIR/$ASSET" "$ASSET_URL"

echo "Verifying checksum..."
if command -v sha256sum >/dev/null 2>&1; then
  ( cd "$TMP_DIR" && grep -F "$ASSET" checksums.txt | sha256sum -c - )
else
  ( cd "$TMP_DIR" && grep -F "$ASSET" checksums.txt | shasum -a 256 -c - )
fi

echo "Extracting..."
tar -xzf "$TMP_DIR/$ASSET" -C "$TMP_DIR"
BINARY_PATH=$(find "$TMP_DIR" -name "$BINARY_NAME" -type f -executable 2>/dev/null | head -n1)
if [ -z "$BINARY_PATH" ]; then
  echo "Error: Binary not found in archive."
  exit 1
fi

echo "Installing to $INSTALL_PATH..."
if mv "$BINARY_PATH" "$INSTALL_PATH" 2>/dev/null; then
  chmod +x "$INSTALL_PATH"
else
  echo "Permission denied; retrying with sudo..."
  sudo mv "$BINARY_PATH" "$INSTALL_PATH"
  sudo chmod +x "$INSTALL_PATH"
fi

echo "$BINARY_NAME $TAG installed successfully!"
echo "Run: $BINARY_NAME --help"
