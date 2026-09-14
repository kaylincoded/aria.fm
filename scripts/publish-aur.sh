#!/usr/bin/env bash
# Publish packaging/aur to the AUR. Run AFTER scripts/bump-aur.sh has updated
# packaging/aur to the released version and you've reviewed the diff. Needs
# the maintainer's AUR SSH key loaded in your ssh-agent (the push goes to
# ssh://aur@aur.archlinux.org), which is why it isn't part of CI.
#
# Usage: scripts/publish-aur.sh <version>   # e.g. 0.2.0 or v0.2.0
set -euo pipefail
cd "$(dirname "$0")/.."

RAW="${1:?usage: publish-aur.sh <version>   (e.g. 0.2.0)}"
PKGVER="${RAW#v}"

# Guard: packaging/aur must already be at the requested version, so we never
# publish a stale tree. bump-aur.sh is what gets it there.
if ! grep -q "^pkgver=${PKGVER}\$" packaging/aur/PKGBUILD; then
  echo "error: packaging/aur/PKGBUILD is not at pkgver=${PKGVER}." >&2
  echo "       run: scripts/bump-aur.sh ${PKGVER}   first." >&2
  exit 1
fi

# -- gate: NOTHING IS ANNOUNCED UNTIL EVERY PUBLISHED ASSET VERIFIES.
#
# An AUR push is an announcement: once it lands, people install
# from it. The check above only asks whether the artifacts are THERE, which is
# a different question from whether they are signed — v0.7.2 shipped with four
# unsigned artifacts and nothing downstream noticed.
#
# The full sweep, not --list: --list only asks whether a .minisig was
# published, so a signature that does not verify against the key compiled into
# the updater still reads as "signed". The sweep also re-derives the asset list
# from the registry rather than sharing one with sign-release.sh, which is the
# whole reason it can catch what signing skipped (aria.fm-wljb).
#
# Yes, this re-downloads artifacts sign-release.sh already swept. That is the
# point: the gate is worth having precisely because it does not take the
# earlier run's word for it, and releases are rare enough that the bandwidth is
# not the expensive part.
echo "==> verifying every published v${PKGVER} asset before publishing"
if ! scripts/verify-release-signatures.sh "v${PKGVER}"; then
  echo >&2
  echo "refusing to publish v${PKGVER}: the signature sweep failed." >&2
  echo "Run scripts/sign-release.sh v${PKGVER} and re-run this script once the" >&2
  echo "sweep is clean. Do not publish around this — an unsigned artifact that" >&2
  echo "reaches a package repo is one users install without any check at all." >&2
  exit 1
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "==> cloning ssh://aur@aur.archlinux.org/aria-fm-bin.git"
git clone --quiet ssh://aur@aur.archlinux.org/aria-fm-bin.git "$tmp"

cp packaging/aur/PKGBUILD packaging/aur/.SRCINFO "$tmp"/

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
echo "==> published aria-fm-bin ${PKGVER} to the AUR"
