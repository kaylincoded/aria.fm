#!/usr/bin/env bash
# verify-mac-signature.sh — refuse a macOS artifact that is not actually
# signed and notarized (aria.fm-9fwz).
#
# Run on the Mac: scripts/verify-mac-signature.sh <artifact> [artifact...]
# An artifact may be a .dmg, .zip, .app, or a bare mach-o binary.
#
# WHY THIS EXISTS. Three checks that look like verification are not:
#
#   codesign --verify --deep --strict    exit 0 on an app Apple REFUSED to
#                                        notarize, because 6 nested binaries
#                                        were unsigned (measured, aria.fm-amj2)
#   codesign --verify (bare)             exit 0 on a clang ad-hoc binary
#   "it built and the log said signed"   the signing step can fail with
#                                        errSecInternalComponent and the
#                                        release continues
#
# So this asserts, and names which one failed:
#
#   1. the Developer ID anchor, by requirement
#   2. the hardened runtime flag (code only; notarization requires it)
#   3. a secure timestamp (notarization requires it)
#   4. every nested mach-o individually: --deep skips executables outside
#      bundle locations, and the Go sidecar lives in Contents/Resources
#
# A dmg also needs a stapled ticket, so first launch doesn't need the network.
#
# Exit 0 only if every artifact passes every applicable check.

set -uo pipefail

ID="${ARIA_SIGNING_IDENTITY:-Developer ID Application: Kaylin Clotfelter (JUY86U46YQ)}"
REQ="=anchor apple generic and certificate leaf[subject.CN] = \"$ID\""

fail=0
ok()   { printf '  ok    %s\n' "$1"; }
bad()  { printf '  FAIL  %s\n' "$1" >&2; fail=1; }

# check_one <path> <label> [runtime] runs the assertions on one artifact.
# Pass runtime=no for a .dmg: it doesn't execute and carries no runtime flag.
check_one() {
  local p="$1" label="$2" want_runtime="${3:-yes}" out

  if codesign --verify --strict -R "$REQ" "$p" >/dev/null 2>&1; then
    ok "$label: satisfies the Developer ID requirement"
  else
    bad "$label: does NOT satisfy the Developer ID anchor"
    codesign -dv --verbose=2 "$p" 2>&1 | grep -E "^Signature|^TeamIdentifier|flags=" |
      sed 's/^/        /' >&2
    return 1
  fi

  out=$(codesign -dv --verbose=4 "$p" 2>&1)
  if [ "$want_runtime" = "yes" ]; then
    case "$out" in
      *runtime*) ok "$label: hardened runtime" ;;
      *) bad "$label: hardened runtime NOT enabled — notarization will refuse it" ;;
    esac
  fi
  case "$out" in
    *"Timestamp="*) ok "$label: secure timestamp" ;;
    *) bad "$label: no secure timestamp — notarization will refuse it" ;;
  esac
}

# First line of `file` only: a universal binary prints one extra line per
# architecture, and matching the whole output finds nothing.
check_nested() {
  local root="$1" n=0 bad_n=0 f
  while IFS= read -r -d '' f; do
    case "$(file -b --mime-type "$f" 2>/dev/null | head -1)" in
      application/x-mach-binary) ;;
      *) continue ;;
    esac
    n=$((n + 1))
    codesign --verify --strict -R "$REQ" "$f" >/dev/null 2>&1 || {
      bad_n=$((bad_n + 1))
      [ "$bad_n" -le 5 ] && printf '        unsigned: %s\n' "${f#"$root"/}" >&2
    }
  done < <(find "$root" -type f -print0)

  if [ "$n" -eq 0 ]; then
    bad "nested: found no mach-o binaries at all — the scan is broken, not the bundle"
    return 1
  fi
  if [ "$bad_n" -gt 0 ]; then
    bad "nested: $bad_n of $n mach-o binaries do not satisfy the anchor"
    return 1
  fi
  ok "nested: all $n mach-o binaries satisfy the anchor"
}

check_app() { check_one "$1" "app"; check_nested "$1"; }

# codesign does not sign zips; what matters is the .app inside and whether its
# ticket was stapled before zipping.
check_zip() {
  local zip="$1" tmp app
  tmp=$(mktemp -d)
  if ! ditto -x -k "$zip" "$tmp" >/dev/null 2>&1; then
    bad "zip: could not be extracted"
    rm -rf "$tmp"
    return 1
  fi
  app=$(find "$tmp" -maxdepth 1 -name "*.app" | head -1)
  if [ -z "$app" ]; then
    bad "zip: contains no .app"
    rm -rf "$tmp"
    return 1
  fi
  check_app "$app"
  # Without a stapled ticket an in-place update needs Apple's servers to swap.
  if xcrun stapler validate "$app" >/dev/null 2>&1; then
    ok "zip: the .app inside carries a stapled ticket"
  else
    bad "zip: the .app inside has NO stapled ticket"
  fi
  if spctl -a -t exec "$app" >/dev/null 2>&1; then
    ok "zip: Gatekeeper accepts the .app inside"
  else
    bad "zip: Gatekeeper REFUSES the .app inside"
  fi
  rm -rf "$tmp"
}

check_dmg() {
  local dmg="$1" mnt app
  check_one "$dmg" "dmg" no

  if xcrun stapler validate "$dmg" >/dev/null 2>&1; then
    ok "dmg: notarization ticket is stapled"
  else
    bad "dmg: NO stapled ticket — first launch would need Apple's servers"
  fi
  if spctl -a -t open --context context:primary-signature "$dmg" >/dev/null 2>&1; then
    ok "dmg: Gatekeeper accepts it"
  else
    bad "dmg: Gatekeeper REFUSES it"
  fi

  mnt=$(mktemp -d)
  if hdiutil attach -nobrowse -quiet "$dmg" -mountpoint "$mnt" >/dev/null 2>&1; then
    app=$(find "$mnt" -maxdepth 1 -name "*.app" | head -1)
    if [ -n "$app" ]; then
      check_app "$app"
      if spctl -a -t exec "$app" >/dev/null 2>&1; then
        ok "app: Gatekeeper accepts it for execution"
      else
        bad "app: Gatekeeper REFUSES to execute it"
      fi
    else
      bad "dmg: no .app inside"
    fi
    hdiutil detach "$mnt" -quiet >/dev/null 2>&1
  else
    bad "dmg: could not be mounted"
  fi
  rmdir "$mnt" 2>/dev/null
}

[ "$#" -gt 0 ] || { sed -n '2,12p' "$0"; exit 2; }

checked=0
for a in "$@"; do
  # An unexpanded glob means nothing matched, which "does not exist" misstates.
  case "$a" in
    *'*'*)
      bad "no artifact matched $a — either the build did not produce it, or the version string differs"
      continue ;;
  esac
  printf '%s\n' "$a"
  if [ ! -e "$a" ]; then bad "does not exist"; continue; fi
  checked=$((checked + 1))
  case "$a" in
    *.dmg) check_dmg "$a" ;;
    *.zip) check_zip "$a" ;;
    *.app) check_app "$a" ;;
    *)     check_one "$a" "$(basename "$a")" ;;
  esac
  echo
done

# Nothing verified is not success.
if [ "$checked" -eq 0 ]; then
  echo "REFUSED — no artifacts were verified at all." >&2
  exit 1
fi

if [ "$fail" -eq 0 ]; then
  echo "all $checked artifact(s) are signed with the Developer ID anchor and notarized."
else
  echo "REFUSED — see the FAIL lines above. Do not publish this." >&2
fi
exit "$fail"
