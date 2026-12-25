#!/usr/bin/env bash
# record.sh [desktop] [desktop-dark] [phone] [phone-dark]: records the film of
# the start page again, all four versions when none is named. Each starts the
# console on fresh demo data, because the film changes them. The results go to
# site/public/film. See README.md.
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

encode() { # <name> <width> <quality of H.264>
  # A page that jumps to a part finds a whole picture there.
  local starts
  starts="$(node -p 'Object.values(require(process.argv[1]).parts).join()' "$shots/$1.json")"
  local fit="scale=$2:-2:flags=lanczos+accurate_rnd:in_range=pc:out_range=tv:out_color_matrix=bt709"
  local tags=(-colorspace bt709 -color_primaries bt709 -color_trc bt709 -color_range tv -an)
  ffmpeg -v error -y -i "$shots/$1.mkv" -vf "$fit,format=yuv420p" "${tags[@]}" -c:v libx264 -preset veryslow -tune animation -crf "$3" -g 300 -force_key_frames "$starts" -movflags +faststart "$out/$1.mp4"
  # Ten bits keep the tint of the light greys, which eight round to pink.
  ffmpeg -v error -y -i "$shots/$1.mkv" -vf "$fit,format=yuv420p10le" "${tags[@]}" -c:v libsvtav1 -preset 3 -crf 34 -g 150 "$out/$1.webm" 2>/dev/null
  cwebp -quiet -q 88 -m 6 -sharp_yuv -resize "$2" 0 "$shots/$1.png" -o "$out/$1.webp"
}

[ $# -gt 0 ] || set -- desktop desktop-dark phone phone-dark
for name in "$@"; do
  case "$name" in
    desktop | desktop-dark) width=1920 quality=22 ;;
    phone | phone-dark) width=780 quality=24 ;;
    *) echo "there is no version $name" >&2; exit 2 ;;
  esac
  echo "==> Recording $name"
  "$repo/frontend/scripts/ui-shots/demo.sh" node "$here/record.mjs" --name "$name" --out "$shots"
  export SKIP_BUILD=1
  echo "==> Encoding $name"
  encode "$name" "$width" "$quality"
  node "$here/list.mjs" "$out" "$shots/$name.json"
done
ls -l "$out"
