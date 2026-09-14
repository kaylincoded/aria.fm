#!/usr/bin/env bash
# mac-signing-keychain.sh — make codesign work over ssh, so releasing does not
# require sitting in front of the MacBook (aria.fm-amj2).
#
# THE PROBLEM. The dmgs are built over ssh. codesign there fails:
#
#   codesign exit = 1
#   hello: errSecInternalComponent
#
# The login keychain will not release a private key to a non-interactive
# session: `security show-keychain-info` on it answers "User interaction is not
# allowed". No amount of unlocking fixes the login keychain over ssh, because
# the ACL on the imported key still wants to prompt.
#
# THE FIX, which is what CI runners do: a DEDICATED keychain holding only this
# identity, unlocked with a passphrase at use time, and — the part everyone
# misses — `security set-key-partition-list`, which is what actually stops the
# prompt. Without it the key is in the keychain, the keychain is unlocked, and
# codesign still returns errSecInternalComponent.
#
# THE PASSPHRASE IS NEVER SEEN BY THIS SCRIPT'S CALLER. It is read from a
# 0600 file on the Mac (default ~/.config/aria/signing-keychain.pass) that the
# owner creates. It is never passed as an argument — argv is world-readable in
# `ps` — and never echoed.
#
# Usage, all of it run ON or AGAINST the Mac:
#   scripts/mac-signing-keychain.sh setup     # one time: build the keychain
#   scripts/mac-signing-keychain.sh unlock    # before signing, same shell
#   scripts/mac-signing-keychain.sh sign <path>
#   scripts/mac-signing-keychain.sh verify <path>
#   scripts/mac-signing-keychain.sh status
#
# Over ssh, unlock and sign MUST be in one invocation: an unlock does not
# survive between separate ssh commands.
#
#   ssh mac 'scripts/mac-signing-keychain.sh unlock && codesign ...'

set -uo pipefail

KEYCHAIN="${ARIA_SIGNING_KEYCHAIN:-$HOME/Library/Keychains/aria-signing.keychain-db}"
KEYCHAIN_NAME="$(basename "$KEYCHAIN")"
PASSFILE="${ARIA_SIGNING_PASSFILE:-$HOME/.config/aria/signing-keychain.pass}"
SRC="${ARIA_SIGNING_SRC:-$HOME/aria-signing}"
IDENTITY="${ARIA_SIGNING_IDENTITY:-Developer ID Application: Kaylin Clotfelter (JUY86U46YQ)}"

die() { printf 'mac-signing-keychain: %s\n' "$1" >&2; exit 1; }

read_pass() {
  [ -f "$PASSFILE" ] || die "no passphrase file at $PASSFILE
  Create it yourself, so nothing but this Mac ever holds it:
    mkdir -p \"\$(dirname $PASSFILE)\"
    (umask 077; head -c 32 /dev/urandom | base64 > $PASSFILE)
  It is a passphrase for a keychain that holds ONLY the signing identity, not
  your login password."
  local perms
  perms=$(stat -f '%Lp' "$PASSFILE" 2>/dev/null || stat -c '%a' "$PASSFILE")
  [ "$perms" = "600" ] || die "$PASSFILE is mode $perms; must be 600"
  cat "$PASSFILE"
}

cmd_setup() {
  local pass; pass="$(read_pass)" || exit 1
  for f in developerID_application.cer developer-id.key; do
    [ -f "$SRC/$f" ] || die "missing $SRC/$f"
  done

  if [ -f "$KEYCHAIN" ]; then
    echo "note  $KEYCHAIN_NAME already exists — leaving it alone."
  else
    security create-keychain -p "$pass" "$KEYCHAIN" || die "create-keychain failed"
    echo "ok    created $KEYCHAIN_NAME"
  fi

  # No auto-lock on a timer and none on sleep. A keychain that relocks midway
  # through a release turns one failure into an intermittent one, which is
  # worse to diagnose than a hard refusal.
  security set-keychain-settings "$KEYCHAIN"
  security unlock-keychain -p "$pass" "$KEYCHAIN" || die "unlock failed"

  security import "$SRC/developerID_application.cer" -k "$KEYCHAIN" >/dev/null 2>&1
  # -T names the binaries allowed to use the key without prompting. codesign
  # does the signing; security is here so set-key-partition-list itself can
  # touch the key.
  security import "$SRC/developer-id.key" -k "$KEYCHAIN" \
    -T /usr/bin/codesign -T /usr/bin/security >/dev/null 2>&1
  [ -f "$SRC/DeveloperIDG2CA.cer" ] &&
    security import "$SRC/DeveloperIDG2CA.cer" -k "$KEYCHAIN" >/dev/null 2>&1

  # THE LINE THAT ACTUALLY MATTERS. Without it the key is present, the
  # keychain is unlocked, and codesign still answers errSecInternalComponent.
  security set-key-partition-list -S apple-tool:,apple:,codesign: -s \
    -k "$pass" "$KEYCHAIN" >/dev/null 2>&1 ||
    die "set-key-partition-list failed — codesign will still be refused"
  echo "ok    partition list set"

  # Put it in the search list alongside login, without displacing login.
  local existing
  existing=$(security list-keychains -d user | sed 's/[[:space:]]*"//g;s/"//g')
  if ! printf '%s\n' "$existing" | grep -qF "$KEYCHAIN_NAME"; then
    # shellcheck disable=SC2086
    security list-keychains -d user -s "$KEYCHAIN" $existing
    echo "ok    added to the user keychain search list"
  fi
  cmd_status
}

cmd_unlock() {
  local pass; pass="$(read_pass)" || exit 1
  security unlock-keychain -p "$pass" "$KEYCHAIN" || die "unlock failed"
}

cmd_sign() {
  local target="${1:?usage: sign <path>}"
  cmd_unlock || exit 1
  codesign --force --options runtime --timestamp --sign "$IDENTITY" "$target"
  local rc=$?
  [ "$rc" -eq 0 ] || die "codesign exited $rc"
  echo "ok    signed $target"
  cmd_verify "$target"
}

# A BARE `codesign --verify` IS NOT A SIGNING CHECK (aria.fm-9fwz). It passes
# on clang's ad-hoc linker signature: measured exit 0, "valid on disk",
# "satisfies its Designated Requirement", on a binary whose signing had just
# failed. The requirement below names the leaf, so an ad-hoc or
# differently-signed artifact is refused.
cmd_verify() {
  local target="${1:?usage: verify <path>}"
  local req="=anchor apple generic and certificate leaf[subject.CN] = \"$IDENTITY\""
  if codesign --verify --strict -R "$req" "$target" 2>/dev/null; then
    echo "ok    $target satisfies the Developer ID requirement"
  else
    echo "FAIL  $target does NOT satisfy: $req" >&2
    codesign -dv --verbose=4 "$target" 2>&1 | grep -E "^Signature|^TeamIdentifier|flags=" >&2
    return 1
  fi
}

cmd_status() {
  echo "keychain   $KEYCHAIN"
  [ -f "$KEYCHAIN" ] && echo "exists     yes" || { echo "exists     no"; return 0; }
  security show-keychain-info "$KEYCHAIN" 2>&1 | sed 's/^/settings   /'
  echo "identities in this keychain:"
  security find-identity -v -p codesigning "$KEYCHAIN" | sed 's/^/  /'
}

case "${1:-}" in
  setup)  cmd_setup ;;
  unlock) cmd_unlock && echo "ok    unlocked" ;;
  sign)   shift; cmd_sign "$@" ;;
  verify) shift; cmd_verify "$@" ;;
  status) cmd_status ;;
  *) sed -n '2,40p' "$0"; exit 2 ;;
esac
