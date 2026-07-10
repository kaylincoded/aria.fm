#!/usr/bin/env bash
# Refuse to ship an app.asar that is missing runtime modules. 0.5.5 shipped
# without shell-guard.js — electron/package.json's "files" list never picked
# it up — and the packaged main process crashed before opening a window
# (aria.fm-n4z); this check makes that class of miss fail the build instead
# (aria.fm-14z).
#
# Invariant: every non-test .js at the top level of electron/ is a runtime
# module and must be packaged. Keep dev-only helpers out of electron/ or
# name them *.test.js.
#
# Usage: scripts/check-asar.sh <path/to/app.asar>
set -euo pipefail
cd "$(dirname "$0")/.."

ASAR="${1:?usage: check-asar.sh <path/to/app.asar>}"
ASAR_ABS="$(realpath "$ASAR")"

# The asar CLI ships with electron-builder's dep tree, installed in electron/.
LIST="$(cd electron && npx --no-install @electron/asar list "$ASAR_ABS")"

missing=0
for f in electron/*.js; do
  base="$(basename "$f")"
  case "$base" in *.test.js) continue ;; esac
  if ! printf '%s\n' "$LIST" | grep -qx "/${base}"; then
    echo "error: ${base} is required at runtime but missing from ${ASAR}" >&2
    echo "       add it to the \"files\" array in electron/package.json" >&2
    missing=1
  fi
done

[ "$missing" -eq 0 ] || exit 1
echo "==> asar check OK: all electron/*.js runtime modules packaged in ${ASAR}"
