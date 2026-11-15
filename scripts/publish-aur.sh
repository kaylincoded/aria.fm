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
# The full sweep, not --list (aria.fm-wljb): --list passes a .minisig that
# does not verify. The re-download is deliberate; the gate does not take
# sign-release.sh's word for it.
echo "==> verifying every published v${PKGVER} asset before publishing"
sweep=0
scripts/verify-release-signatures.sh "v${PKGVER}" || sweep=$?
if [ "$sweep" -eq 3 ]; then
  # Rate limited (aria.fm-jtc9): nothing was judged, so nothing is unsigned.
  echo >&2
  echo "refusing to publish v${PKGVER}: the signature sweep was rate limited" >&2
  echo "and could not check anything. Re-run with a token, which the sweep uses:" >&2
  echo "  ARIA_VERIFY_TOKEN=\$(env -u GITLAB_TOKEN glab config get token --host gitlab.com) $0 ${PKGVER}" >&2
  exit 1
fi
if [ "$sweep" -ne 0 ]; then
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
