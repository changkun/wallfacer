#!/usr/bin/env bash
# regen.sh: takes the pictures of the console again that the guide and the
# README show, in light and dark. Run it when a screen changed.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../../.." && pwd)"
shots="$(mktemp -d "${TMPDIR:-/tmp}/wallfacer-shots.XXXXXX")"
trap 'rm -rf "$shots"' EXIT

GUIDE="board task-detail plan routines agents mission whiteboard analytics task-changes"
"$here/demo.sh" node snap.mjs --out "$shots" --theme both --only "$(tr ' ' ',' <<<"$GUIDE")"

cd "$repo"
for name in $GUIDE; do
  for theme in "" -dark; do
    sips --resampleWidth 1600 "$shots/$name$theme.png" --out "docs/guide/images/$name$theme.png" >/dev/null
  done
done

# The README shows two, light only and in full size.
cp "$shots/board.png" assets/overview-board.png
cp "$shots/plan.png" assets/overview-spec.png
echo "Look at them with: git diff --stat docs/guide/images assets"
