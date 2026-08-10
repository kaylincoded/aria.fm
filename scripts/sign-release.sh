#!/usr/bin/env bash
# Signs a release's downloadable assets with the offline minisign key and
# publishes the signatures beside them (aria.fm-rvu, aria.fm-bwq). Runs
# LOCALLY after the tag pipeline uploads the assets — CI never holds the
# secret key, so a pipeline compromise cannot mint a signature the updater
# accepts.
#
# The updater (internal/updater) verifies every applyable asset against
# <direct_asset_url>.minisig before swapping it in, so EVERY self-update
# target needs a signature: the Windows installer and both AppImages.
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
PKGVER="${TAG#v}"

# Every asset the in-app updater can apply, by the exact names CI uploads
# (.gitlab-ci.yml). The AppImage names carry the version without the 'v'.
ASSETS=(
  "aria-fm-setup-${TAG}.exe"
  "aria.fm-${PKGVER}.AppImage"
  "aria.fm-${PKGVER}-arm64.AppImage"
)

command -v minisign >/dev/null || { echo "minisign not installed (pacman -S minisign)" >&2; exit 1; }
[ -f "$SECKEY" ] || { echo "secret key not found at ${SECKEY}" >&2; exit 1; }

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

for asset in "${ASSETS[@]}"; do
  echo "==> signing ${asset} (passphrase prompt follows)"
  # Sign the exact bytes CI published, not a local rebuild.
  curl -fsSL -o "${tmp}/${asset}" "${PKG}/${asset}"
  minisign -S -s "$SECKEY" -m "${tmp}/${asset}" -t "aria.fm ${TAG}"

  # GITLAB_TOKEN is unset so glab uses its stored cmdly OAuth login, not the
  # work-identity env token (which is 403 on this project's registry).
  env -u GITLAB_TOKEN glab api --method PUT --input "${tmp}/${asset}.minisig" \
    "projects/${PROJ}/packages/generic/aria-fm/${TAG}/${asset}.minisig" >/dev/null

  # Link it on the release with a filepath so it gets the permanent
  # /-/releases/<tag>/downloads/ URL — the updater derives the sig URL as
  # <asset direct_asset_url>.minisig, which resolves through this link.
  # Idempotent: a previous run may have already created the link (e.g. the
  # exe sig), so skip instead of failing the whole script.
  if env -u GITLAB_TOKEN glab api "projects/${PROJ}/releases/${TAG}/assets/links" 2>/dev/null \
    | jq -e --arg name "${asset}.minisig" 'any(.[]; .name == $name)' >/dev/null; then
    echo "link for ${asset}.minisig already exists, skipping"
  else
    env -u GITLAB_TOKEN glab api --method POST "projects/${PROJ}/releases/${TAG}/assets/links" \
      -f "name=${asset}.minisig" \
      -f "url=${PKG}/${asset}.minisig" \
      -f "filepath=/${asset}.minisig" \
      -f "link_type=other" >/dev/null
  fi

  echo "signed and published ${asset}.minisig for ${TAG}"
done

# Verify every published signature against the published bytes, using the
# key the updater actually embeds (internal/updater/verify.go), so a release
# is never left with a trust anchor that cannot verify its own artifacts.
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
pubkey="$(sed -n 's/^const updatePublicKey = "\([^"]*\)".*/\1/p' "${script_dir}/../internal/updater/verify.go")"
[ -n "$pubkey" ] || { echo "updatePublicKey not found in internal/updater/verify.go" >&2; exit 1; }

for asset in "${ASSETS[@]}"; do
  curl -fsSL -o "${tmp}/v-${asset}" "${PKG}/${asset}"
  curl -fsSL -o "${tmp}/v-${asset}.minisig" "${PKG}/${asset}.minisig"
  minisign -V -P "$pubkey" -m "${tmp}/v-${asset}" -x "${tmp}/v-${asset}.minisig" >/dev/null 2>&1 \
    || { echo "verification FAILED for ${asset}" >&2; exit 1; }
  echo "verified ${asset} against the embedded updater key"
done
