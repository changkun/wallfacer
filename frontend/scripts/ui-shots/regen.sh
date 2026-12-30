#!/usr/bin/env bash
# regen.sh: takes the pictures of the console again that the guide, the README
# and the card of the website show, those of the guide in English and in Chinese,
# and makes the icons from the drawing of the mark. It also records the answers for the demo of the website and takes the
# pictures of its beginning. Run it when a screen or the mark changed.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../../.." && pwd)"
shots="$(mktemp -d "${TMPDIR:-/tmp}/wallfacer-shots.XXXXXX")"
trap 'rm -rf "$shots"' EXIT

GUIDE="board project projects new-task-issues task-detail plan note schedule routines agents plan-map whiteboard analytics task-changes file-comments task-preview shipping production"
"$here/demo.sh" node snap.mjs --out "$shots" --theme both --only "$(tr ' ' ',' <<<"$GUIDE")"
UI_LANG=zh SKIP_BUILD=1 "$here/demo.sh" node snap.mjs --out "$shots/zh" --theme both --only "$(tr ' ' ',' <<<"$GUIDE")"

cd "$repo"
mkdir -p docs/guide/zh/images
for name in $GUIDE; do
  for theme in "" -dark; do
    for zh in "" zh/; do
      ffmpeg -v error -y -i "$shots/$zh$name$theme.png" -vf scale=1600:-1:flags=lanczos -pred mixed -compression_level 100 "docs/guide/${zh}images/$name$theme.png"
    done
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
# The site is not built without its pictures, so a language begins with the English ones.
for picture in "$repo"/site/public/demo-*-light.webp "$repo"/site/public/demo-*-dark.webp; do
  [ -e "${picture%.webp}-zh.webp" ] || cp "$picture" "${picture%.webp}-zh.webp"
done
make -C "$repo" --no-print-directory site
node demo-picture.mjs --site "$repo/site/dist" --out "$shots"
for picture in "$shots"/demo-*.png; do
  cwebp -quiet -q 82 -m 6 "$picture" -o "$repo/site/public/$(basename "$picture" .png).webp"
done

# The card that a shared link to the website shows has the icon and the board on it.
node card.mjs "$repo/site"
echo "Look at them with: git diff --stat docs/guide assets site/public frontend/public/static frontend/demo/recording"
