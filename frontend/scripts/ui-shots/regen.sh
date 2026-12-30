#!/usr/bin/env bash
# regen.sh: takes the pictures of the console again that the guide, the README
# and the card of the website show, and makes the icons from the drawing of the
# mark. It also records the answers for the demo of the website and takes the
# pictures of its beginning. Run it when a screen or the mark changed.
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

# The demo of the website shows the same project.
SKIP_BUILD=1 "$here/demo.sh" node record-demo.mjs --out "$repo/frontend/demo/recording" --from "$repo/frontend/demo"

cd "${UI_SHOTS_TOOLS:-/tmp/wallfacer-ui-tools}"
node icon.mjs "$repo/frontend"

# Its start page shows the beginning of the demo until somebody starts it.
make -C "$repo" --no-print-directory site
node demo-picture.mjs --site "$repo/site/dist" --out "$shots"
for picture in "$shots"/demo-*.png; do
  ffmpeg -v error -y -i "$picture" -c:v libwebp -quality 82 -compression_level 6 "$repo/site/public/$(basename "$picture" .png).webp"
done

# The card that a shared link to the website shows has the icon and the board on it.
node card.mjs "$repo/site"
echo "Look at them with: git diff --stat docs/guide/images assets site/public frontend/public/static frontend/demo/recording"
