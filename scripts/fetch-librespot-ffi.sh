#!/usr/bin/env bash
# Fetch the pinned librespot-ffi cdylib for a target platform, so builds
# don't recompile the Rust crate. librespot-ffi lives in its own repo now
# (gitlab.com/cmdly/librespot-ffi) and publishes cdylibs to its generic
# package registry; the version is pinned in librespot-ffi.version, and each
# artifact's sha256 in librespot-ffi.sha256 (regenerate that file with
# scripts/pin-librespot-ffi.sh when bumping the version).
#
# Usage: scripts/fetch-librespot-ffi.sh [linux|windows|darwin]   (default: linux)
#   linux   — liblibrespot_ffi-linux-<arch>.so -> internal/librespot/embedded/librespot_ffi.so,
#             a compile-time go:embed dependency for every linux build
#             (internal/librespot/loader_linux.go), so this runs before
#             `go build`/`go test` — wired into the librespot:stage Task.
#             Takes an optional arch (x86_64|aarch64) like darwin does,
#             defaulting to the HOST arch — so `task dev`/`task test` on an
#             arm64 box (Fedora Asahi) stages the right cdylib with no flags,
#             while an x86 CI runner keeps getting x86_64. Cross-builds must
#             pass it explicitly (package-electron.sh does).
#   windows — librespot_ffi.dll -> internal/librespot/embedded/librespot_ffi.dll,
#             a runtime file (no go:embed on windows) that packaging ships
#             next to aria-server.exe for the loader's exe-adjacent lookup.
#   darwin  — liblibrespot_ffi.dylib -> internal/librespot/embedded/librespot_ffi.dylib,
#             a compile-time go:embed dependency like linux
#             (internal/librespot/loader_darwin.go). Takes an arch
#             (arm64|x86_64), defaulting to the HOST arch when run on macOS so
#             `task dev`/`task test` work in a plain mac checkout; a universal
#             build passes it explicitly, once per sidecar. Cross-staging
#             darwin from a non-darwin host has no host arch to fall back on
#             and must pass one, or stage a local dylib via LIBRESPOT_FFI_LIB.
#             librespot-ffi CI does publish darwin artifacts now, but its
#             build-darwin lane is allow_failure — so a tag can still land
#             without them, and the fetch failure below prints that hint.
#
# Local FFI development: export LIBRESPOT_FFI_LIB=/path/to/<artifact> to stage
# a local build (e.g. from a checkout of the librespot-ffi repo) instead of
# downloading the pinned release. LIBRESPOT_FFI_SO is kept as a linux-only
# back-compat alias.
set -euo pipefail
cd "$(dirname "$0")/.."

TARGET="${1:-${TARGET_GOOS:-linux}}"
# darwin takes a second arg (arm64|x86_64): a universal mac build lipo's one
# sidecar per arch, each go:embed'ing its own-arch cdylib, so the registry must
# publish liblibrespot_ffi-darwin-{arm64,x86_64}.dylib. Local/VM builds stage
# per-arch via LIBRESPOT_FFI_LIB_ARM64 / LIBRESPOT_FFI_LIB_X86_64 (the plain
# LIBRESPOT_FFI_LIB still works for a single-arch smoke build).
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

# LEGACY_ARTIFACT is the pre-arch-suffix name, tried as a fallback so pinned
# librespot-ffi versions published before the linux lanes were split still
# resolve (the registry now publishes both names for x86_64).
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
        # No legacy fallback: the unsuffixed name has always been x86_64, so
        # falling back to it here would silently embed a wrong-arch cdylib
        # that only fails at dlopen on the user's machine.
        ARTIFACT="liblibrespot_ffi-linux-aarch64.so" ;;
    esac ;;
  windows) ARTIFACT="librespot_ffi.dll";       DEST="internal/librespot/embedded/librespot_ffi.dll" ;;
  darwin)
    DEST="internal/librespot/embedded/librespot_ffi.dylib"
    # Default to the HOST arch when running ON macOS, for the same reason the
    # linux branch does: `task dev`/`task test`/`task build` stage via
    # librespot:stage with TARGET={{OS}} and no arch, so without this a plain
    # mac checkout cannot run any of them. macOS spells uname -m arm64/x86_64
    # already — the exact registry spellings — so no normalization is needed.
    #
    # Guarded on the host being darwin rather than defaulting unconditionally:
    # cross-staging darwin from a linux builder would otherwise pick up the
    # BUILDER's arch, which is a silent wrong-arch embed rather than a default.
    # Those callers (package-electron.sh) pass the arch explicitly; anything
    # else still gets the "needs an arch" error below.
    if [ -z "$ARCH" ] && [ "$(uname -s)" = "Darwin" ]; then
      ARCH="$(uname -m)"
    fi
    case "$ARCH" in
      arm64)  ARTIFACT="liblibrespot_ffi-darwin-arm64.dylib";  GATE_ARCH="aarch64" ;;
      x86_64) ARTIFACT="liblibrespot_ffi-darwin-x86_64.dylib"; GATE_ARCH="x86_64" ;;
      # Reachable only when cross-staging from a non-darwin host, where the
      # arch is unknowable; valid solely via LIBRESPOT_FFI_LIB. Gate on the
      # host arch, which is the arch a locally built dylib will have.
      "")     ARTIFACT="";                                     GATE_ARCH="$(norm_arch "$(uname -m)")" ;;
      *) echo "unsupported darwin arch: ${ARCH} (want arm64|x86_64)" >&2; exit 2 ;;
    esac ;;
  *) echo "unsupported target: ${TARGET} (want linux|windows|darwin)" >&2; exit 2 ;;
esac
mkdir -p "$(dirname "$DEST")"
# Records what the currently staged DEST actually is, so a repeat run can skip
# the download. Keyed on VERSION + ARTIFACT + sha256 — all three, because:
#   version   a pin bump must re-fetch;
#   artifact  DEST is one path shared by both darwin arches, so a universal
#             build staging arm64 then x86_64 at the SAME version must NOT
#             hit the cache — that is exactly how the arm64 half ends up
#             shipping x86_64 code;
#   sha256    catches a hand-swapped or truncated dylib, since a cache hit
#             skips the ISA gate below.
STAMP="$(dirname "$DEST")/.$(basename "$DEST").stamp"

# check_isa refuses cdylibs built for a wider ISA than their target's baseline
# before they get embedded/shipped: a std/dep compiled for a wider ISA SIGILLs
# on baseline consumer parts. A CachyOS znver4-built std once put ungated
# AVX-512 in a locally staged cdylib and crashed an AVX2-only machine at first
# FFI call (aria.fm-783). librespot-ffi CI runs the same gate before
# publishing; this is the embed-side backstop, and the only gate for
# LIBRESPOT_FFI_LIB local staging.
#
# The gate is per-architecture (GATE_ARCH), because the instruction families
# differ and a single grep cannot cover both:
#
#   x86_64   AVX-512, spotted by zmm register operands.
#   aarch64  SVE/SVE2, spotted by predicate-setup and vector load/store
#            mnemonics. Baseline is ARMv8.0-A, so an artifact built with
#            -mcpu=apple-m2 or +sve faults on a Cortex-A72 / RPi 4.
#
# Deliberately NOT matched on aarch64: bare z-register operands (z0.s, z1.d).
# Linear disassembly decodes data embedded in .text as instructions, and the
# SVE encoding space is dense enough that ordinary data yields phantom hits —
# /usr/bin/go on Fedora aarch64 produces 6, despite containing no SVE at all.
# Predicate setup and vector memory ops are the discriminating signal.
#
# Before this split the zmm grep ran against every artifact and passed
# vacuously on the ARM ones — a green gate that checked nothing.
#
# Caveat worth knowing: runtime-dispatched SVE is already common in shipped
# aarch64 libraries (measured on Fedora 44 aarch64 — electron 42 carries 1209
# SVE instructions, libcrypto.so.3 carries 129). This gate stays clean only
# because the cdylib links OpenSSL dynamically, keeping those kernels out of
# our artifact; a vendored/static OpenSSL would trip it as a false positive.
# The fix then is a symbol allowlist, not dropping the gate.
# elf_arch <file> — print this ELF's architecture in our vocabulary, or nothing
# for a non-ELF or an architecture we don't gate.
#
# Reads e_machine straight out of the ELF header rather than asking objdump,
# because objdump's answer depends on the HOST: GNU binutils only names
# architectures its BFD was built with, so an x86 runner reads a perfectly good
# aarch64 cdylib as the generic 'elf64-little'. That cost a release — the
# v0.6.5 build:linux-arm64 lane rejected a correct artifact with
# "is 'elf64-little' but was requested as aarch64". Parsing the file is
# host-independent and needs nothing but od.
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

# macho_arch <file> — the Mach-O counterpart of elf_arch: print this dylib's
# architecture in our vocabulary, or nothing for a shape we don't gate.
#
# Same reasoning as elf_arch, and the reason that function exists at all: the
# disassembler's "file format" line is the HOST's opinion, not the file's. On
# darwin the gap is wider than on linux, because the fallback disassembler is
# otool, and `otool -f` prints the FAT header — nothing at all for the thin
# dylibs we publish. So on a mac with no llvm-objdump the format-string check
# further down sees an empty string and asserts nothing: a green gate that
# cannot see, which is the same failure mode the elf_arch commit removed for
# ELF. Parsing the header needs nothing but od and is host-independent.
#
# Thin 64-bit Mach-O only (MH_MAGIC_64, little-endian on disk). A fat wrapper
# (0xcafebabe) and 32-bit (0xcefaedfe) are shapes librespot-ffi does not
# publish; they yield nothing here and fall through to the old fallback.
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

# artifact_arch <file> — the architecture of a staged artifact, whatever its
# container, in GATE_ARCH vocabulary. Empty means "not a shape we can identify
# from its header", which is the only case that still needs the disassembler.
artifact_arch() {
  local a
  a="$(elf_arch "$1")"
  [ -n "$a" ] || a="$(macho_arch "$1")"
  [ -n "$a" ] && echo "$a"
  return 0
}

check_isa() {
  # Assert the artifact IS the architecture we are about to gate it as, BEFORE
  # choosing a disassembler. This reads the ELF header directly (see elf_arch),
  # so it needs no tooling and cannot be skipped.
  #
  # Order matters: the disassembler selection below returns early when no
  # capable objdump exists, and while this check sat after it the assertion was
  # unreachable in exactly the cross-build case it exists to protect — an
  # aarch64 lane on an x86 runner with no cross-binutils staged whatever it was
  # given, wrong arch and all, and only failed at dlopen on the user's machine.
  #
  # Inputs whose header we cannot read (PE, a fat Mach-O) yield nothing here
  # and fall through to the format-string check further down, which does need a
  # disassembler.
  local actual
  actual="$(artifact_arch "$1")"
  if [ -n "$actual" ] && [ "$actual" != "$GATE_ARCH" ]; then
    echo "error: $1 is ${actual} but was requested as ${GATE_ARCH} — wrong-arch cdylib, refusing to stage" >&2
    rm -f "$DEST"
    exit 1
  fi

  # binutils objdump only parses ELF — a Mach-O dylib needs llvm-objdump, or
  # otool when this runs on macOS itself (LIBRESPOT_FFI_LIB staging in the
  # test VM). Either disassembler feeds the same grep (aria.fm-783).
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
    # Plain objdump can only disassemble architectures its BFD supports, which
    # in practice means the host's. Staging an aarch64 cdylib on an x86 runner
    # (the build:linux-arm64 cross-build) therefore needs the cross binutils;
    # without them objdump emits nothing useful and the grep below would count
    # zero matches and pass vacuously — a gate that is green precisely because
    # it cannot see.
    #
    # Skipping is the honest outcome when no capable disassembler exists. This
    # gate is a staging-side backstop; librespot-ffi's own CI runs the same
    # check with the matching cross-objdump before publishing, so the artifact
    # has already been gated once at the source.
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
      # inc[bhwd]/dec[bhwd] are deliberately absent even though they are real
      # SVE mnemonics: x86 AT&T syntax spells its increment/decrement forms
      # incb/incw/decb/decw, so including them makes an x86 artifact "contain
      # SVE". Any real SVE codegen carries ptrue/whilelo/ld1*/st1* anyway, so
      # dropping them costs no detection.
      pattern='\b(ptrue|pfalse|whilelo|whilelt|whilels|whilele|whilehi|whilehs|rdvl|addvl|addpl|cnt[bhwd]|ld1r?[bhwd]|ldnf1[bhwd]|ldff1[bhwd]|st1[bhwd]|stnt1[bhwd])\b'
      isa='SVE/SVE2' ;;
    *)
      echo "error: unknown GATE_ARCH '${GATE_ARCH}' — refusing to stage unchecked" >&2
      rm -f "$DEST"
      exit 2 ;;
  esac

  # Assert the artifact IS the architecture we are about to gate it as. Without
  # this, a wrong-arch cdylib (staged via LIBRESPOT_FFI_LIB, or a registry
  # mixup) gets embedded and only fails at dlopen on the user's machine.
  #
  # For ELF and Mach-O this reads the header directly, which is exact and
  # host-independent — see elf_arch/macho_arch. The objdump format string is
  # NOT usable here: it reports what the host's BFD can name, not what the file
  # is, and `otool -f` does not report it at all for a thin dylib.
  local actual
  actual="$(artifact_arch "$1")"
  if [ -n "$actual" ]; then
    if [ "$actual" != "$GATE_ARCH" ]; then
      echo "error: $1 is ${actual} but was requested as ${GATE_ARCH} — wrong-arch cdylib, refusing to stage" >&2
      rm -f "$DEST"
      exit 1
    fi
  else
    # Non-ELF (Mach-O, PE) or an architecture we don't gate. Fall back to the
    # disassembler's format line, which is all Mach-O offers; still best-effort,
    # since that output varies by disassembler.
    local fmt
    # head -1 closing the pipe SIGPIPEs sed/objdump; under set -o pipefail that
    # non-zero exit would abort the whole fetch (set -e) — the format string is
    # already captured by then, so swallow it (aria.fm release 0.6.6 mac build).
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
# darwin universal builds stage one dylib PER ARCH (package-electron.sh calls
# this once per sidecar): a single LIBRESPOT_FFI_LIB would embed the same
# dylib in both sidecars and the arm64 half would ship x86_64 code. The
# arch-suffixed vars win over the generic one so a VM/local build can run
# package-electron.sh mac end-to-end (v0.5.8 was hand-staged without these).
if [ "$TARGET" = "darwin" ]; then
  case "$ARCH" in
    arm64)  SRC="${LIBRESPOT_FFI_LIB_ARM64:-$SRC}" ;;
    x86_64) SRC="${LIBRESPOT_FFI_LIB_X86_64:-$SRC}" ;;
  esac
fi
if [ -n "$SRC" ]; then
  echo "==> staging local cdylib: ${SRC}"
  cp "$SRC" "$DEST"
  # Drop the stamp: a locally staged dylib has no registry identity, and
  # leaving a stale one would let the NEXT plain run see a "cache hit" and
  # keep this local build while reporting the pinned version — silently
  # testing the wrong cdylib.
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
# LIBRESPOT_FFI_BASE_URL points the download elsewhere (the fixture table uses
# a file:// registry). Safe to honor: whatever it serves still has to match
# the pinned sha256.
BASE="${LIBRESPOT_FFI_BASE_URL:-https://gitlab.com/api/v4/projects/cmdly%2Flibrespot-ffi/packages/generic/librespot-ffi/${VER}}"

# Every registry artifact must match the sha256 pinned in librespot-ffi.sha256
# (aria.fm-kpfi). Without the pin, whatever the registry served under ${VER}
# was embedded into every build. The pin file names the version it was
# written for, so a bump that forgets to regenerate it fails here instead.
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

# Already staged? Skip the download AND the ISA gate. The gate is the
# expensive half (it disassembles the whole cdylib — ~3.5s vs ~0.04s to
# checksum it), and re-running it proves nothing: these exact bytes passed it
# when the stamp was written, and the sha256 in the stamp is what confirms
# they are still those bytes. The staged bytes must also match the pin: a
# stamp is just a file, and one rewritten to match changed bytes must not
# keep them (aria.fm-kpfi). `task dev`/`test`/`build` all stage on every
# invocation, so this is the difference between a ~4s tax on each and none.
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
# -s without -S on the first attempt: a 404 here is the expected path when a
# pinned older version predates the arch split, and curl's raw "(22) The
# requested URL returned error: 404" reads as a build failure. The branches
# below report the real outcome.
if ! curl --fail -sL "${BASE}/${ARTIFACT}" -o "$DEST"; then
  # Versions tagged before the linux lanes were split publish only the
  # unsuffixed liblibrespot_ffi.so. Retry under that name so a pinned older
  # version keeps building. x86_64 only — see the LEGACY_ARTIFACT note above
  # for why aarch64 must not fall back.
  if [ -n "$LEGACY_ARTIFACT" ] && curl --fail -sSL "${BASE}/${LEGACY_ARTIFACT}" -o "$DEST"; then
    echo "==> ${ARTIFACT} not published for ${VER}; used legacy name ${LEGACY_ARTIFACT}"
    verify_pin "$LEGACY_ARTIFACT"
    check_isa "$DEST"
    # Stamped under the REQUESTED name, not the legacy one, so this path
    # caches too. Safe because a registry version is immutable: if ${VER}
    # resolved to the legacy artifact once, it always will.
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
