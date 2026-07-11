#!/usr/bin/env bash
# Make electron-builder's dmg step work on a Homebrew-less Intel mac (the
# Sequoia test VM). dmg-builder downloads a prebuilt "dmgbuild bundle" whose
# python links Homebrew gettext by absolute path
# (/usr/local/opt/gettext/lib/libintl.8.dylib); without brew, dyld fails the
# load and every dmg build dies with ERR_ELECTRON_BUILDER_CANNOT_EXECUTE.
#
# DYLD_FALLBACK_LIBRARY_PATH cannot fix this over ssh: SIP strips DYLD_*
# from the environment when the login shell (a restricted system binary)
# execs, so the variable never reaches the build. Writing to /usr/local
# needs sudo the VM doesn't grant non-interactively. What does work, with
# nothing but user-owned files:
#
#   1. pull libintl out of the Homebrew gettext bottle (no brew install —
#      the bottle is a plain tarball on ghcr; "QQ==" is the anonymous token)
#   2. park it in ~/lib
#   3. install_name_tool the cached dmgbuild bundle to load it from there,
#      and ad-hoc re-sign the patched binaries
#
# Idempotent. Rerun after clearing ~/Library/Caches/electron-builder or when
# dmg-builder bumps its bundle (the cache path is versioned). The bundle only
# exists after one (failed) electron-builder --mac run has downloaded it.
# First applied for the v0.5.8 VM-built dmgs.
set -euo pipefail

[ "$(uname -s)" = "Darwin" ] || { echo "error: run on macOS" >&2; exit 2; }

BREW_PATH="/usr/local/opt/gettext/lib/libintl.8.dylib"
LOCAL_LIB="$HOME/lib/libintl.8.dylib"

# 1+2 — fetch libintl from the newest Intel bottle if not already parked.
if [ ! -f "$LOCAL_LIB" ]; then
  echo "==> fetching Homebrew gettext bottle (Intel) for libintl"
  URL="$(curl -sf https://formulae.brew.sh/api/formula/gettext.json |
    /usr/bin/python3 -c 'import json,sys
files = json.load(sys.stdin)["bottle"]["stable"]["files"]
for tag in ("sequoia", "sonoma", "ventura"):
    if tag in files: print(files[tag]["url"]); break')"
  [ -n "$URL" ] || { echo "error: no Intel gettext bottle found" >&2; exit 1; }
  tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
  curl -sfL -H 'Authorization: Bearer QQ==' "$URL" -o "$tmp/bottle.tar.gz"
  tar -xzf "$tmp/bottle.tar.gz" -C "$tmp"
  mkdir -p "$HOME/lib"
  cp "$tmp"/gettext/*/lib/libintl.8.dylib "$LOCAL_LIB"
fi
echo "==> libintl: $LOCAL_LIB"

# 3 — repoint every Mach-O in every cached dmgbuild bundle.
shopt -s nullglob
BUNDLES=("$HOME"/Library/Caches/electron-builder/dmg-builder@*/dmgbuild-bundle-*)
[ "${#BUNDLES[@]}" -gt 0 ] || {
  echo "==> no cached dmgbuild bundle yet — run electron-builder --mac once, then rerun this" >&2
  exit 0
}
for bundle in "${BUNDLES[@]}"; do
  echo "==> patching bundle: $bundle"
  find "$bundle" -type f | while read -r f; do
    file "$f" | grep -q "Mach-O" || continue
    otool -L "$f" 2>/dev/null | grep -q "$BREW_PATH" || continue
    echo "    $f"
    install_name_tool -change "$BREW_PATH" "$LOCAL_LIB" "$f"
    codesign -f -s - "$f" 2>/dev/null || true
  done
done
echo "==> done"
