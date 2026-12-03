#!/usr/bin/env bash
# site-demos.sh — the aria.fm site's demos and stills, drawn from the native
# app over the site's frozen library (aria.fm-0gzu).
#
#   scripts/site-demos.sh <aria.fm-site> [out]    # out: <aria.fm-site>/assets
#   ARIA_SITE_FETCH_ART=1 scripts/site-demos.sh … # first run: cache the covers
#
# TestSiteDemos (internal/window/sitedemo_test.go) draws them lossless at
# 2720x1700 into a temporary directory (about 1.5 GB, removed after); this
# encodes them at the site's width, 1700:
#
#   demo-tabs, demo-palette, demo-artist   .webm AV1, the page's first choice;
#                                          .mp4 H.264, for Safari and older browsers
#   demo-palette-idle                      the same, a seamless loop of the
#                                          palette's blinking caret, for after
#   shot-library, shot-albums, shot-palette, shot-artist   .webp
#
# The two videos are held to about the same quality (SSIM ~0.997 against
# the lossless frames, aria.fm-0gzu.4): AV1 tuned for how it looks (tune=0)
# keeps the covers' film grain, which its default tuning smooths away.
# Muxing is bit-exact, and the frames are the same run after run, so a tree
# whose UI hasn't changed writes the same bytes and the site's diff is
# empty.

set -euo pipefail

usage() { echo "usage: $0 <aria.fm-site> [out]" >&2; exit 2; }
[[ $# -ge 1 && $# -le 2 ]] || usage
site=$1
[[ -f $site/tools/fixtures-live.json ]] || { echo "site-demos: $site has no tools/fixtures-live.json" >&2; exit 2; }
site=$(cd "$site" && pwd)
out=${2:-$site/assets}
for tool in ffmpeg magick; do
  command -v "$tool" > /dev/null || { echo "site-demos: $tool is not on PATH" >&2; exit 2; }
done

cd "$(dirname "$0")/.."
frames=$(mktemp -d)
trap 'rm -rf "$frames"' EXIT INT TERM

ARIA_SITE=$site ARIA_SITE_DEMOS=$frames go test -count=1 -run '^TestSiteDemos$' ./internal/window

mkdir -p "$out"
# 2720x1700 to 1700 wide; 4:2:0 video wants an even height, so 1062.
scale=scale=1700:-2:flags=lanczos
exact=(-fflags +bitexact -flags:v +bitexact -an -pix_fmt yuv420p)
for demo in demo-tabs demo-palette demo-palette-idle demo-artist; do
  ffmpeg -loglevel error -y -i "$frames/$demo.mkv" -vf "$scale" \
    -c:v libsvtav1 -preset 6 -crf 44 -svtav1-params tune=0 "${exact[@]}" "$out/$demo.webm"
  ffmpeg -loglevel error -y -i "$frames/$demo.mkv" -vf "$scale" \
    -c:v libx264 -preset slow -crf 22 -movflags +faststart "${exact[@]}" "$out/$demo.mp4"
done
# Stills as tools/capture-mkt.ts wrote them: 1700x1063, quality 88.
for still in shot-library shot-albums shot-palette shot-artist; do
  magick "$frames/$still.png" -resize 1700x -quality 88 -strip "$out/$still.webp"
done

for f in demo-tabs.webm demo-tabs.mp4 demo-palette.webm demo-palette.mp4 demo-palette-idle.webm demo-palette-idle.mp4 demo-artist.webm demo-artist.mp4 shot-library.webp shot-albums.webp shot-palette.webp shot-artist.webp; do
  printf '%8d KB  %s\n' $(( $(stat -c %s "$out/$f") / 1024 )) "$out/$f"
done
