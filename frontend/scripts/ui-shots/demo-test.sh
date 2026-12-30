#!/usr/bin/env bash
# demo-test.sh [options of demo-check.mjs]: builds the demo of the website, opens every page of
# it in a browser and plays its stories. SKIP_BUILD=1 uses the one in site/dist/demo.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../../.." && pwd)"

if [ "${SKIP_BUILD:-}" != "1" ]; then
  echo "==> Building the demo"
  (cd "$repo/frontend" && bun install --frozen-lockfile && bun run build:demo --logLevel error)
fi
. "$here/playwright.sh"
cd "$tools"
node demo-check.mjs --demo "$repo/site/dist/demo" "$@"
