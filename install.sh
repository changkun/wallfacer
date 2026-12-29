#!/bin/sh
# Neutron installer — detects OS/arch and downloads the latest release binary.
#
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/changkun/wallfacer/main/install.sh | sh
#
# Environment variables:
#   NEUTRON_INSTALL_DIR  — where to place the binary (default: /usr/local/bin or ~/.local/bin)
#   NEUTRON_VERSION      — version to install (default: latest)
#
# Neutron was called Wallfacer up to v0.8.0. WALLFACER_INSTALL_DIR and WALLFACER_VERSION go on
# working.

set -e

REPO="changkun/wallfacer"
VERSION="${NEUTRON_VERSION:-${WALLFACER_VERSION:-latest}}"
INSTALL_DIR="${NEUTRON_INSTALL_DIR:-$WALLFACER_INSTALL_DIR}"

# is_ours reports whether a file is this program, under either name. The network service of
# OpenStack has a command called neutron as well.
is_ours() {
  LC_ALL=C grep -q -e 'latere\.ai/x/wallfacer' -e 'changkun\.de/wallfacer' "$1" 2>/dev/null
}

# --- Detect OS ---
OS="$(uname -s)"
case "$OS" in
  Linux)   OS="linux" ;;
  Darwin)  OS="darwin" ;;
  MINGW*|MSYS*|CYGWIN*) OS="windows" ;;
  *)
    echo "Error: unsupported operating system: $OS" >&2
    echo "Neutron supports Linux, macOS, and Windows." >&2
    exit 1
    ;;
esac

# --- Detect architecture ---
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64)  ARCH="amd64" ;;
  aarch64|arm64)  ARCH="arm64" ;;
  *)
    echo "Error: unsupported architecture: $ARCH" >&2
    echo "Neutron supports amd64 and arm64." >&2
    exit 1
    ;;
esac

# --- Determine install directory ---
if [ -z "$INSTALL_DIR" ]; then
  if [ -w /usr/local/bin ]; then
    INSTALL_DIR="/usr/local/bin"
  else
    INSTALL_DIR="$HOME/.local/bin"
  fi
fi

# --- Windows constraints ---
EXT=""
if [ "$OS" = "windows" ]; then
  EXT=".exe"
  if [ "$ARCH" != "amd64" ]; then
    echo "Error: Windows builds are available for amd64 only." >&2
    exit 1
  fi
fi

# --- Resolve version ---
if [ "$VERSION" = "latest" ]; then
  # GitHub leads this address to the page of the newest release, which names its tag.
  # Its API would say the same, but refuses after 60 requests an hour from one network.
  # A pre-release is installed only when NEUTRON_VERSION names it.
  LATEST="https://github.com/${REPO}/releases/latest"
  if command -v curl >/dev/null 2>&1; then
    PAGE="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$LATEST")"
  elif command -v wget >/dev/null 2>&1; then
    PAGE="$(wget -qS --spider "$LATEST" 2>&1 | tr -d '\r' | sed -n 's/^ *[Ll]ocation: *//p' | sed -n '$p')"
  else
    echo "Error: curl or wget is required." >&2
    exit 1
  fi
  case "$PAGE" in
    */releases/tag/?*) VERSION="${PAGE##*/releases/tag/}" ;;
    *)
      echo "Error: could not determine latest release version." >&2
      echo "Set NEUTRON_VERSION to install a certain one, such as NEUTRON_VERSION=v0.8.0." >&2
      exit 1
      ;;
  esac
  echo "Resolved latest version: ${VERSION}"
fi

# --- Determine the name ---
# A release up to v0.8.0 has its files under the old name, and calls itself by it.
case "$VERSION" in
  v0.[0-7].*|v0.8.0|v0.8.0-*) NAME="wallfacer" ;;
  *) NAME="neutron" ;;
esac
PROGRAM="$INSTALL_DIR/$NAME$EXT"
if [ -e "$PROGRAM" ] && ! is_ours "$PROGRAM"; then
  echo "Error: $PROGRAM is another program, and was not replaced." >&2
  echo "Set NEUTRON_INSTALL_DIR to install into another folder." >&2
  exit 1
fi

# --- Build download URL ---
URL="https://github.com/${REPO}/releases/download/${VERSION}/${NAME}-${OS}-${ARCH}${EXT}"

echo "Downloading ${NAME} (${OS}/${ARCH})..."
echo "  ${URL}"

# --- Download ---
TMPFILE="$(mktemp)"
trap 'rm -f "$TMPFILE"' EXIT

if command -v curl >/dev/null 2>&1; then
  curl -fSL --progress-bar "$URL" -o "$TMPFILE"
elif command -v wget >/dev/null 2>&1; then
  wget -q --show-progress "$URL" -O "$TMPFILE"
else
  echo "Error: curl or wget is required." >&2
  exit 1
fi

# --- Install ---
mkdir -p "$INSTALL_DIR"
chmod +x "$TMPFILE"
mv "$TMPFILE" "$PROGRAM"
trap - EXIT

echo ""
echo "Installed ${NAME} to ${PROGRAM}"

# --- Keep the old command ---
# Scripts, aliases and habits go on: who has the old command gets the new program under it.
OLD="$INSTALL_DIR/wallfacer$EXT"
KEPT=""
if [ "$NAME" = "neutron" ] && [ -e "$OLD" ] && is_ours "$OLD"; then
  case "$OS" in
    windows) cp "$PROGRAM" "$OLD" && KEPT=1 ;;
    *) ln -sf "$NAME" "$OLD" && KEPT=1 ;;
  esac
  if [ -n "$KEPT" ]; then
    echo "The command wallfacer starts it as well."
  else
    echo "Note: ${OLD} is still the earlier version. Delete it." >&2
  fi
fi

# --- Check PATH ---
case ":$PATH:" in
  *":${INSTALL_DIR}:"*) ;;
  *)
    echo ""
    echo "Note: ${INSTALL_DIR} is not in your PATH."
    echo "Add it with:"
    echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
    ;;
esac

echo ""
echo "Get started:"
echo "  ${NAME} run       opens the console in your browser"
echo "  ${NAME} doctor    checks the setup if something does not work"
