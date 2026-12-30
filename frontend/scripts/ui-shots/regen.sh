#!/usr/bin/env bash
# regen.sh: takes the pictures of the console again that the guide, the README
# and the card of the website show, and makes the icons from the drawing of the
# mark. Run it when a screen or the mark changed.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../../.." && pwd)"
shots="$(mktemp -d "${TMPDIR:-/tmp}/wallfacer-shots.XXXXXX")"
trap 'rm -rf "$shots"' EXIT

GUIDE="board project projects new-task-issues task-detail plan note schedule routines agents plan-map whiteboard analytics task-changes file-comments task-preview shipping production"
"$here/demo.sh" node snap.mjs --out "$shots" --theme both --only "$(tr ' ' ',' <<<"$GUIDE")"

cd "$repo"
for name in $GUIDE; do
  for theme in "" -dark; do
    ffmpeg -v error -y -i "$shots/$name$theme.png" -vf scale=1600:-1:flags=lanczos -pred mixed -compression_level 100 "docs/guide/images/$name$theme.png"
  done
done

# The README shows two, light only and in full size.
cp "$shots/board.png" assets/overview-board.png
cp "$shots/plan.png" assets/overview-spec.png

cd "${UI_SHOTS_TOOLS:-/tmp/wallfacer-ui-tools}"
node icon.mjs "$repo/frontend"

# The card that a shared link to the website shows has the icon and the board on it.
npx playwright screenshot --viewport-size=1200,630 --wait-for-timeout=500 "file://$repo/site/card.html" "$repo/site/public/card.png" >/dev/null
echo "Look at them with: git diff --stat docs/guide/images assets site/public/card.png frontend/public/static"
