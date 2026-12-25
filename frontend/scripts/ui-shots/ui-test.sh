#!/usr/bin/env bash
# ui-test.sh: opens every screen of the console in a browser and checks it, see
# checks.mjs. The exit code is 1 when something is wrong. `make ui-test` runs it.
set -euo pipefail
exec "$(dirname "$0")/demo.sh" node checks.mjs "$@"
