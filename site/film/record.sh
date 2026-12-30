#!/usr/bin/env bash
# record.sh [name...]: records the films of the start page again, all of them in
# both themes when none is named. Each starts the console on fresh demo data,
# because a film changes them. The results go to site/public/film. See README.md.
#
# SKIP_BUILD=1 uses the ./wallfacer that is there, PORT chooses the port, and
# KEEP=<folder> keeps the recordings without loss, to look at single frames.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
out="$repo/site/public/film"
# The agent names files by their real path, as Claude Code does.
TMPDIR="$(cd "${TMPDIR:-/tmp}" && pwd -P)"
work="$(mktemp -d "$TMPDIR/wallfacer-film.XXXXXX")"
trap 'rm -rf "$work"' EXIT
shots="${KEEP:-$work/shots}"
mkdir -p "$out" "$shots" "$work/cues"
# The agent runs the tests of the demo project in a home folder of its own. With
# the cache of Go they take as long as they would for anybody.
GOCACHE="$(go env GOCACHE)"
export TMPDIR GOCACHE FILM_CUES="$work/cues" DEMO_AGENT="$here/agent.mjs"

encode() { # <name> <width> <quality of H.264, less is better>
  # A page that jumps to a part finds a whole picture there.
  local starts
  starts="$(node -p '[0, ...Object.values(require(process.argv[1]).parts)].join()' "$shots/$1.json")"
  local fit="scale=$2:-2:flags=lanczos+accurate_rnd:in_range=pc:out_range=tv:out_color_matrix=bt709"
  ffmpeg -v error -y -i "$shots/$1.mkv" -vf "$fit,format=yuv420p" -colorspace bt709 -color_primaries bt709 -color_trc bt709 -color_range tv -an \
    -c:v libx264 -preset veryslow -tune animation -crf "$3" -g 300 -force_key_frames "$starts" -movflags +faststart "$out/$1.mp4"
  ffmpeg -v error -y -i "$shots/$1.png" -vf "scale=$2:-2:flags=lanczos" -c:v libwebp -quality 88 -compression_level 6 "$out/$1.webp"
  cp "$shots/$1.json" "$out/$1.json"
}

if [ $# -eq 0 ]; then
  for name in desktop phone $(node --input-type=module -e "import { NAMES } from '$here/clips.mjs'; console.log(NAMES.join(' '))"); do set -- "$@" "$name" "$name-dark"; done
fi
for name in "$@"; do
  echo "==> Recording $name"
  "$repo/frontend/scripts/ui-shots/demo.sh" node "$here/record.mjs" --name "$name" --out "$shots"
  export SKIP_BUILD=1
  case "$name" in
    desktop*) encode "$name" 1920 22 ;;
    phone* | mobile*) encode "$name" 780 24 ;;
    *) encode "$name" 1600 25 ;;
  esac
done
