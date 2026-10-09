#!/usr/bin/env bash
# Every runtime module in electron/ is listed in package.json's build.files
# (aria.fm-a0uz).
#
# The same invariant as scripts/check-asar.sh: every non-test .js at the top
# level of electron/ is a runtime module and must be packaged. check-asar.sh
# proves it on a built app.asar, which only exists on a tag, so a module
# added without its "files" entry passed every push and failed the v0.8.1
# release build instead. This reads package.json directly, so the check job
# catches it on the push that causes it.
#
# Usage: scripts/check-electron-files.sh [path/to/electron/package.json]
set -uo pipefail
cd "$(dirname "$0")/.."
pkg="${1:-electron/package.json}"
dir="$(dirname "$pkg")"
[ -f "$pkg" ] || { echo "check-electron-files: no $pkg" >&2; exit 2; }

# The build.files array: the lines between "files": [ and its closing ].
listed="$(sed -n '/"files": *\[/,/\]/p' "$pkg" | grep -oE '"[^"]+"' | tr -d '"' | grep -v '^files$')"
[ -n "$listed" ] || { echo "check-electron-files: no build.files array in $pkg" >&2; exit 2; }

missing=0
for f in "$dir"/*.js; do
  base="$(basename "$f")"
  case "$base" in *.test.js) continue ;; esac
  if ! printf '%s\n' "$listed" | grep -qx "$base"; then
    echo "error: $base is a runtime module but missing from build.files in $pkg" >&2
    missing=1
  fi
done
[ "$missing" -eq 0 ] || {
  echo "A packaged app without it crashes on launch; add it to the \"files\" array (aria.fm-a0uz)." >&2
  exit 1
}
echo "check-electron-files: every runtime module in $dir is in build.files"
