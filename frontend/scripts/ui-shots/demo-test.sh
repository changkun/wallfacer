#!/usr/bin/env bash
# demo-test.sh [options of demo-check.mjs]: builds the website with the demo in it, opens every
# page of the demo in a browser and plays its stories. SKIP_BUILD=1 uses the one in site/dist.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../../.." && pwd)"

if [ "${SKIP_BUILD:-}" != "1" ]; then
  echo "==> Building the website with the demo"
  make -C "$repo" --no-print-directory site
fi
. "$here/playwright.sh"
cd "$tools"
node demo-check.mjs --site "$repo/site/dist" "$@"
