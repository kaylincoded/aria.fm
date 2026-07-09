#!/usr/bin/env bash
# Fetch the pinned librespot-ffi cdylib for a target platform, so builds
# don't recompile the Rust crate. librespot-ffi lives in its own repo now
# (gitlab.com/cmdly/librespot-ffi) and publishes cdylibs to its generic
# package registry; the version is pinned in librespot-ffi.version.
#
# Usage: scripts/fetch-librespot-ffi.sh [linux|windows]   (default: linux)
#   linux   — liblibrespot_ffi.so -> internal/librespot/embedded/librespot_ffi.so,
#             a compile-time go:embed dependency for every linux build
#             (internal/librespot/loader_linux.go), so this runs before
#             `go build`/`go test` — wired into the librespot:stage Task.
#   windows — librespot_ffi.dll -> internal/librespot/embedded/librespot_ffi.dll,
#             a runtime file (no go:embed on windows) that packaging ships
#             next to aria-server.exe for the loader's exe-adjacent lookup.
#
# Local FFI development: export LIBRESPOT_FFI_LIB=/path/to/<artifact> to stage
# a local build (e.g. from a checkout of the librespot-ffi repo) instead of
# downloading the pinned release. LIBRESPOT_FFI_SO is kept as a linux-only
# back-compat alias.
set -euo pipefail
cd "$(dirname "$0")/.."

TARGET="${1:-${TARGET_GOOS:-linux}}"
case "$TARGET" in
  linux)   ARTIFACT="liblibrespot_ffi.so"; DEST="internal/librespot/embedded/librespot_ffi.so" ;;
  windows) ARTIFACT="librespot_ffi.dll";  DEST="internal/librespot/embedded/librespot_ffi.dll" ;;
  *) echo "unsupported target: ${TARGET} (want linux|windows)" >&2; exit 2 ;;
esac
mkdir -p "$(dirname "$DEST")"

SRC="${LIBRESPOT_FFI_LIB:-}"
if [ -z "$SRC" ] && [ "$TARGET" = "linux" ]; then
  SRC="${LIBRESPOT_FFI_SO:-}"
fi
if [ -n "$SRC" ]; then
  echo "==> staging local cdylib: ${SRC}"
  cp "$SRC" "$DEST"
  exit 0
fi

VER="$(tr -d '[:space:]' < librespot-ffi.version)"
URL="https://gitlab.com/api/v4/projects/cmdly%2Flibrespot-ffi/packages/generic/librespot-ffi/${VER}/${ARTIFACT}"
echo "==> fetching librespot-ffi ${VER}"
if ! curl --fail -sSL "$URL" -o "$DEST"; then
  echo "==> fetch failed: ${URL}" >&2
  echo "==> note: the registry may not publish ${ARTIFACT} for ${VER} yet; stage a local build via LIBRESPOT_FFI_LIB=/path/to/${ARTIFACT}" >&2
  exit 1
fi
echo "==> ${DEST} ($(du -h "$DEST" | cut -f1))"
