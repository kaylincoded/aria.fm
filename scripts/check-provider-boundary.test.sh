#!/usr/bin/env bash
# check-provider-boundary.test.sh — fixture table for the provider ratchet.
#
# Runs scripts/check-provider-boundary.sh against throwaway git repos, so the
# gate's refusals and its passes are both checked without touching the real
# tree. Both directions of the ratchet matter: a count above the floor is new
# coupling, and a count below it is a reduction nobody recorded.

set -uo pipefail
cd "$(dirname "$0")/.."
GATE="$PWD/scripts/check-provider-boundary.sh"

pass=0; fail=0
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

# A fixture repo with every scope directory, the given floor, and N coupled
# lines spread across two directories.
fixture() {
  # Two statements: in one `local`, $name would expand before it's assigned.
  local name="$1" floor="$2" lines="$3"
  local dir="$WORK/$name"
  mkdir -p "$dir/scripts" "$dir/app" "$dir/internal" "$dir/pkg" "$dir/cmd" "$dir/frontend/src" "$dir/electron"
  git -C "$dir" init -q
  printf '# fixture floor\n%s\n' "$floor" > "$dir/scripts/provider-boundary-floor.txt"
  : > "$dir/app/a.go"
  local i
  for ((i = 0; i < lines; i++)); do
    if ((i % 2)); then echo "var x$i = librespotThing()" >> "$dir/app/a.go"
    else echo "// calls the Spotify Web API $i" >> "$dir/internal/b.go"; fi
  done
  echo "// Liked Songs is aria.fm vocabulary, not a provider name" > "$dir/frontend/src/c.ts"
  echo "plain line" > "$dir/pkg/d.go"; echo "x" > "$dir/cmd/e.go"; echo "y" > "$dir/electron/f.js"
  git -C "$dir" add -A
  echo "$dir"
}

check() {
  local want="$1" desc="$2" dir="$3"; shift 3
  # An empty or non-fixture path would let the gate fall back to the real
  # repo and "pass" without testing anything — which is how the first draft
  # of this file reported 8 passes from broken fixtures.
  case "$dir" in
    "$WORK"/?*) ;;
    *) printf 'FAIL  %-58s fixture path %q is not under the scratch dir\n' "$desc" "$dir"; fail=$((fail + 1)); return ;;
  esac
  PROVIDER_BOUNDARY_ROOT="$dir" "$GATE" "$@" >/dev/null 2>&1
  local got=$?
  if [ "$got" -eq "$want" ]; then
    printf 'ok    %-58s (exit %d)\n' "$desc" "$got"; pass=$((pass + 1))
  else
    printf 'FAIL  %-58s want exit %d, got %d\n' "$desc" "$want" "$got"; fail=$((fail + 1))
  fi
}

echo "--- passes ---"
d=$(fixture equal 4 4);        check 0 "count equals floor" "$d"
d=$(fixture zero 0 0);         check 0 "zero coupling, zero floor (the goal)" "$d"
d=$(fixture show 9 4);         check 0 "--show never gates, even off-floor" "$d" --show

echo "--- refusals ---"
d=$(fixture grew 4 5);         check 1 "count above floor (new coupling)" "$d"
d=$(fixture shrank 4 3);       check 1 "count below floor, floor not lowered" "$d"
d=$(fixture lowerup 4 4);      check 1 "--lower refuses when count isn't below" "$d" --lower
d=$(fixture nofloor 4 4); rm -f "$d/scripts/provider-boundary-floor.txt"
                               check 2 "floor file missing" "$d"
d=$(fixture badfloor 4 4); printf '# only comments\n' > "$d/scripts/provider-boundary-floor.txt"
                               check 2 "floor file without a number" "$d"
d=$(fixture noscope 4 4); rm -rf "$d/electron"
                               check 2 "a scope directory vanished" "$d"

echo "--- case and vocabulary ---"
d=$(fixture caps 1 0); echo "SPOTIFY_CLIENT_ID" > "$d/pkg/d.go"; git -C "$d" add -A
                               check 0 "upper-case identifier counts (floor 1)" "$d"
d=$(fixture liked 0 0);        check 0 "'Liked Songs' alone is not coupling" "$d"
d=$(fixture untracked 4 4); echo "spotify" > "$d/app/new.go"
                               check 0 "untracked files don't count" "$d"

echo "--- --lower round trip ---"
d=$(fixture lower 6 4)
check 0 "--lower writes the new floor" "$d" --lower
check 0 "gate passes after --lower" "$d"
if grep -q '^# fixture floor' "$d/scripts/provider-boundary-floor.txt"; then
  printf 'ok    %-58s\n' "--lower keeps the file's comments"; pass=$((pass + 1))
else
  printf 'FAIL  %-58s\n' "--lower keeps the file's comments"; fail=$((fail + 1))
fi

echo
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
