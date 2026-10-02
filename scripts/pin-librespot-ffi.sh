#!/usr/bin/env bash
# Regenerate librespot-ffi.sha256 for the version in librespot-ffi.version
# (aria.fm-kpfi). Run it in the commit that bumps the version: it downloads
# every artifact the fetch script can ask for and records its sha256.
#
# This trusts the registry once, at bump time, so the bump's diff is where the
# hashes get looked at. Every fetch after that has to match them.
set -euo pipefail
cd "$(dirname "$0")/.."

VER="$(tr -d '[:space:]' < librespot-ffi.version)"
BASE="https://gitlab.com/api/v4/projects/cmdly%2Flibrespot-ffi/packages/generic/librespot-ffi/${VER}"
ARTIFACTS=(
  liblibrespot_ffi-darwin-arm64.dylib
  liblibrespot_ffi-darwin-x86_64.dylib
  liblibrespot_ffi-linux-aarch64.so
  liblibrespot_ffi-linux-x86_64.so
  librespot_ffi.dll
)

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT INT TERM
{
  sed -n '/^# version:/q;p' librespot-ffi.sha256
  echo "# version: ${VER}"
  for a in "${ARTIFACTS[@]}"; do
    echo "==> ${a}" >&2
    curl --fail -sSL "${BASE}/${a}" -o "$TMP/$a"
    if command -v sha256sum >/dev/null; then
      sha256sum "$TMP/$a" | cut -d' ' -f1 | tr -d '\n'
    else
      shasum -a 256 "$TMP/$a" | cut -d' ' -f1 | tr -d '\n'
    fi
    echo "  ${a}"
  done
} > "$TMP/pins"
mv "$TMP/pins" librespot-ffi.sha256
echo "==> wrote librespot-ffi.sha256 for ${VER}" >&2
