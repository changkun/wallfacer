#!/usr/bin/env bash
# Finds functions of the server that no program can reach.
#
# `deadcode` follows the calls from main(), so a function that only a test calls is
# reported as well: a test of code that nobody runs keeps that code alive for nobody.
# It cannot see an exported method without a caller, because a template could call it by
# its name. The unused files, exports and dependencies of the console are the matter of
# knip, see frontend/knip.jsonc.
#
# The answer is the same on every computer: the calls are those of the program for Linux.

set -euo pipefail

cd "$(dirname "$0")/.."

# What may be unreachable: packages, and why. An entry that matches nothing any more has
# to go.
allowed() {
  cat <<'EOF'
internal/apicontract*   scripts/gen-api-contract.go runs it, which is no part of the program
internal/testenv*       what the tests of several packages share
internal/*test          the doubles that a package gives to the tests of others
internal/parts          step 2 of specs/shared/workflows-by-agents.md calls it, and takes this line out
EOF
}

module=$(go list -m)
tool=$(go tool -n deadcode)
found=$(GOOS=linux GOARCH=amd64 "$tool" -f '{{range .Funcs}}{{println $.Path .Name .Position.File}}{{end}}' ./...)

problems=$(
  while read -r pattern reason; do
    [ -n "$reason" ] || echo "scripts/lint-dead.sh allows $pattern without a reason"
    used=
    while read -r package _; do
      # shellcheck disable=SC2254 # the pattern is one
      case "${package#"$module"/}" in $pattern) used=1; break ;; esac
    done <<<"$found"
    [ -n "$used" ] || echo "scripts/lint-dead.sh allows $pattern, and nothing there is unreachable"
  done < <(allowed)

  while read -r package function file; do
    [ -n "$package" ] || continue
    while read -r pattern _; do
      # shellcheck disable=SC2254 # the pattern is one
      case "${package#"$module"/}" in $pattern) continue 2 ;; esac
    done < <(allowed)
    echo "$file: nothing calls $function"
  done <<<"$found"
)

if [ -n "$problems" ]; then
  echo "$problems"
  echo
  echo "Remove what nothing calls, with its tests. What has to stay is allowed in scripts/lint-dead.sh with the reason."
  exit 1
fi
