#!/usr/bin/env bash
# mac-sign-app.sh — sign an aria.fm .app so Apple will notarize it
# (aria.fm-amj2).
#
# Run on the Mac, including over ssh: scripts/mac-signing-keychain.sh makes the
# identity reachable non-interactively.
#
#   scripts/mac-sign-app.sh <path to aria.fm.app>
#
# Not `codesign --deep`: it does not reach a plain executable in Resources/,
# such as the Go sidecar, and Apple rejects the result. So every mach-o is
# signed explicitly, deepest path first, then the bundles, then the app.
#
# `codesign --verify --deep --strict` passes on apps Apple refuses; only
# notarization (scripts/mac-notarize.sh) tells the truth.

set -uo pipefail

APP="${1:?usage: mac-sign-app.sh <path to .app>}"
ID="${ARIA_SIGNING_IDENTITY:-Developer ID Application: Kaylin Clotfelter (JUY86U46YQ)}"
HERE="$(cd "$(dirname "$0")" && pwd)"

[ -d "$APP" ] || { echo "not a bundle: $APP" >&2; exit 2; }
"$HERE/mac-signing-keychain.sh" unlock >/dev/null || exit 1

# Collect every mach-o. Only the FIRST line of `file`: a universal binary
# prints an extra line per architecture.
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
# Process substitution, not a pipe: a piped loop runs in a subshell and its
# fail=1 never reaches the check below.
fail=0
while IFS= read -r f; do
  codesign --force --options runtime --timestamp --sign "$ID" "$f" >/dev/null 2>&1 ||
    { echo "FAILED: $f" >&2; fail=1; }
done < <(awk '{print gsub(/\//,"/") "\t" $0}' "$machos" | sort -rn | cut -f2-)
rm -f "$machos"

# Then the nested bundles, then the app itself.
for h in "$APP/Contents/Frameworks/"*.app "$APP/Contents/Frameworks/"*.framework; do
  [ -e "$h" ] || continue
  codesign --force --options runtime --timestamp --sign "$ID" "$h" >/dev/null 2>&1 ||
    { echo "FAILED: $h" >&2; fail=1; }
done
[ "$fail" -eq 0 ] || { echo "FAIL  some binaries did not sign; see FAILED lines above" >&2; exit 1; }
codesign --force --options runtime --timestamp --sign "$ID" "$APP" || exit 1

echo "ok    signed $APP"
echo "NOTE  this does NOT mean Apple will notarize it. codesign --verify --deep"
echo "      --strict passes on bundles Apple rejects. Submit it and read the verdict."
