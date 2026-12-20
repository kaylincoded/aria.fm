#!/usr/bin/env bash
# Bump packaging/aur to a released version: fetch the release tarball,
# recompute its sha256, rewrite the PKGBUILD, and regenerate .SRCINFO.
# Run locally after a release tag's CI has published the assets; then
# commit packaging/aur and publish with scripts/publish-aur.sh.
#
# A release candidate (a tag with a pre-release suffix, v0.9.0-rc1) bumps the
# beta package instead, packaging/aur-beta (aria-fm-beta-bin, aria.fm-pekr.9),
# with pkgver as pacman spells the version: 0.9.0rc1, no hyphen.
#
# Usage: scripts/bump-aur.sh <version>   # e.g. 0.2.0, v0.2.0, v0.9.0-rc1
set -euo pipefail
cd "$(dirname "$0")/.."
# Authenticated when a credential is at hand, off the anonymous rate limit
# (aria.fm-a4dg, aria.fm-r13l).
. scripts/gitlab-curl.sh

RAW="${1:?usage: bump-aur.sh <version>   (e.g. 0.2.0 or v0.9.0-rc1)}"
TAG="v${RAW#v}"
if [[ "$TAG" == *-* ]]; then
  DIR=packaging/aur-beta; PKG=aria-fm-beta-bin; PKGVER="${TAG#v}"; PKGVER="${PKGVER//-/}"
else
  DIR=packaging/aur; PKG=aria-fm-bin; PKGVER="${TAG#v}"
fi
# ARIA_PACKAGES_URL stands in for the registry, for testing this script.
BASE="${ARIA_PACKAGES_URL:-https://gitlab.com/api/v4/projects/cmdly%2Faria.fm/packages/generic/aria-fm}/${TAG}"

# The package is dual-arch, so both tarballs must be hashed. Arch's $CARCH
# spellings match the release asset names exactly — no mapping table.
ARCHES=(x86_64 aarch64)

# Hash both arches before touching the PKGBUILD, so a missing tarball aborts
# with the file untouched rather than half-bumped.
declare -A SUMS
for a in "${ARCHES[@]}"; do
  asset="${BASE}/aria-fm-${TAG}-linux-${a}.tar.gz"
  echo "==> fetching ${asset}"
  if ! SUMS[$a]="$(gitlab_curl -fsSL "$asset" | sha256sum | cut -d' ' -f1)"; then
    echo "error: could not fetch the ${a} tarball for ${TAG}" >&2
    echo "       has the release pipeline published it yet?" >&2
    exit 1
  fi
  echo "==> sha256 ${a} ${SUMS[$a]}"
done

PKGBUILD="$DIR/PKGBUILD"
sed -i -E \
  -e "s/^_tag=.*/_tag=${TAG}/" \
  -e "s/^pkgver=.*/pkgver=${PKGVER}/" \
  -e "s/^pkgrel=.*/pkgrel=1/" \
  -e "s/^sha256sums_x86_64=.*/sha256sums_x86_64=('${SUMS[x86_64]}')/" \
  -e "s/^sha256sums_aarch64=.*/sha256sums_aarch64=('${SUMS[aarch64]}')/" \
  "$PKGBUILD"

# A renamed sums variable would otherwise silently keep the previous hashes.
for a in "${ARCHES[@]}"; do
  grep -q "^sha256sums_${a}=('${SUMS[$a]}')\$" "$PKGBUILD" || {
    echo "error: sha256sums_${a} was not updated in ${PKGBUILD}" >&2
    exit 1
  }
done

(cd "$DIR" && makepkg --printsrcinfo > .SRCINFO)

echo "==> ${DIR} (${PKG}) updated to ${PKGVER}"
echo "    review + commit ${DIR}, then publish to the AUR:"
echo "      scripts/publish-aur.sh ${TAG}"
