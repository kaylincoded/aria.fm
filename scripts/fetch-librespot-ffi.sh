#!/usr/bin/env bash
# Fetch the pinned librespot-ffi cdylib (version in librespot-ffi.version,
# sha256 in librespot-ffi.sha256) from the gitlab.com/cmdly/librespot-ffi
# package registry, so builds don't recompile the Rust crate. Regenerate the
# sha256 file with scripts/pin-librespot-ffi.sh when bumping the version.
#
# Usage: scripts/fetch-librespot-ffi.sh [linux|windows|darwin] [arch]   (default: linux)
#   linux   -> internal/librespot/embedded/librespot_ffi.so, a go:embed
#             dependency, so this must run before `go build`/`go test`
#             (librespot:stage Task). Arch (x86_64|aarch64) defaults to the
#             host's; cross-builds must pass it.
#   windows -> internal/librespot/embedded/librespot_ffi.dll, a runtime file
#             shipped next to aria.fm.exe.
#   darwin  -> internal/librespot/embedded/librespot_ffi.dylib, a go:embed
#             dependency. Arch (arm64|x86_64) defaults to the host's only on
#             macOS; cross-staging must pass one. librespot-ffi's darwin CI lane
#             is allow_failure, so a tag can land without darwin artifacts.
#
# LIBRESPOT_FFI_LIB=/path/to/<artifact> stages a local build instead of the
# pinned release. LIBRESPOT_FFI_SO is a linux-only back-compat alias.
set -euo pipefail
cd "$(dirname "$0")/.."
# Reads from gitlab.com authenticate when they can (aria.fm-a4dg).
. scripts/gitlab-curl.sh

TARGET="${1:-${TARGET_GOOS:-linux}}"
# A universal mac build embeds a universal dylib, which package-native.sh
# lipos from the two single-arch ones, so darwin is staged once per arch.
ARCH="${2:-}"

# hash_file prints a sha256 of $1, or nothing if no hasher is available.
# sha256sum is GNU/git-bash, shasum is the macOS spelling; an empty result
# disables the staging cache below rather than weakening it.
hash_file() {
  if command -v sha256sum >/dev/null; then
    sha256sum "$1" | cut -d' ' -f1
  elif command -v shasum >/dev/null; then
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

# Normalize a machine name to the arch spelling the registry uses.
norm_arch() {
  case "$1" in
    x86_64|amd64)  echo x86_64 ;;
    aarch64|arm64) echo aarch64 ;;
    *) echo "unsupported arch: $1 (want x86_64|aarch64)" >&2; exit 2 ;;
  esac
}

# LEGACY_ARTIFACT is the pre-arch-suffix name, a fallback for pinned versions
# that predate the per-arch linux artifacts.
LEGACY_ARTIFACT=""
# GATE_ARCH selects which ISA family check_isa looks for; see check_isa.
GATE_ARCH="x86_64"

case "$TARGET" in
  linux)
    DEST="internal/librespot/embedded/librespot_ffi.so"
    GATE_ARCH="$(norm_arch "${ARCH:-$(uname -m)}")"
    case "$GATE_ARCH" in
      x86_64)
        ARTIFACT="liblibrespot_ffi-linux-x86_64.so"
        LEGACY_ARTIFACT="liblibrespot_ffi.so" ;;
      aarch64)
        # No legacy fallback: the unsuffixed name has always been x86_64.
        ARTIFACT="liblibrespot_ffi-linux-aarch64.so" ;;
    esac ;;
  windows) ARTIFACT="librespot_ffi.dll";       DEST="internal/librespot/embedded/librespot_ffi.dll" ;;
  darwin)
    DEST="internal/librespot/embedded/librespot_ffi.dylib"
    # Default to the host arch only on macOS: librespot:stage passes no arch,
    # and a linux builder's arch would be a silent wrong-arch embed.
    # macOS uname -m already uses the registry spellings.
    if [ -z "$ARCH" ] && [ "$(uname -s)" = "Darwin" ]; then
      ARCH="$(uname -m)"
    fi
    case "$ARCH" in
      arm64)  ARTIFACT="liblibrespot_ffi-darwin-arm64.dylib";  GATE_ARCH="aarch64" ;;
      x86_64) ARTIFACT="liblibrespot_ffi-darwin-x86_64.dylib"; GATE_ARCH="x86_64" ;;
      # Cross-staging with no arch: valid only via LIBRESPOT_FFI_LIB, so gate
      # on the host arch, which a locally built dylib will have.
      "")     ARTIFACT="";                                     GATE_ARCH="$(norm_arch "$(uname -m)")" ;;
      *) echo "unsupported darwin arch: ${ARCH} (want arm64|x86_64)" >&2; exit 2 ;;
    esac ;;
  *) echo "unsupported target: ${TARGET} (want linux|windows|darwin)" >&2; exit 2 ;;
esac
mkdir -p "$(dirname "$DEST")"
# Records what DEST holds so a repeat run can skip the download. Keyed on
# version + artifact + sha256: both darwin arches share DEST, so the artifact
# name keeps a universal build from shipping x86_64 in the arm64 half, and the
# hash catches a swapped dylib, since a cache hit skips the ISA gate.
STAMP="$(dirname "$DEST")/.$(basename "$DEST").stamp"

# elf_arch <file> prints this ELF's architecture in GATE_ARCH vocabulary, or
# nothing for a non-ELF or an architecture we don't gate. Parses the header
# because objdump only names architectures the host's BFD supports (an x86
# runner reads an aarch64 cdylib as 'elf64-little').
elf_arch() {
  local magic lo hi m
  magic="$(od -An -c -N4 "$1" 2>/dev/null | tr -d ' \n')"
  [ "$magic" = '177ELF' ] || return 0
  # e_machine: 2 bytes at offset 18, little-endian on every target we ship.
  read -r lo hi <<<"$(od -An -tu1 -j18 -N2 "$1" 2>/dev/null)"
  [ -n "${lo:-}" ] && [ -n "${hi:-}" ] || return 0
  m=$(( lo + hi * 256 ))
  case "$m" in
    62)  echo x86_64 ;;   # EM_X86_64
    183) echo aarch64 ;;  # EM_AARCH64
  esac
}

# macho_arch <file> is the Mach-O counterpart of elf_arch. `otool -f` prints
# nothing for a thin dylib, so without this a mac with no llvm-objdump would
# assert nothing about the arch. Thin 64-bit little-endian only; fat and 32-bit
# shapes yield nothing and fall through to the disassembler check.
macho_arch() {
  local magic b0 b1 b2 b3 cpu
  magic="$(od -An -tx1 -N4 "$1" 2>/dev/null | tr -d ' \n')"
  [ "$magic" = 'cffaedfe' ] || return 0
  # cputype: 4 bytes at offset 4, little-endian. Composed by hand rather than
  # with od --endian, which is a GNU extension the macOS od does not have.
  read -r b0 b1 b2 b3 <<<"$(od -An -tu1 -j4 -N4 "$1" 2>/dev/null)"
  [ -n "${b3:-}" ] || return 0
  cpu=$(( b0 + b1 * 256 + b2 * 65536 + b3 * 16777216 ))
  case "$cpu" in
    16777223) echo x86_64 ;;   # CPU_TYPE_X86_64 = CPU_TYPE_I386 | CPU_ARCH_ABI64
    16777228) echo aarch64 ;;  # CPU_TYPE_ARM64  = CPU_TYPE_ARM  | CPU_ARCH_ABI64
  esac
}

# artifact_arch <file> prints the artifact's arch in GATE_ARCH vocabulary, or
# nothing when its header can't be identified.
artifact_arch() {
  local a
  a="$(elf_arch "$1")"
  [ -n "$a" ] || a="$(macho_arch "$1")"
  [ -n "$a" ] && echo "$a"
  return 0
}

# check_isa refuses a cdylib that is the wrong arch or uses a wider ISA than
# the target baseline, which SIGILLs on baseline consumer CPUs (aria.fm-783).
# librespot-ffi CI runs the same gate at publish; this is the embed-side
# backstop and the only gate for LIBRESPOT_FFI_LIB staging.
#
#   x86_64   AVX-512, spotted by zmm register operands.
#   aarch64  SVE/SVE2, spotted by predicate-setup and vector load/store
#            mnemonics. Baseline is ARMv8.0-A (Cortex-A72 / RPi 4).
#
# Bare z-register operands are not matched on aarch64: linear disassembly
# decodes data in .text as instructions and yields phantom SVE hits.
#
# The gate stays clean only because the cdylib links OpenSSL dynamically;
# shipped aarch64 libcrypto carries runtime-dispatched SVE. A static OpenSSL
# would need a symbol allowlist, not dropping the gate.
check_isa() {
  # Before choosing a disassembler: that step returns early when none is
  # available, and the arch check must still run in that cross-build case.
  # Unreadable headers (PE, fat Mach-O) fall through to the format check below.
  local actual
  actual="$(artifact_arch "$1")"
  if [ -n "$actual" ] && [ "$actual" != "$GATE_ARCH" ]; then
    echo "error: $1 is ${actual} but was requested as ${GATE_ARCH} — wrong-arch cdylib, refusing to stage" >&2
    rm -f "$DEST"
    exit 1
  fi

  # binutils objdump only parses ELF; a Mach-O dylib needs llvm-objdump, or
  # otool when this runs on macOS itself (aria.fm-783).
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
    # Plain objdump only disassembles the host's arch; on a foreign arch it
    # would count zero matches and pass vacuously. Skip instead, since
    # librespot-ffi CI already gated the artifact with a cross-objdump.
    local host_arch cross
    host_arch="$(norm_arch "$(uname -m)")"
    if [ "$GATE_ARCH" = "$host_arch" ]; then
      if ! command -v objdump >/dev/null; then
        echo "==> WARNING: objdump not found — skipping ISA check on $1" >&2
        return 0
      fi
      disasm=(objdump -d)
    else
      cross="${GATE_ARCH}-linux-gnu-objdump"
      if command -v "$cross" >/dev/null; then
        disasm=("$cross" -d)
      else
        echo "==> WARNING: ${cross} not found — skipping ISA check on $1" >&2
        echo "             (${GATE_ARCH} artifact on a ${host_arch} host; librespot-ffi CI gated it at publish)" >&2
        return 0
      fi
    fi
  fi

  local pattern isa
  case "$GATE_ARCH" in
    x86_64)
      pattern='zmm'
      isa='AVX-512' ;;
    aarch64)
      # inc[bhwd]/dec[bhwd] are omitted: x86 AT&T syntax uses the same
      # spellings, and real SVE codegen always carries ptrue/whilelo/ld1*/st1*.
      pattern='\b(ptrue|pfalse|whilelo|whilelt|whilels|whilele|whilehi|whilehs|rdvl|addvl|addpl|cnt[bhwd]|ld1r?[bhwd]|ldnf1[bhwd]|ldff1[bhwd]|st1[bhwd]|stnt1[bhwd])\b'
      isa='SVE/SVE2' ;;
    *)
      echo "error: unknown GATE_ARCH '${GATE_ARCH}' — refusing to stage unchecked" >&2
      rm -f "$DEST"
      exit 2 ;;
  esac

  # The header check repeats the one above. The format-string fallback is only
  # for headers we can't parse, since it reports what the host can name, not
  # what the file is.
  local actual
  actual="$(artifact_arch "$1")"
  if [ -n "$actual" ]; then
    if [ "$actual" != "$GATE_ARCH" ]; then
      echo "error: $1 is ${actual} but was requested as ${GATE_ARCH} — wrong-arch cdylib, refusing to stage" >&2
      rm -f "$DEST"
      exit 1
    fi
  else
    # Best-effort: the format line varies by disassembler.
    local fmt
    # head -1 SIGPIPEs sed/objdump, which pipefail would turn into an abort;
    # the format string is already captured, so swallow it.
    fmt="$("${disasm[0]}" -f "$1" 2>/dev/null | sed -n 's/.*file format //p' | head -1 || true)"
    if [ -n "$fmt" ]; then
      case "${GATE_ARCH}|${fmt}" in
        x86_64\|*x86-64*|x86_64\|*x86_64*) ;;
        aarch64\|*aarch64*|aarch64\|*arm64*) ;;
        *)
          echo "error: $1 is '${fmt}' but was requested as ${GATE_ARCH} — wrong-arch cdylib, refusing to stage" >&2
          rm -f "$DEST"
          exit 1 ;;
      esac
    fi
  fi

  local count
  count="$("${disasm[@]}" "$1" | grep -cE "$pattern" || true)"
  if [ "$count" -ne 0 ]; then
    echo "error: $1 contains ${count} ${isa} instructions — refusing to stage (aria.fm-783)" >&2
    echo "       rebuild with a baseline-std toolchain (librespot-ffi/rust-toolchain.toml + rustup)" >&2
    rm -f "$DEST"
    exit 1
  fi
  echo "==> ISA check OK (${GATE_ARCH}): no ${isa} in $1"
}

SRC="${LIBRESPOT_FFI_LIB:-}"
if [ -z "$SRC" ] && [ "$TARGET" = "linux" ]; then
  SRC="${LIBRESPOT_FFI_SO:-}"
fi
# Per-arch vars win for darwin: one LIBRESPOT_FFI_LIB would put the same
# dylib in both halves of the universal one.
if [ "$TARGET" = "darwin" ]; then
  case "$ARCH" in
    arm64)  SRC="${LIBRESPOT_FFI_LIB_ARM64:-$SRC}" ;;
    x86_64) SRC="${LIBRESPOT_FFI_LIB_X86_64:-$SRC}" ;;
  esac
fi
if [ -n "$SRC" ]; then
  echo "==> staging local cdylib: ${SRC}"
  cp "$SRC" "$DEST"
  # A stale stamp would let the next plain run keep this local build while
  # reporting the pinned version.
  rm -f "$STAMP"
  check_isa "$DEST"
  exit 0
fi

if [ -z "$ARTIFACT" ]; then
  echo "error: darwin registry fetch needs an arch — 'fetch-librespot-ffi.sh darwin arm64|x86_64'," >&2
  echo "       or stage a local dylib with LIBRESPOT_FFI_LIB=/path/to/liblibrespot_ffi.dylib" >&2
  exit 2
fi
VER="$(tr -d '[:space:]' < librespot-ffi.version)"
# LIBRESPOT_FFI_BASE_URL points the download elsewhere (the tests use a
# file:// registry). Safe: whatever it serves must still match the pin.
BASE="${LIBRESPOT_FFI_BASE_URL:-https://gitlab.com/api/v4/projects/cmdly%2Flibrespot-ffi/packages/generic/librespot-ffi/${VER}}"

# Every registry artifact must match the sha256 pinned in librespot-ffi.sha256
# (aria.fm-kpfi). The pin file names its version, so a bump that forgets to
# regenerate it fails here.
PINS="librespot-ffi.sha256"
PINS_VER="$(sed -n 's/^# version: *//p' "$PINS" 2>/dev/null | tr -d '[:space:]')"
if [ "$PINS_VER" != "$VER" ]; then
  echo "error: ${PINS} pins ${PINS_VER:-nothing} but librespot-ffi.version is ${VER}; regenerate it with scripts/pin-librespot-ffi.sh" >&2
  exit 1
fi
pinned_sha() { awk -v a="$1" '!/^#/ && $2 == a { print $1 }' "$PINS"; }

# verify_pin refuses the downloaded DEST unless its sha256 is the one pinned
# for artifact $1. It runs before the ISA gate and the stamp, so refused bytes
# are never gated, stamped or left staged.
verify_pin() {
  local want got
  want="$(pinned_sha "$1")"
  got="$(hash_file "$DEST")"
  if [ -z "$want" ]; then
    echo "error: no pinned sha256 for $1 at ${VER} in ${PINS}" >&2
    rm -f "$DEST" "$STAMP"
    exit 1
  fi
  if [ "$got" != "$want" ]; then
    echo "error: sha256 mismatch for $1 at ${VER}: got ${got:-nothing (no sha256sum or shasum found)}, pinned ${want}" >&2
    rm -f "$DEST" "$STAMP"
    exit 1
  fi
  echo "==> sha256 matches the pin for $1"
}

# A cache hit skips the download and the ISA gate (~3.5s of disassembly on
# every `task dev`/`test`/`build`); the stamped sha256 proves these bytes
# already passed it. They must also match the pin, since a stamp is just a
# file that could be rewritten to match changed bytes (aria.fm-kpfi).
STAMP_WANT=""
if [ -f "$DEST" ] && [ -f "$STAMP" ]; then
  DEST_HASH="$(hash_file "$DEST")"
  if [ -n "$DEST_HASH" ]; then
    STAMP_WANT="${VER} ${ARTIFACT} ${DEST_HASH}"
    if [ "$(cat "$STAMP")" = "$STAMP_WANT" ] && [ "$DEST_HASH" = "$(pinned_sha "$ARTIFACT")" ]; then
      echo "==> up to date: ${DEST} (${VER}, ${ARTIFACT})"
      exit 0
    fi
  fi
fi

# stamp_dest records what we just staged, so the next run can skip. Written
# only after check_isa has passed, so a cache hit can safely imply "gated".
stamp_dest() {
  local h
  h="$(hash_file "$DEST")"
  if [ -n "$h" ]; then
    echo "${VER} $1 ${h}" > "$STAMP"
  else
    rm -f "$STAMP"
  fi
}

echo "==> fetching librespot-ffi ${VER} (${ARTIFACT})"
# -s without -S: a 404 is expected for versions that predate the arch split,
# and curl's raw error reads as a build failure.
if ! gitlab_curl --fail -sL "${BASE}/${ARTIFACT}" -o "$DEST"; then
  # x86_64 only; see LEGACY_ARTIFACT.
  if [ -n "$LEGACY_ARTIFACT" ] && gitlab_curl --fail -sSL "${BASE}/${LEGACY_ARTIFACT}" -o "$DEST"; then
    echo "==> ${ARTIFACT} not published for ${VER}; used legacy name ${LEGACY_ARTIFACT}"
    verify_pin "$LEGACY_ARTIFACT"
    check_isa "$DEST"
    # Stamped under the requested name so this path caches too; safe because
    # registry versions are immutable.
    stamp_dest "$ARTIFACT"
    echo "==> ${DEST} ($(du -h "$DEST" | cut -f1))"
    exit 0
  fi
  echo "==> fetch failed: ${BASE}/${ARTIFACT}" >&2
  echo "==> note: the registry may not publish ${ARTIFACT} for ${VER} yet; stage a local build via LIBRESPOT_FFI_LIB=/path/to/${ARTIFACT}" >&2
  exit 1
fi
verify_pin "$ARTIFACT"
check_isa "$DEST"
stamp_dest "$ARTIFACT"
echo "==> ${DEST} ($(du -h "$DEST" | cut -f1))"
