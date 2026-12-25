#!/usr/bin/env bash
# regen.sh: takes the pictures of the console again that the guide, the site and
# the README show, in light and dark. Run it when a screen changed.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../../.." && pwd)"
shots="$(mktemp -d "${TMPDIR:-/tmp}/wallfacer-shots.XXXXXX")"
trap 'rm -rf "$shots"' EXIT

GUIDE="board task-detail plan routines agents mission whiteboard analytics"
"$here/demo.sh" node snap.mjs --out "$shots" --theme both --only "$(tr ' ' ',' <<<"$GUIDE"),task-changes"

cd "$repo"
for name in $GUIDE; do
  for theme in "" -dark; do
    sips --resampleWidth 1600 "$shots/$name$theme.png" --out "docs/guide/images/$name$theme.png" >/dev/null
  done
done

# The site names four of them differently. The README shows two, light only.
publish() { # <picture> <name on the site> [<name in the README>]
  cp "$shots/$1.png" "frontend/public/static/$2.png"
  cp "$shots/$1-dark.png" "frontend/public/static/$2-dark.png"
  if [ $# -gt 2 ]; then cp "$shots/$1.png" "assets/$3.png"; fi
}
publish board overview-kanban overview-board
publish plan overview-spec overview-spec
publish task-changes oversight1
publish analytics usage
echo "Look at them with: git diff --stat docs/guide/images frontend/public/static assets"
