#!/usr/bin/env bash
# Bump packaging/aur to a released version: fetch the release tarball,
# recompute its sha256, rewrite the PKGBUILD, and regenerate .SRCINFO.
# Run locally after a release tag's CI has published the assets; then
# commit packaging/aur and push to the AUR (the publish step needs the
# maintainer's AUR SSH key, so it's not automated here).
#
# Usage: scripts/bump-aur.sh <version>   # e.g. 0.2.0 or v0.2.0
set -euo pipefail
cd "$(dirname "$0")/.."

RAW="${1:?usage: bump-aur.sh <version>   (e.g. 0.2.0)}"
PKGVER="${RAW#v}"
ASSET="https://gitlab.com/api/v4/projects/cmdly%2Faria.fm/packages/generic/aria-fm/v${PKGVER}/aria-fm-v${PKGVER}-linux-x86_64.tar.gz"

echo "==> fetching ${ASSET}"
SHA="$(curl -fsSL "$ASSET" | sha256sum | cut -d' ' -f1)"
echo "==> sha256 ${SHA}"

PKGBUILD=packaging/aur/PKGBUILD
sed -i -E \
  -e "s/^pkgver=.*/pkgver=${PKGVER}/" \
  -e "s/^pkgrel=.*/pkgrel=1/" \
  -e "s/^sha256sums=.*/sha256sums=('${SHA}')/" \
  "$PKGBUILD"

(cd packaging/aur && makepkg --printsrcinfo > .SRCINFO)

echo "==> packaging/aur updated to ${PKGVER}"
echo "    review + commit packaging/aur, then publish to AUR:"
echo "      tmp=\$(mktemp -d)"
echo "      git clone ssh://aur@aur.archlinux.org/aria-fm-bin.git \"\$tmp\""
echo "      cp packaging/aur/PKGBUILD packaging/aur/.SRCINFO \"\$tmp\"/"
echo "      (cd \"\$tmp\" && git add -A && git commit -m \"Update to ${PKGVER}\" && git push)"
