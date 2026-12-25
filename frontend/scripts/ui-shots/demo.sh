#!/usr/bin/env bash
# demo.sh <command> [arguments]: starts the console on the demo data and runs a
# command against it. The command gets the address in $BASE and runs in a folder
# that holds these scripts and Playwright.
#
#   demo.sh node checks.mjs            what ui-test.sh does
#   demo.sh node snap.mjs --out ./out  pictures of every screen
#   demo.sh bash                       leaves the console running for a look
#
# SKIP_BUILD=1 uses the ./wallfacer that is there. PORT chooses the port.
# DEMO_AGENT names another program (a .mjs) to stand in for the agents.
# PW_WITH_DEPS=1 also installs the system libraries that Chromium needs (CI).
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../../.." && pwd)"
cd "$repo"

# It is afternoon in the demo at any hour, so that a day of work lies behind it.
zone=$((15 - 10#$(date -u +%H)))
[ "$zone" -le 12 ] || zone=$((zone - 24))
TZ="Etc/GMT$(printf '%+d' $((-zone)))"
export TZ
export PORT="${PORT:-8097}"
export BASE="http://localhost:$PORT"
# Playwright must not be installed under frontend/, where the build of the pages
# would pick it up.
tools="${UI_SHOTS_TOOLS:-/tmp/wallfacer-ui-tools}"
demo="$(mktemp -d "${TMPDIR:-/tmp}/wallfacer-ui.XXXXXX")"
server=""
stop() {
  [ -z "$server" ] || kill "$server" 2>/dev/null || true
  [ -z "$server" ] || wait "$server" 2>/dev/null || true
  rm -rf "$demo"
}
trap stop EXIT

if curl -s "$BASE/" >/dev/null 2>&1; then
  echo "something already answers at $BASE; set PORT to a free port" >&2
  exit 1
fi

if [ "${SKIP_BUILD:-}" != "1" ]; then
  echo "==> Building the pages and the binary"
  make frontend-build
  go build -o wallfacer .
fi

echo "==> Writing the demo data"
node "$here/seed.mjs" --data "$demo/data" --home "$demo/home" --ws "$demo/tally" >/dev/null
if [ -n "${DEMO_AGENT:-}" ]; then
  printf '#!/bin/sh\nexec node "%s" "$@"\n' "$DEMO_AGENT" >"$demo/home/agent"
fi

echo "==> Preparing Playwright in $tools"
mkdir -p "$tools"
cp "$here"/*.mjs "$here/package.json" "$tools/"
(cd "$tools" && npm install --silent --no-audit --no-fund >/dev/null)
if [ -z "${SHELL_BIN:-}" ]; then
  (cd "$tools" && npx playwright install ${PW_WITH_DEPS:+--with-deps} chromium-headless-shell >/dev/null)
fi

echo "==> Starting the console at $BASE"
HOME="$demo/home" ./wallfacer run -data "$demo/data" -addr ":$PORT" -no-browser >"$demo/server.log" 2>&1 &
server=$!
for _ in $(seq 1 100); do
  curl -sf "$BASE/" >/dev/null 2>&1 && break
  kill -0 "$server" 2>/dev/null || break
  sleep 0.2
done
if ! curl -sf "$BASE/" >/dev/null; then
  echo "the console did not start:" >&2
  tail -20 "$demo/server.log" >&2
  exit 1
fi

node "$here/start.mjs"

cd "$tools"
"$@"
