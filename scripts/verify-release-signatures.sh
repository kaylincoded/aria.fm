#!/usr/bin/env bash
# verify-release-signatures.sh — prove every published artifact is signed, by
# asking the registry what it actually holds.
#
# C-5's stated failure mode is a hand-maintained asset list that drifts.
# sign-release.sh carries one (three entries, commented "the exact names CI
# uploads"), and its own verification sweep iterates that same array — so it
# verifies exactly what it just signed and is structurally incapable of
# noticing the artifacts it skipped. At v0.7.3 it skipped four: both dmgs and
# both linux tarballs.
#
# This script shares no list with the signing script. It enumerates the
# registry's package_files, fetches each artifact and its .minisig, and
# verifies against the key compiled into the updater. One line per file.
#
# Usage:  scripts/verify-release-signatures.sh <tag>        # e.g. v0.7.3
#         scripts/verify-release-signatures.sh <tag> --list # names only, no download
#
# Needs curl, jq and minisign. No credentials — the project is public — and no
# signing key: verifying is the half an agent can do (aria.fm-15wn).

set -uo pipefail
cd "$(dirname "$0")/.."

TAG="${1:-}"
MODE="${2:-verify}"
if [ -z "$TAG" ]; then
  echo "usage: $0 <tag> [--list]" >&2
  exit 2
fi

PROJECT="cmdly%2Faria.fm"
API="https://gitlab.com/api/v4/projects/${PROJECT}"

for tool in curl jq minisign; do
  command -v "$tool" >/dev/null || { echo "missing required tool: $tool" >&2; exit 2; }
done

# The trust anchor is the one the shipped binary uses, read out of the source
# rather than retyped — a sweep against a different key would prove nothing
# about what users can install.
PUBKEY=$(grep -oP 'const updatePublicKey = "\K[^"]+' internal/updater/verify.go)
if [ -z "$PUBKEY" ]; then
  echo "could not read updatePublicKey from internal/updater/verify.go" >&2
  exit 2
fi
KEYFILE=$(mktemp); trap 'rm -f "$KEYFILE"' EXIT
printf 'untrusted comment: aria.fm update key\n%s\n' "$PUBKEY" > "$KEYFILE"

echo "tag:      $TAG"
echo "key:      ${PUBKEY:0:16}…  (from internal/updater/verify.go)"

# Find the generic-package id for this tag, then list its files.
PKG_ID=$(curl -fsSL "${API}/packages?package_type=generic&per_page=100" 2>/dev/null |
  jq -r --arg v "$TAG" '.[] | select(.version == $v) | .id' | head -1)
if [ -z "$PKG_ID" ]; then
  echo "no generic package found for $TAG" >&2
  exit 1
fi

mapfile -t ALL < <(curl -fsSL "${API}/packages/${PKG_ID}/package_files?per_page=100" 2>/dev/null |
  jq -r '.[].file_name' | sort -u)
if [ "${#ALL[@]}" -eq 0 ]; then
  echo "registry listed no files for $TAG" >&2
  exit 1
fi

# Artifacts are everything that is not itself a signature.
ARTIFACTS=(); SIGS=()
for f in "${ALL[@]}"; do
  case "$f" in
    *.minisig) SIGS+=("$f") ;;
    *)         ARTIFACTS+=("$f") ;;
  esac
done

echo "registry: ${#ARTIFACTS[@]} artifact(s), ${#SIGS[@]} signature(s)"
echo

if [ "$MODE" = "--list" ]; then
  for f in "${ARTIFACTS[@]}"; do
    if printf '%s\n' "${SIGS[@]}" | grep -qxF "${f}.minisig"; then
      printf '  signed    %s\n' "$f"
    else
      printf '  UNSIGNED  %s\n' "$f"
    fi
  done
  exit 0
fi

BASE="https://gitlab.com/cmdly/aria.fm/-/releases/${TAG}/downloads"
WORK=$(mktemp -d); trap 'rm -f "$KEYFILE"; rm -rf "$WORK"' EXIT

pass=0; fail=0
for f in "${ARTIFACTS[@]}"; do
  sig="${f}.minisig"

  if ! printf '%s\n' "${SIGS[@]}" | grep -qxF "$sig"; then
    printf 'FAIL  %-46s no %s published\n' "$f" "$sig"
    fail=$((fail + 1))
    continue
  fi

  if ! curl -fsSL -o "$WORK/$sig" "${BASE}/${sig}" 2>/dev/null; then
    printf 'FAIL  %-46s signature listed but not downloadable\n' "$f"
    fail=$((fail + 1))
    continue
  fi
  if ! curl -fsSL -o "$WORK/$f" "${BASE}/${f}" 2>/dev/null; then
    printf 'FAIL  %-46s artifact not downloadable\n' "$f"
    fail=$((fail + 1))
    continue
  fi

  if out=$(minisign -V -p "$KEYFILE" -x "$WORK/$sig" -m "$WORK/$f" 2>&1); then
    trusted=$(printf '%s' "$out" | grep -i 'trusted comment' | sed 's/.*: //')
    printf 'PASS  %-46s %s\n' "$f" "${trusted:-verified}"
    pass=$((pass + 1))
  else
    printf 'FAIL  %-46s signature did not verify against the shipped key\n' "$f"
    fail=$((fail + 1))
  fi
  rm -f "$WORK/$f" "$WORK/$sig"
done

echo
echo "$pass passed, $fail failed, of ${#ARTIFACTS[@]} published artifact(s)"
if [ "$fail" -gt 0 ]; then
  echo
  echo "An unsigned published artifact is one a user can download and nothing"
  echo "can vouch for. Signing needs the offline key, so this is human-owned:"
  echo "w3-release-integrity-04 (derive the list) and -05 (retro-sign v0.7.3)."
fi
exit $(( fail > 0 ? 1 : 0 ))
