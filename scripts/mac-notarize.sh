#!/usr/bin/env bash
# mac-notarize.sh — sign the dmg, notarize, staple (aria.fm-qcdr, aria.fm-amj2).
#
#   scripts/mac-notarize.sh <version-string>
#
# Run on the Mac, after scripts/package-electron.sh has produced the artifacts.
# Works over ssh: the signing keychain is unlocked per invocation.
#
# WHAT ELECTRON-BUILDER DOES AND DOES NOT DO. It signs the .app — including
# nested helpers and, now that it is declared in "binaries", the Go sidecar.
# It does NOT sign the DMG itself, and it does not notarize. Both are here.
#
# ORDER MATTERS FOR THE ZIP. A zip cannot carry a notarization ticket, so the
# ticket is stapled to the .app and the zip is rebuilt around the stapled
# bundle. Zipping first and stapling after would produce an archive whose app
# has no ticket — which works only while Apple's servers are reachable, and
# fails exactly when a user is offline.

set -uo pipefail
cd "$(dirname "$0")/.."

VER="${1:?usage: mac-notarize.sh <version-string>}"
ID="${ARIA_SIGNING_IDENTITY:-Developer ID Application: Kaylin Clotfelter (JUY86U46YQ)}"
KC="${ARIA_SIGNING_KEYCHAIN:-$HOME/Library/Keychains/aria-signing.keychain-db}"
PROFILE="${ARIA_NOTARY_PROFILE:-aria-notary}"
OUT="dist/electron"

scripts/mac-signing-keychain.sh unlock || exit 1

submit() { # <path>
  echo "==> notarizing $(basename "$1")"
  xcrun notarytool submit "$1" --keychain-profile "$PROFILE" --keychain "$KC" --wait \
    > /tmp/notarize.out 2>&1
  local rc=$?
  local status
  status=$(grep -E "^ *status:" /tmp/notarize.out | tail -1 | sed 's/.*status: *//')
  if [ "$rc" -ne 0 ] || [ "$status" != "Accepted" ]; then
    echo "FAIL  notarization of $(basename "$1"): status=${status:-none} exit=$rc" >&2
    # The log names the exact binaries at fault; without it the failure is
    # "Invalid" and nothing else.
    local id
    id=$(grep -E "^ *id:" /tmp/notarize.out | head -1 | sed 's/.*id: *//')
    [ -n "$id" ] && xcrun notarytool log "$id" --keychain-profile "$PROFILE" --keychain "$KC" 2>&1 | head -40 >&2
    return 1
  fi
  echo "ok    accepted"
}

fail=0

# The app bundles first: staple them, then rebuild the zips around the stapled
# bundles.
for arch in arm64 universal; do
  app="$OUT/mac-$arch/aria.fm.app"
  [ -d "$app" ] || continue
  zip="$OUT/aria-fm-$VER-mac-$arch.zip"
  tmpzip="$OUT/.notarize-$arch.zip"
  ditto -c -k --keepParent "$app" "$tmpzip" || { fail=1; continue; }
  submit "$tmpzip" || { fail=1; rm -f "$tmpzip"; continue; }
  rm -f "$tmpzip"
  xcrun stapler staple "$app" || { echo "FAIL  staple $app" >&2; fail=1; continue; }
  echo "==> rebuilding $zip around the stapled bundle"
  rm -f "$zip"
  ditto -c -k --keepParent "$app" "$zip" || fail=1
done

# Then the dmgs: sign, notarize, staple. A dmg CAN carry its own ticket.
for arch in arm64 universal; do
  dmg="$OUT/aria-fm-$VER-mac-$arch.dmg"
  [ -f "$dmg" ] || continue
  codesign --force --timestamp --sign "$ID" "$dmg" || { fail=1; continue; }
  submit "$dmg" || { fail=1; continue; }
  xcrun stapler staple "$dmg" || { echo "FAIL  staple $dmg" >&2; fail=1; }
done

exit "$fail"
