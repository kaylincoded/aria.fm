#!/usr/bin/env bash
# Signs a release's Windows installer with the offline minisign key and
# publishes the signature beside it (aria.fm-rvu). Runs LOCALLY after the
# tag pipeline uploads the installer — CI never holds the secret key, so a
# pipeline compromise cannot mint a signature the updater accepts.
#
# One-time setup:
#   pacman -S minisign
#   minisign -G -p aria-fm-release.pub -s ~/.config/aria.fm/aria-fm-release.key
#   # paste the key line (2nd line) of aria-fm-release.pub into
#   # internal/updater/verify.go updatePublicKey, commit, and back the
#   # secret key up somewhere offline.
#
# Usage: scripts/sign-release.sh vX.Y.Z [seckey-path]
set -euo pipefail

TAG="${1:?usage: sign-release.sh vX.Y.Z [seckey-path]}"
SECKEY="${2:-$HOME/.config/aria.fm/aria-fm-release.key}"
PROJ="cmdly%2Faria.fm"
PKG="https://gitlab.com/api/v4/projects/${PROJ}/packages/generic/aria-fm/${TAG}"
WIN="aria-fm-setup-${TAG}.exe"

command -v minisign >/dev/null || { echo "minisign not installed (pacman -S minisign)" >&2; exit 1; }
[ -f "$SECKEY" ] || { echo "secret key not found at ${SECKEY}" >&2; exit 1; }

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# Sign the exact bytes CI published, not a local rebuild.
curl -fsSL -o "${tmp}/${WIN}" "${PKG}/${WIN}"
minisign -S -s "$SECKEY" -m "${tmp}/${WIN}" -t "aria.fm ${TAG}"

# GITLAB_TOKEN is force-cleared so glab uses its own cmdly login, not the
# work-identity env token (see aria.fm-0x2 notes).
GITLAB_TOKEN="" glab api --method PUT --input "${tmp}/${WIN}.minisig" \
  "projects/${PROJ}/packages/generic/aria-fm/${TAG}/${WIN}.minisig" >/dev/null

# Link it on the release with a filepath so it gets the permanent
# /-/releases/<tag>/downloads/ URL — the updater derives the sig URL as
# <installer direct_asset_url>.minisig, which resolves through this link.
GITLAB_TOKEN="" glab api --method POST "projects/${PROJ}/releases/${TAG}/assets/links" \
  -f "name=${WIN}.minisig" \
  -f "url=${PKG}/${WIN}.minisig" \
  -f "filepath=/${WIN}.minisig" \
  -f "link_type=other" >/dev/null

echo "signed and published ${WIN}.minisig for ${TAG}"
