#!/usr/bin/env bash
# fetch-librespot-ffi.test.sh — fixture table for the pinned-hash check
# (aria.fm-kpfi).
#
# The fetch script embeds whatever it downloads into every build, so the cases
# that matter are the ones where it would accept bytes it shouldn't: a
# changed download, a cache stamp written to match changed bytes, a missing
# pin, and a pin file left behind by a version bump.
#
# Each case runs the real script in a scratch copy of the repo layout,
# downloading from a file:// "registry" through LIBRESPOT_FFI_BASE_URL. The
# registry holds the real staged linux cdylib, so the ISA gate sees a real
# ELF. scripts/fetch-librespot-ffi.sh must have staged it first, as it does
# in CI.

set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
ROOT="$PWD"
REAL="$ROOT/internal/librespot/embedded/librespot_ffi.so"
if [ ! -s "$REAL" ]; then
  echo "error: $REAL is not staged; run scripts/fetch-librespot-ffi.sh first" >&2
  exit 1
fi

ART=liblibrespot_ffi-linux-x86_64.so
VER=v9.9.9
pass=0; fail=0
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT INT TERM

sha() { sha256sum "$1" | cut -d' ' -f1; }
GOOD_SHA=$(sha "$REAL")
cp "$REAL" "$TMP/good.so"
cp "$REAL" "$TMP/bad.so"
printf 'X' | dd of="$TMP/bad.so" bs=1 seek=4096 conv=notrunc 2>/dev/null
BAD_SHA=$(sha "$TMP/bad.so")

# new_repo <name> <registry bytes> <pins body>: a scratch repo whose registry
# serves the given bytes under $ART, with the given pin file.
new_repo() {
  local d="$TMP/$1"
  mkdir -p "$d/scripts" "$d/registry"
  cp "$ROOT/scripts/fetch-librespot-ffi.sh" "$ROOT/scripts/gitlab-curl.sh" "$d/scripts/"
  echo "$VER" > "$d/librespot-ffi.version"
  cp "$2" "$d/registry/$ART"
  printf '%s\n' "$3" > "$d/librespot-ffi.sha256"
  echo "$d"
}

# run <repo>: runs the fetch for linux x86_64; output in $OUT, exit in $RC.
run() {
  OUT=$(LIBRESPOT_FFI_BASE_URL="file://$1/registry" bash "$1/scripts/fetch-librespot-ffi.sh" linux x86_64 2>&1)
  RC=$?
}

dest() { echo "$1/internal/librespot/embedded/librespot_ffi.so"; }

check() { # check <name> <condition-result 0|1> <detail>
  if [ "$2" -eq 0 ]; then
    pass=$((pass + 1)); echo "ok   $1"
  else
    fail=$((fail + 1)); echo "FAIL $1: $3"; echo "$OUT" | sed 's/^/       /'
  fi
}

PINS_OK="# version: $VER
$GOOD_SHA  $ART"

# 1. The pinned bytes are staged, and a second run is a cache hit.
R=$(new_repo good "$TMP/good.so" "$PINS_OK")
run "$R"
[ "$RC" -eq 0 ] && [ "$(sha "$(dest "$R")")" = "$GOOD_SHA" ]
check "pinned bytes are staged" $? "exit $RC"
run "$R"
[ "$RC" -eq 0 ] && grep -q "up to date" <<<"$OUT"
check "a second run is a cache hit" $? "exit $RC"

# 2. A changed download is refused, and nothing is left staged.
R=$(new_repo tampered "$TMP/bad.so" "$PINS_OK")
run "$R"
[ "$RC" -ne 0 ] && grep -q "sha256" <<<"$OUT" && [ ! -e "$(dest "$R")" ]
check "a changed download is refused and removed" $? "exit $RC, staged: $(ls "$(dest "$R")" 2>&1)"

# 3. A stamp written to match changed bytes is not a cache hit: the staged
#    file must match the pin, not just the stamp.
R=$(new_repo forged "$TMP/good.so" "$PINS_OK")
mkdir -p "$(dirname "$(dest "$R")")"
cp "$TMP/bad.so" "$(dest "$R")"
echo "$VER $ART $BAD_SHA" > "$(dirname "$(dest "$R")")/.librespot_ffi.so.stamp"
run "$R"
[ "$RC" -eq 0 ] && ! grep -q "up to date" <<<"$OUT" && [ "$(sha "$(dest "$R")")" = "$GOOD_SHA" ]
check "a forged stamp doesn't keep changed bytes" $? "exit $RC, staged $(sha "$(dest "$R")" 2>/dev/null)"

# 4. No pin for the artifact fails closed.
R=$(new_repo unpinned "$TMP/good.so" "# version: $VER")
run "$R"
[ "$RC" -ne 0 ] && grep -q "no pinned sha256" <<<"$OUT" && [ ! -e "$(dest "$R")" ]
check "an artifact with no pin is refused" $? "exit $RC"

# 5. A pin file for another version (a bump that forgot the pins) fails closed.
R=$(new_repo stale "$TMP/good.so" "# version: v0.0.1
$GOOD_SHA  $ART")
run "$R"
[ "$RC" -ne 0 ] && grep -q "pins v0.0.1" <<<"$OUT"
check "a pin file for another version is refused" $? "exit $RC"

echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
