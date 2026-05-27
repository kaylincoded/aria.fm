#!/usr/bin/env bash
# Fetch the pinned librespot-ffi cdylib into the go:embed dir, so builds
# don't recompile the Rust crate. librespot-ffi lives in its own repo now
# (gitlab.com/cmdly/librespot-ffi) and publishes liblibrespot_ffi.so to its
# generic package registry; the version is pinned in librespot-ffi.version.
#
# The .so is a compile-time go:embed dependency for every linux build
# (internal/librespot/loader_linux.go), so this runs before `go build`/`go
# test` — wired into the librespot:stage Task that the build tasks call.
#
# Local FFI development: export LIBRESPOT_FFI_SO=/path/to/liblibrespot_ffi.so
# to stage a local build (e.g. from a checkout of the librespot-ffi repo)
# instead of downloading the pinned release.
set -euo pipefail
cd "$(dirname "$0")/.."

DEST="internal/librespot/embedded/librespot_ffi.so"
mkdir -p "$(dirname "$DEST")"

if [ -n "${LIBRESPOT_FFI_SO:-}" ]; then
  echo "==> staging local cdylib: ${LIBRESPOT_FFI_SO}"
  cp "${LIBRESPOT_FFI_SO}" "$DEST"
  exit 0
fi

VER="$(tr -d '[:space:]' < librespot-ffi.version)"
URL="https://gitlab.com/api/v4/projects/cmdly%2Flibrespot-ffi/packages/generic/librespot-ffi/${VER}/liblibrespot_ffi.so"
echo "==> fetching librespot-ffi ${VER}"
curl --fail -sSL "$URL" -o "$DEST"
echo "==> ${DEST} ($(du -h "$DEST" | cut -f1))"
