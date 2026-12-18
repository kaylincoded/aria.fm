# shellcheck shell=bash
# Sourced by the mac signing scripts: which certificate signs, and what a
# signature has to satisfy, by Apple team id rather than by the
# certificate's common name, so no personal name sits in the source
# (aria.fm-fawv).

ARIA_SIGNING_TEAM="${ARIA_SIGNING_TEAM:-JUY86U46YQ}"

# Apple's designated requirement for Developer ID Application code: an Apple
# anchor, the Developer ID intermediate, a Developer ID Application leaf, and
# this team. Stricter than matching a common name, which a self-made
# certificate could copy.
DEVID_REQ="=anchor apple generic and certificate 1[field.1.2.840.113635.100.6.2.6] exists and certificate leaf[field.1.2.840.113635.100.6.1.13] exists and certificate leaf[subject.OU] = \"$ARIA_SIGNING_TEAM\""

# mac_signing_identity [keychain] prints what to pass to codesign --sign:
# $ARIA_SIGNING_IDENTITY when set, else the SHA-1 of the first valid
# Developer ID Application certificate for the team. It fails, saying so,
# when there is none.
mac_signing_identity() {
  if [ -n "${ARIA_SIGNING_IDENTITY:-}" ]; then
    printf '%s\n' "$ARIA_SIGNING_IDENTITY"
    return 0
  fi
  local id
  # shellcheck disable=SC2086 # the keychain argument is optional
  id="$(security find-identity -v -p codesigning ${1:+"$1"} |
    awk -v team="($ARIA_SIGNING_TEAM)\"" 'index($0, "\"Developer ID Application: ") && index($0, team) { print $2; exit }')"
  if [ -z "$id" ]; then
    echo "no valid Developer ID Application certificate for team $ARIA_SIGNING_TEAM${1:+ in $1}" >&2
    return 1
  fi
  printf '%s\n' "$id"
}
