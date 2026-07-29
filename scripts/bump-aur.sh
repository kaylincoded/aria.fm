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
BASE="https://gitlab.com/api/v4/projects/cmdly%2Faria.fm/packages/generic/aria-fm/v${PKGVER}"

# The package is dual-arch, so both tarballs must be hashed. Arch's $CARCH
# spellings match the release asset names exactly — no mapping table.
ARCHES=(x86_64 aarch64)

# Hash each arch up front, before touching the PKGBUILD: a release missing one
# of the two tarballs must abort with the file untouched rather than leave it
# half-bumped (a new pkgver against a stale sum, which fails at makepkg time
# with a confusing integrity error instead of here with a clear one).
declare -A SUMS
for a in "${ARCHES[@]}"; do
  asset="${BASE}/aria-fm-v${PKGVER}-linux-${a}.tar.gz"
  echo "==> fetching ${asset}"
  if ! SUMS[$a]="$(curl -fsSL "$asset" | sha256sum | cut -d' ' -f1)"; then
    echo "error: could not fetch the ${a} tarball for v${PKGVER}" >&2
    echo "       has the release pipeline published it yet?" >&2
    exit 1
  fi
  echo "==> sha256 ${a} ${SUMS[$a]}"
done

PKGBUILD=packaging/aur/PKGBUILD
sed -i -E \
  -e "s/^pkgver=.*/pkgver=${PKGVER}/" \
  -e "s/^pkgrel=.*/pkgrel=1/" \
  -e "s/^sha256sums_x86_64=.*/sha256sums_x86_64=('${SUMS[x86_64]}')/" \
  -e "s/^sha256sums_aarch64=.*/sha256sums_aarch64=('${SUMS[aarch64]}')/" \
  "$PKGBUILD"

# Fail loudly if a sums line did not get rewritten — an upstream rename of the
# variables would otherwise leave the old hashes in place and silently publish
# a PKGBUILD pinned to the previous release's bytes.
for a in "${ARCHES[@]}"; do
  grep -q "^sha256sums_${a}=('${SUMS[$a]}')\$" "$PKGBUILD" || {
    echo "error: sha256sums_${a} was not updated in ${PKGBUILD}" >&2
    exit 1
  }
done

(cd packaging/aur && makepkg --printsrcinfo > .SRCINFO)

echo "==> packaging/aur updated to ${PKGVER}"
echo "    review + commit packaging/aur, then publish to AUR:"
echo "      tmp=\$(mktemp -d)"
echo "      git clone ssh://aur@aur.archlinux.org/aria-fm-bin.git \"\$tmp\""
echo "      cp packaging/aur/PKGBUILD packaging/aur/.SRCINFO \"\$tmp\"/"
echo "      (cd \"\$tmp\" && git add -A && git commit -m \"Update to ${PKGVER}\" && git push)"
