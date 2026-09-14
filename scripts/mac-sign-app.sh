#!/usr/bin/env bash
# mac-sign-app.sh — sign an aria.fm .app so Apple will notarize it
# (aria.fm-amj2).
#
# Run on the Mac, including over ssh: scripts/mac-signing-keychain.sh makes the
# identity reachable non-interactively.
#
#   scripts/mac-sign-app.sh <path to aria.fm.app>
#
# WHY THIS IS NOT JUST `codesign --deep`. Apple rejected a dmg whose .app had
# been signed exactly that way, naming 6 binaries:
#
#   The binary is not signed with a valid Developer ID certificate.
#   The signature does not include a secure timestamp.
#     …/Contents/Resources/aria-server                      <- the Go sidecar
#     …/Electron Framework.framework/…/Helpers/chrome_crashpad_handler
#
# `--deep` does not reach a plain executable dropped in Resources/, and this
# app ships one: the Go server is an extraResource, not a bundle. So every
# mach-o in the bundle is signed explicitly, deepest path first, before the
# containing bundles and finally the app.
#
# AND `codesign --verify --deep --strict` RETURNED EXIT 0 ON THAT SAME APP —
# the one Apple then refused. A deep verify is not a notarization check.
# Nothing short of submitting to Apple tells you the truth, which is why
# scripts/mac-notarize.sh exists and why this script does not claim success.

set -uo pipefail

APP="${1:?usage: mac-sign-app.sh <path to .app>}"
ID="${ARIA_SIGNING_IDENTITY:-Developer ID Application: Kaylin Clotfelter (JUY86U46YQ)}"
HERE="$(cd "$(dirname "$0")" && pwd)"

[ -d "$APP" ] || { echo "not a bundle: $APP" >&2; exit 2; }
"$HERE/mac-signing-keychain.sh" unlock >/dev/null || exit 1

# Collect every mach-o. The type test takes the FIRST line of `file` only: a
# universal binary prints an extra line per architecture, and matching the
# whole output finds nothing at all — silently, leaving everything unsigned.
machos=$(mktemp)
while IFS= read -r -d '' f; do
  case "$(file -b --mime-type "$f" 2>/dev/null | head -1)" in
    application/x-mach-binary) printf '%s\n' "$f" >> "$machos" ;;
  esac
done < <(find "$APP" -type f -print0)

count=$(wc -l < "$machos" | tr -d ' ')
[ "$count" -gt 0 ] || { echo "FAIL  found no mach-o binaries in $APP — the type test is broken, not the bundle" >&2; exit 1; }
echo "signing $count mach-o binaries"

# Deepest first: a container's signature covers its contents, so signing a
# framework before the dylib inside it invalidates the framework.
fail=0
awk '{print gsub(/\//,"/") "\t" $0}' "$machos" | sort -rn | cut -f2- |
while IFS= read -r f; do
  codesign --force --options runtime --timestamp --sign "$ID" "$f" >/dev/null 2>&1 ||
    { echo "FAILED: $f" >&2; fail=1; }
done
rm -f "$machos"

# Then the nested bundles, then the app itself.
for h in "$APP/Contents/Frameworks/"*.app "$APP/Contents/Frameworks/"*.framework; do
  [ -e "$h" ] && codesign --force --options runtime --timestamp --sign "$ID" "$h" >/dev/null 2>&1
done
codesign --force --options runtime --timestamp --sign "$ID" "$APP" || exit 1

echo "ok    signed $APP"
echo "NOTE  this does NOT mean Apple will notarize it. codesign --verify --deep"
echo "      --strict passes on bundles Apple rejects. Submit it and read the verdict."
