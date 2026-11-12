#!/usr/bin/env bash
# Publish packaging/aur to the AUR. Run AFTER scripts/bump-aur.sh has updated
# packaging/aur to the released version and you've reviewed the diff. Needs
# the maintainer's AUR SSH key loaded in your ssh-agent (the push goes to
# ssh://aur@aur.archlinux.org), which is why it isn't part of CI.
#
# A release candidate (v0.9.0-rc1) publishes the beta package,
# packaging/aur-beta to aria-fm-beta-bin (aria.fm-pekr.9).
#
# Usage: scripts/publish-aur.sh <version>   # e.g. 0.2.0, v0.2.0, v0.9.0-rc1
set -euo pipefail
cd "$(dirname "$0")/.."

RAW="${1:?usage: publish-aur.sh <version>   (e.g. 0.2.0 or v0.9.0-rc1)}"
TAG="v${RAW#v}"
if [[ "$TAG" == *-* ]]; then
  DIR=packaging/aur-beta; PKG=aria-fm-beta-bin; PKGVER="${TAG#v}"; PKGVER="${PKGVER//-/}"
else
  DIR=packaging/aur; PKG=aria-fm-bin; PKGVER="${TAG#v}"
fi

# Guard: the package must already be at the requested version, so we never
# publish a stale tree. bump-aur.sh is what gets it there.
if ! grep -q "^pkgver=${PKGVER}\$" "$DIR/PKGBUILD"; then
  echo "error: $DIR/PKGBUILD is not at pkgver=${PKGVER}." >&2
  echo "       run: scripts/bump-aur.sh ${TAG}   first." >&2
  exit 1
fi

# -- gate: NOTHING IS ANNOUNCED UNTIL EVERY PUBLISHED ASSET VERIFIES.
#
# The full sweep, not --list (aria.fm-wljb): --list passes a .minisig that
# does not verify. The re-download is deliberate; the gate does not take
# sign-release.sh's word for it.
echo "==> verifying every published ${TAG} asset before publishing"
if ! scripts/verify-release-signatures.sh "${TAG}"; then
  echo >&2
  echo "refusing to publish ${TAG}: the signature sweep failed." >&2
  echo "Run scripts/sign-release.sh ${TAG} and re-run this script once the" >&2
  echo "sweep is clean. Do not publish around this — an unsigned artifact that" >&2
  echo "reaches a package repo is one users install without any check at all." >&2
  exit 1
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "==> cloning ssh://aur@aur.archlinux.org/${PKG}.git"
git clone --quiet ssh://aur@aur.archlinux.org/${PKG}.git "$tmp"

cp "$DIR/PKGBUILD" "$DIR/.SRCINFO" "$tmp"/

cd "$tmp"
if git diff --quiet; then
  echo "==> AUR already at ${PKGVER}; nothing to publish."
  exit 0
fi
git add -A
# --no-verify: the AUR clone is a throwaway checkout; global commit-lint
# hooks reject the AUR-conventional message.
git commit --quiet --no-verify -m "Update to ${PKGVER}"
git push
echo "==> published ${PKG} ${PKGVER} to the AUR"
