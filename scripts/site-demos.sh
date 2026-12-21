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
#   demo-tabs, demo-palette, demo-artist,
#   demo-stats, demo-nowplaying, demo-remote   .av1.mp4 AV1, the page's first
#                                          choice, in MP4 so Safari keeps to its
#                                          MP4 player (the site's f21dfda);
#                                          .mp4 H.264, for what can't decode AV1
#   shot-library, shot-albums, shot-palette, shot-artist,
#   shot-stats, shot-nowplaying, shot-remote   .webp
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
# The test also draws demo-palette-idle, the caret's loop; the site blinks
# the caret in CSS now (its a659653), so it isn't encoded.
demos=(demo-tabs demo-palette demo-artist demo-stats demo-nowplaying demo-remote)
stills=(shot-library shot-albums shot-palette shot-artist shot-stats shot-nowplaying shot-remote)
# 2720x1700 to 1700 wide; 4:2:0 video wants an even height, so 1062.
scale=scale=1700:-2:flags=lanczos
exact=(-fflags +bitexact -flags:v +bitexact -an -pix_fmt yuv420p)
for demo in "${demos[@]}"; do
  ffmpeg -loglevel error -y -i "$frames/$demo.mkv" -vf "$scale" \
    -c:v libsvtav1 -preset 6 -crf 44 -svtav1-params tune=0 -movflags +faststart "${exact[@]}" "$out/$demo.av1.mp4"
  ffmpeg -loglevel error -y -i "$frames/$demo.mkv" -vf "$scale" \
    -c:v libx264 -preset slow -crf 22 -movflags +faststart "${exact[@]}" "$out/$demo.mp4"
done
# Stills as tools/capture-mkt.ts wrote them: 1700x1063, quality 88.
for still in "${stills[@]}"; do
  magick "$frames/$still.png" -resize 1700x -quality 88 -strip "$out/$still.webp"
done

for f in "${demos[@]/%/.av1.mp4}" "${demos[@]/%/.mp4}" "${stills[@]/%/.webp}"; do
  printf '%8d KB  %s\n' $(( $(stat -c %s "$out/$f") / 1024 )) "$out/$f"
done

# A browser keeps a cached render under an unchanged URL, so a new render can
# look like the old one; the site stamps each URL with the file's hash
# (aria.fm-i1wl.1). Only when the renders landed in the site's own assets.
if [[ $out -ef $site/assets && -x $site/tools/stamp-assets.sh ]]; then
  "$site/tools/stamp-assets.sh"
fi
