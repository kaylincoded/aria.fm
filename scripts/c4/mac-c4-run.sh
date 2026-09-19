#!/usr/bin/env bash
# mac-c4-run.sh -- the C-4 contract on macOS: an install at N-1 updates itself
# to N, in place, and the result IS the published artifact.
#
# The macOS lane was driven by hand over ssh for aria.fm-8l18. That left the
# only record of it in prose, which is the shape this effort exists to stop
# producing: a run nobody can repeat is a claim, not a check. This is that run
# as a command (aria.fm-dsvh).
#
# WHAT IT DOES, and why each step is the way it is:
#
#   1. Downloads the PUBLISHED N-1 dmg and copies the .app out of it with
#      ditto. Not cp -R: a signed bundle seals extended attributes and
#      resource forks, and a copy that drops them fails verification for a
#      reason that has nothing to do with the update.
#   2. Builds cmd/update-probe and places it INSIDE that bundle, because
#      runningAppBundle() resolves the bundle from os.Executable(). A probe
#      run from anywhere else correctly refuses to replace anything, which
#      this script also proves rather than assuming.
#   3. Runs the probe twice red before it runs it green -- told it is already
#      at 9.9.9, and run from outside a bundle.
#   4. Applies, then identifies the result BY HASH against an independently
#      downloaded copy of the published N zip. "The version string changed" is
#      a weaker claim than "these are the same bytes", and the version string
#      is written by the same release that would be wrong.
#   5. Checks the signature with the REQUIREMENT form. A bare `codesign
#      --verify` returns 0 on an ad-hoc signature (aria.fm-9fwz), so it cannot
#      tell a notarized bundle from one Apple would refuse.
#
# It never touches /Applications. Everything happens in a work directory that
# is removed on the next run, so the machine's real install is not a
# participant.
#
# ASCII ONLY. The Windows lane lost a run to an em dash: PowerShell read the
# file as ANSI, the character became mojibake, and the quoting broke around
# it. Different shell, same class of bug, and the cost of avoiding it is zero.
#
# Usage:
#   scripts/c4/mac-c4-run.sh                 # 0.7.4 -> whatever is latest
#   scripts/c4/mac-c4-run.sh 0.7.5           # from a different N-1
#   scripts/c4/mac-c4-run.sh 0.7.4 --keep    # leave the work dir behind
#
# Exit codes:
#   0  PASS
#   1  FAIL -- a check did not hold. The output says which.
#   2  bad usage, missing tool, or not macOS

set -uo pipefail

FROM="${1:-0.7.4}"
KEEP=0
for a in "$@"; do [ "$a" = "--keep" ] && KEEP=1; done

[ "$(uname -s)" = "Darwin" ] || { echo "this runs on macOS only; uname says $(uname -s)" >&2; exit 2; }
for t in curl shasum ditto hdiutil codesign spctl go git; do
  command -v "$t" >/dev/null || { echo "missing required tool: $t" >&2; exit 2; }
done

ARCH="arm64"
[ "$(uname -m)" = "arm64" ] || ARCH="universal"
REPO="$(cd "$(dirname "$0")/../.." && pwd)"
W="${TMPDIR:-/tmp}/aria-c4-mac"
DL="https://gitlab.com/cmdly/aria.fm/-/releases"

fail=0
ok()   { printf 'PASS  %s\n' "$*"; }
bad()  { printf 'FAIL  %s\n' "$*"; fail=1; }
step() { printf '\n== %s\n' "$*"; }

rm -rf "$W"; mkdir -p "$W" || exit 2
cleanup() { [ "$KEEP" -eq 1 ] || rm -rf "$W"; }
trap cleanup EXIT

step "N-1: the published v${FROM} ${ARCH} dmg"
DMG="$W/n1.dmg"
if ! curl -fsSL -o "$DMG" "${DL}/v${FROM}/downloads/aria-fm-v${FROM}-mac-${ARCH}.dmg"; then
  echo "could not download the v${FROM} ${ARCH} dmg -- is that a published release?" >&2
  exit 1
fi
echo "      sha256 $(shasum -a 256 "$DMG" | cut -d' ' -f1)"
echo "      NOTE: this script does not verify that signature -- minisign is not"
echo "      assumed present on a mac. Cross-check the hash from a machine that"
echo "      has one: scripts/verify-release-signatures.sh v${FROM}"

MP="$(hdiutil attach -nobrowse -readonly -mountrandom "${TMPDIR:-/tmp}" "$DMG" | grep -o '/[^ ]*$' | tail -1)"
[ -n "$MP" ] || { echo "could not mount $DMG" >&2; exit 1; }
SRC="$(ls -d "$MP"/*.app 2>/dev/null | head -1)"
[ -n "$SRC" ] || { hdiutil detach "$MP" -quiet; echo "no .app inside the dmg" >&2; exit 1; }
mkdir -p "$W/install"
LIVE="$W/install/$(basename "$SRC")"
ditto "$SRC" "$LIVE" || { hdiutil detach "$MP" -quiet; exit 1; }
hdiutil detach "$MP" -quiet
BEFORE="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$LIVE/Contents/Info.plist" 2>/dev/null)"
echo "      staged $LIVE  (version $BEFORE)"
[ "$BEFORE" = "$FROM" ] && ok "N-1 in place is v${FROM}" || bad "N-1 reports ${BEFORE}, expected ${FROM}"

step "the updater under test"
( cd "$REPO" && go build -o "$LIVE/Contents/MacOS/update-probe" ./cmd/update-probe ) || exit 1
echo "      built from $(cd "$REPO" && git rev-parse --short HEAD) into the N-1 bundle"
PROBE="$LIVE/Contents/MacOS/update-probe"

step "RED 1: told it is already at 9.9.9"
r="$("$PROBE" -from 9.9.9 2>&1 | tail -1)"
echo "      $r"
case "$r" in
  *'"status":"up_to_date"'*) ok "refuses to offer an update to a newer install" ;;
  *) bad "expected up_to_date, got the above" ;;
esac

step "RED 2: the same binary, run from outside any .app"
cp "$PROBE" "$W/probe-outside"
r="$("$W/probe-outside" -from "$FROM" -apply 2>&1 | tail -1)"
echo "      $r"
case "$r" in
  *'not an .app bundle'*) ok "refuses to replace anything when it is not in a bundle" ;;
  *) bad "expected a refusal naming the bundle, got the above" ;;
esac

step "GREEN: check, from inside the N-1 bundle"
CHECK="$("$PROBE" -from "$FROM" 2>&1 | tail -1)"
echo "      $CHECK"
TO="$(printf '%s' "$CHECK" | sed -n 's/.*"version":"v\([^"]*\)".*/\1/p')"
URL="$(printf '%s' "$CHECK" | sed -n 's/.*"download_url":"\([^"]*\)".*/\1/p')"
# Caught by running this script red, with FROM set to the current release:
# every later step then failed for the same one reason, and the cascade of
# five FAIL lines buried it. There is no N to update to, which is a misuse of
# the script rather than a result about the updater -- say so once and stop.
case "$CHECK" in
  *'"status":"up_to_date"'*)
    echo
    echo "v${FROM} IS the current release (v${TO}); there is no N to update to."
    echo "Pass the previous release as N-1: $0 <older version>"
    exit 2
    ;;
esac
case "$CHECK" in
  *'"status":"available"'*'"method":"bundle"'*) ok "resolves an applyable artifact for this install" ;;
  *'"status":"no_asset"'*) bad "no applyable asset -- v${TO} published no mac zip"; ;;
  *) bad "unexpected check result" ;;
esac
[ -n "$URL" ] && echo "      N = v${TO} via $(basename "$URL")"

step "GREEN: apply, in place"
APPLY="$("$PROBE" -from "$FROM" -apply 2>&1 | tail -1)"
echo "      $APPLY"
case "$APPLY" in
  *'"applied":true'*) ok "the updater reports it applied" ;;
  *) bad "apply did not report success"; ;;
esac
AFTER="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$LIVE/Contents/Info.plist" 2>/dev/null)"
echo "      BEFORE ${BEFORE}  ->  AFTER ${AFTER}"
# BOTH halves, and the second one is not redundant. Asserting only that the
# bundle is now vN passes when the bundle was ALREADY vN and nothing happened
# -- which is exactly what a red run of this script produced, a green PASS on
# an update that never ran. "It changed, and it changed to N" is the claim.
if [ "$AFTER" = "$TO" ] && [ "$AFTER" != "$BEFORE" ]; then
  ok "the bundle on disk changed from v${BEFORE} to v${TO}"
elif [ "$AFTER" = "$BEFORE" ]; then
  bad "the bundle on disk is still v${BEFORE} -- nothing was replaced"
else
  bad "on disk it is ${AFTER}, expected ${TO}"
fi

# The updater's own report is not evidence about the updater. Everything below
# asks something other than the probe.

step "IDENTITY: is the install the published artifact, byte for byte?"
if [ -n "$URL" ] && curl -fsSL -o "$W/pub.zip" "$URL"; then
  echo "      published zip sha256 $(shasum -a 256 "$W/pub.zip" | cut -d' ' -f1)"
  rm -rf "$W/ref"; mkdir "$W/ref"
  ditto -x -k "$W/pub.zip" "$W/ref"
  REF="$(ls -d "$W/ref"/*.app | head -1)"
  treehash() { ( cd "$1" && find . -type f -print0 | sort -z | xargs -0 shasum -a 256 | shasum -a 256 | cut -d' ' -f1 ); }
  LH="$(treehash "$LIVE")"; RH="$(treehash "$REF")"
  echo "      updated install  $LH"
  echo "      published v${TO} $RH"
  [ "$LH" = "$RH" ] && ok "identical -- this IS the published artifact, not merely a newer one" \
                    || bad "the updated install differs from the published artifact"
else
  bad "could not fetch the published artifact to compare against"
fi

step "SIGNATURE: the requirement form, not a bare verify"
codesign -dv --verbose=2 "$LIVE" 2>&1 | grep -E '^(Authority|TeamIdentifier)' | sed 's/^/      /'
if codesign --verify --strict \
     -R '=anchor apple generic and certificate leaf[subject.OU] = "JUY86U46YQ"' "$LIVE" 2>/dev/null; then
  ok "satisfies the Developer ID requirement"
else
  bad "does not satisfy the Developer ID requirement"
fi
if xcrun stapler validate "$LIVE" >/dev/null 2>&1; then
  ok "notarization ticket is stapled (validates offline)"
else
  echo "      stapler unavailable or no ticket; falling back to spctl, which may consult Apple"
fi
if spctl -a -t exec "$LIVE" 2>/dev/null; then
  ok "Gatekeeper accepts it"
else
  bad "Gatekeeper refuses it"
fi

echo
if [ "$fail" -eq 0 ]; then
  echo "PASS: C-4 on macOS -- ${BEFORE} -> ${AFTER}, identified by hash against the published artifact"
  exit 0
fi
echo "FAIL: C-4 on macOS -- see the FAIL lines above"
exit 1
