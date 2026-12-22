#!/bin/sh
set -e

REPO="hayamiz/catscope"

# Determine install directory (priority: env var > root > XDG_BIN_HOME > ~/bin)
if [ -n "$CATSCOPE_INSTALL_DIR" ]; then
  INSTALL_DIR="$CATSCOPE_INSTALL_DIR"
elif [ "$(id -u)" -eq 0 ]; then
  INSTALL_DIR="/usr/local/bin"
elif [ -n "$XDG_BIN_HOME" ]; then
  INSTALL_DIR="$XDG_BIN_HOME"
else
  INSTALL_DIR="$HOME/bin"
fi

# Detect platform. Only linux/amd64 binaries are built and published.
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

if [ "$OS" != "linux" ] || [ "$ARCH" != "x86_64" ]; then
  echo "Error: unsupported platform: ${OS}/${ARCH}" >&2
  echo "Prebuilt binaries are published only for linux/amd64 (x86_64)." >&2
  echo "Build from source instead (requires Go):" >&2
  echo "  git clone https://github.com/${REPO}.git && cd catscope && go build -o catscope ." >&2
  exit 1
fi

BINARY="catscope-linux-amd64"
BASE_URL="https://github.com/${REPO}/releases/latest/download"

# fetch URL OUTPUT: download with curl or wget
fetch() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$1" -o "$2"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$2" "$1"
  else
    echo "Error: curl or wget is required" >&2
    exit 1
  fi
}

# sha256_of FILE: print the SHA-256 hash, or nothing if no tool is available
sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | cut -d ' ' -f 1
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | cut -d ' ' -f 1
  fi
}

echo "Installing catscope to ${INSTALL_DIR}/catscope ..."

mkdir -p "$INSTALL_DIR"

# Download into a temporary file next to the destination so that the final
# mv is an atomic rename on the same filesystem.
TMP_BIN="$(mktemp "${INSTALL_DIR}/.catscope.XXXXXX")"
TMP_SUMS="$(mktemp "${INSTALL_DIR}/.catscope-sums.XXXXXX")"
trap 'rm -f "$TMP_BIN" "$TMP_SUMS"' EXIT INT TERM HUP

fetch "${BASE_URL}/${BINARY}" "$TMP_BIN"

# Verify the checksum published with the release (SHA256SUMS)
if [ -z "$(sha256_of "$TMP_BIN")" ]; then
  echo "WARNING: neither sha256sum nor shasum found; skipping checksum verification." >&2
elif ! fetch "${BASE_URL}/SHA256SUMS" "$TMP_SUMS" 2>/dev/null; then
  echo "WARNING: could not download SHA256SUMS (releases before v2.5.0 do not have it); skipping checksum verification." >&2
else
  EXPECTED="$(awk -v f="$BINARY" '$2 == f || $2 == "*" f { print $1; exit }' "$TMP_SUMS")"
  ACTUAL="$(sha256_of "$TMP_BIN")"
  if [ -z "$EXPECTED" ]; then
    echo "WARNING: SHA256SUMS has no entry for ${BINARY}; skipping checksum verification." >&2
  elif [ "$EXPECTED" != "$ACTUAL" ]; then
    echo "Error: checksum mismatch for ${BINARY}" >&2
    echo "  expected: ${EXPECTED}" >&2
    echo "  actual:   ${ACTUAL}" >&2
    echo "The existing installation was left untouched." >&2
    exit 1
  else
    echo "Checksum verified (SHA-256)."
  fi
fi

chmod 755 "$TMP_BIN"
# mv replaces the file by rename, which works even if the old binary is running
mv -f "$TMP_BIN" "${INSTALL_DIR}/catscope"

echo "Installed: ${INSTALL_DIR}/catscope"
"${INSTALL_DIR}/catscope" --version

# Check PATH
case ":$PATH:" in
  *":${INSTALL_DIR}:"*) ;;
  *) echo "WARNING: ${INSTALL_DIR} is not in your PATH. Add it to use catscope from anywhere." ;;
esac
