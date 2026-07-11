#!/usr/bin/env bash
# Fetch the pinned librespot-ffi cdylib for a target platform, so builds
# don't recompile the Rust crate. librespot-ffi lives in its own repo now
# (gitlab.com/cmdly/librespot-ffi) and publishes cdylibs to its generic
# package registry; the version is pinned in librespot-ffi.version.
#
# Usage: scripts/fetch-librespot-ffi.sh [linux|windows|darwin]   (default: linux)
#   linux   — liblibrespot_ffi.so -> internal/librespot/embedded/librespot_ffi.so,
#             a compile-time go:embed dependency for every linux build
#             (internal/librespot/loader_linux.go), so this runs before
#             `go build`/`go test` — wired into the librespot:stage Task.
#   windows — librespot_ffi.dll -> internal/librespot/embedded/librespot_ffi.dll,
#             a runtime file (no go:embed on windows) that packaging ships
#             next to aria-server.exe for the loader's exe-adjacent lookup.
#   darwin  — liblibrespot_ffi.dylib -> internal/librespot/embedded/librespot_ffi.dylib,
#             a compile-time go:embed dependency like linux
#             (internal/librespot/loader_darwin.go). The registry does not
#             publish darwin artifacts yet (aria.fm-tkl) — until librespot-ffi
#             CI gains a mac lane, stage a VM-built dylib via LIBRESPOT_FFI_LIB;
#             the fetch failure below prints that hint.
#
# Local FFI development: export LIBRESPOT_FFI_LIB=/path/to/<artifact> to stage
# a local build (e.g. from a checkout of the librespot-ffi repo) instead of
# downloading the pinned release. LIBRESPOT_FFI_SO is kept as a linux-only
# back-compat alias.
set -euo pipefail
cd "$(dirname "$0")/.."

TARGET="${1:-${TARGET_GOOS:-linux}}"
case "$TARGET" in
  linux)   ARTIFACT="liblibrespot_ffi.so";     DEST="internal/librespot/embedded/librespot_ffi.so" ;;
  windows) ARTIFACT="librespot_ffi.dll";       DEST="internal/librespot/embedded/librespot_ffi.dll" ;;
  darwin)  ARTIFACT="liblibrespot_ffi.dylib";  DEST="internal/librespot/embedded/librespot_ffi.dylib" ;;
  *) echo "unsupported target: ${TARGET} (want linux|windows|darwin)" >&2; exit 2 ;;
esac
mkdir -p "$(dirname "$DEST")"

# check_isa refuses cdylibs containing AVX-512 instructions before they get
# embedded/shipped: the artifacts run on baseline x86-64 consumer CPUs, and a
# std/dep compiled for a wider ISA SIGILLs there. A CachyOS znver4-built std
# once put ungated AVX-512 in an locally staged cdylib and crashed an
# AVX2-only machine at first FFI call (aria.fm-783). librespot-ffi CI runs
# the same gate before publishing; this is the embed-side backstop, and the
# only gate for LIBRESPOT_FFI_LIB local staging.
check_isa() {
  # binutils objdump only parses ELF — a Mach-O dylib needs llvm-objdump, or
  # otool when this runs on macOS itself (LIBRESPOT_FFI_LIB staging in the
  # test VM). Either disassembler feeds the same zmm grep (aria.fm-783).
  local -a disasm
  if [ "$TARGET" = "darwin" ]; then
    if command -v llvm-objdump >/dev/null; then
      disasm=(llvm-objdump -d)
    elif command -v otool >/dev/null; then
      disasm=(otool -tv)
    else
      echo "==> WARNING: llvm-objdump/otool not found — skipping ISA check on $1" >&2
      return 0
    fi
  else
    if ! command -v objdump >/dev/null; then
      echo "==> WARNING: objdump not found — skipping ISA check on $1" >&2
      return 0
    fi
    disasm=(objdump -d)
  fi
  local count
  count="$("${disasm[@]}" "$1" | grep -c 'zmm' || true)"
  if [ "$count" -ne 0 ]; then
    echo "error: $1 contains ${count} AVX-512 (zmm) instructions — refusing to stage (aria.fm-783)" >&2
    echo "       rebuild with a baseline-std toolchain (librespot-ffi/rust-toolchain.toml + rustup)" >&2
    rm -f "$DEST"
    exit 1
  fi
  echo "==> ISA check OK: no AVX-512 in $1"
}

SRC="${LIBRESPOT_FFI_LIB:-}"
if [ -z "$SRC" ] && [ "$TARGET" = "linux" ]; then
  SRC="${LIBRESPOT_FFI_SO:-}"
fi
if [ -n "$SRC" ]; then
  echo "==> staging local cdylib: ${SRC}"
  cp "$SRC" "$DEST"
  check_isa "$DEST"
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
check_isa "$DEST"
echo "==> ${DEST} ($(du -h "$DEST" | cut -f1))"
