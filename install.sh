#!/usr/bin/env sh
# samo installer — downloads the latest release binary for the current OS/arch.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/csgurulabs/samo/main/install.sh | sh
#
# Environment:
#   SAMO_VERSION   — release tag to install (default: latest, e.g. v0.2.0)
#   SAMO_INSTALL   — install directory (default: /usr/local/bin, fallback: $HOME/.local/bin)
#   SAMO_REPO      — GitHub repo (default: csgurulabs/samo)

set -eu

REPO="${SAMO_REPO:-csgurulabs/samo}"
VERSION="${SAMO_VERSION:-latest}"
INSTALL_DIR="${SAMO_INSTALL:-}"

err() { printf 'install.sh: %s\n' "$*" >&2; exit 1; }
info() { printf '==> %s\n' "$*"; }

need() { command -v "$1" >/dev/null 2>&1 || err "required tool not found: $1"; }

need uname
need tar
if command -v curl >/dev/null 2>&1; then
  DL="curl -fsSL"
  DL_OUT="curl -fsSL -o"
elif command -v wget >/dev/null 2>&1; then
  DL="wget -qO-"
  DL_OUT="wget -qO"
else
  err "need curl or wget"
fi

# --- detect OS ---
os_raw=$(uname -s)
case "$os_raw" in
  Linux)   OS=linux ;;
  Darwin)  OS=darwin ;;
  *)       err "unsupported OS: $os_raw (use Windows zip from Releases page)" ;;
esac

# --- detect arch ---
arch_raw=$(uname -m)
case "$arch_raw" in
  x86_64|amd64)   ARCH=amd64 ;;
  arm64|aarch64)  ARCH=arm64 ;;
  *)              err "unsupported architecture: $arch_raw" ;;
esac

# --- resolve version ---
if [ "$VERSION" = "latest" ]; then
  info "resolving latest release"
  api_url="https://api.github.com/repos/${REPO}/releases/latest"
  VERSION=$($DL "$api_url" \
    | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' \
    | head -n1)
  [ -n "$VERSION" ] || err "could not resolve latest version from $api_url"
fi
info "version: $VERSION"
info "platform: ${OS}/${ARCH}"

# --- download ---
NAME="samo_${VERSION}_${OS}_${ARCH}"
ARCHIVE="${NAME}.tar.gz"
BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
TMP=$(mktemp -d 2>/dev/null || mktemp -d -t samo-install)
trap 'rm -rf "$TMP"' EXIT

info "downloading ${ARCHIVE}"
$DL_OUT "$TMP/$ARCHIVE" "${BASE_URL}/${ARCHIVE}" \
  || err "download failed: ${BASE_URL}/${ARCHIVE}"

# --- verify checksum (best-effort, skipped if checksums.txt missing) ---
if $DL_OUT "$TMP/checksums.txt" "${BASE_URL}/checksums.txt" 2>/dev/null; then
  info "verifying sha256"
  expected=$(grep " ${ARCHIVE}$" "$TMP/checksums.txt" | awk '{print $1}')
  if [ -n "$expected" ]; then
    if command -v sha256sum >/dev/null 2>&1; then
      actual=$(sha256sum "$TMP/$ARCHIVE" | awk '{print $1}')
    elif command -v shasum >/dev/null 2>&1; then
      actual=$(shasum -a 256 "$TMP/$ARCHIVE" | awk '{print $1}')
    else
      actual=""
      info "no sha256 tool found, skipping verification"
    fi
    if [ -n "$actual" ] && [ "$actual" != "$expected" ]; then
      err "checksum mismatch (expected $expected, got $actual)"
    fi
  fi
else
  info "checksums.txt not found, skipping verification"
fi

# --- extract ---
info "extracting"
tar -xzf "$TMP/$ARCHIVE" -C "$TMP"
BIN_SRC="$TMP/${NAME}/samo"
[ -f "$BIN_SRC" ] || err "binary not found in archive: $BIN_SRC"
chmod +x "$BIN_SRC"

# --- pick install dir ---
if [ -z "$INSTALL_DIR" ]; then
  if [ -w "/usr/local/bin" ]; then
    INSTALL_DIR="/usr/local/bin"
  elif [ "$(id -u)" = "0" ]; then
    INSTALL_DIR="/usr/local/bin"
  else
    INSTALL_DIR="$HOME/.local/bin"
  fi
fi

mkdir -p "$INSTALL_DIR"
DEST="$INSTALL_DIR/samo"

if [ -w "$INSTALL_DIR" ]; then
  mv "$BIN_SRC" "$DEST"
elif command -v sudo >/dev/null 2>&1; then
  info "elevating with sudo to install into $INSTALL_DIR"
  sudo mv "$BIN_SRC" "$DEST"
else
  err "cannot write to $INSTALL_DIR and sudo unavailable"
fi

info "installed: $DEST"
case ":$PATH:" in
  *":$INSTALL_DIR:"*) ;;
  *) info "note: $INSTALL_DIR is not in \$PATH" ;;
esac

"$DEST" -version 2>/dev/null || true
