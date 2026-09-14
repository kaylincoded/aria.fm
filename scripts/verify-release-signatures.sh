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

# --self-test is offline: can this script still read the trust anchor out of
# the source? That is the one failure mode here CI can catch, and it is the
# one that actually happened — the declaration changed from const to var and
# this script's grep silently found nothing, taking the release flow's only
# independent check with it.
if [ "${1:-}" = "--self-test" ]; then
  key=$(grep -oP '(const|var) updatePublicKey = "\K[^"]+' internal/updater/verify.go)
  if [ -z "$key" ]; then
    echo "FAIL  cannot read updatePublicKey from internal/updater/verify.go" >&2
    echo "      the declaration changed shape and the grep no longer matches" >&2
    exit 1
  fi
  if [ "${#key}" -lt 40 ]; then
    echo "FAIL  updatePublicKey looks truncated: ${key}" >&2
    exit 1
  fi
  echo "ok    trust anchor readable (${key:0:16}…)"
  exit 0
fi

TAG="${1:-}"
MODE="${2:-verify}"
if [ -z "$TAG" ]; then
  echo "usage: $0 <tag> [--list] | --self-test" >&2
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
# Matches whether it is declared const or var. It was a const until the
# manifest work made it a var so a test could point verification at a
# throwaway key, and this grep silently found nothing — which broke the one
# check in the release flow that can catch an unsigned artifact. The sweep
# needs a published release so it cannot run in CI; --self-test below is the
# part that can.
PUBKEY=$(grep -oP '(const|var) updatePublicKey = "\K[^"]+' internal/updater/verify.go)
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

# --list is the cheap mode: it asks only whether a .minisig was published, and
# never downloads or verifies anything. IT STILL HAS TO FAIL. It exited 0 while
# printing UNSIGNED four times for v0.7.2, which makes it a check that cannot
# discriminate — wire it into a gate and the gate is decorative. The exit code
# is the part a caller reads.
#
# Passing --list is still not a substitute for the full sweep: a published
# .minisig that does not verify against the shipped key looks "signed" here.
if [ "$MODE" = "--list" ]; then
  unsigned=0
  for f in "${ARTIFACTS[@]}"; do
    if printf '%s\n' "${SIGS[@]}" | grep -qxF "${f}.minisig"; then
      printf '  signed    %s\n' "$f"
    else
      printf '  UNSIGNED  %s\n' "$f"
      unsigned=$((unsigned + 1))
    fi
  done
  if [ "$unsigned" -gt 0 ]; then
    echo
    echo "${unsigned} artifact(s) have no published signature." >&2
    exit 1
  fi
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

# Every link the release ADVERTISES must also resolve. The registry listing
# and the release's asset links are different things: CI creates the mac dmg
# links unconditionally, and when build:mac does not produce the files the
# release page offers downloads that 404. Nothing above would see that —
# package_files only lists what exists — so a release can be "fully signed"
# and still hand people dead links.
echo
echo "checking every advertised link resolves..."
dead=0
# Tab-separated with the URL first: link names contain spaces ("Windows
# installer (latest alias)"), so a space-split read tore them in half and
# every alias reported 000 for a URL that was actually the second word of its
# own name.
while IFS=$'\t' read -r url name; do
  [ -n "$url" ] || continue
  code=$(curl -sS -o /dev/null -w '%{http_code}' -L --max-time 30 "$url" 2>/dev/null)
  case "$code" in
    200) printf 'PASS  %-46s link resolves\n' "$name" ;;
    *)   printf 'FAIL  %-46s link returns %s\n' "$name" "$code"; dead=$((dead + 1)) ;;
  esac
done < <(curl -fsSL "${API}/releases/${TAG}" 2>/dev/null |
  jq -r '.assets.links[] | "\(.direct_asset_url)\t\(.name)"')

if [ "$dead" -gt 0 ]; then
  echo
  echo "${dead} advertised link(s) do not resolve — someone clicking them on the"
  echo "release page gets a 404."
  echo
  echo "For the mac dmgs this is expected until they are built: CI pre-creates"
  echo "their links and the dmgs are built by hand on the mac and uploaded"
  echo "afterwards. Build and upload them, then re-run this. For anything else,"
  echo "the release is offering a download it does not have."
  fail=$((fail + dead))
fi

echo
echo "$pass passed, $fail failed, of ${#ARTIFACTS[@]} published artifact(s)"
if [ "$fail" -gt 0 ]; then
  echo
  echo "An unsigned published artifact is one a user can download and nothing"
  echo "can vouch for. Signing needs the offline key, so run:"
  echo "  scripts/sign-release.sh ${TAG}"
  echo
  echo "If the missing ones are the mac dmgs, they are built by hand on the mac"
  echo "and uploaded first — signing cannot reach what is not published yet."
fi
exit $(( fail > 0 ? 1 : 0 ))
