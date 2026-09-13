#!/usr/bin/env bash
# check-coverage.sh — a ratchet, not a report.
#
# Fails when a floored package drops below its floor, stops reporting coverage
# at all (renamed, or its tests stopped compiling), or has its tests deleted.
# Nothing in CI measured coverage before this (aria.fm-x0my); the audit found
# coverage inverted toward the packages that were pleasant to test, and a
# number nobody gates on is a number that drifts.
#
# Usage:
#   scripts/check-coverage.sh                 # gate against the floors
#   scripts/check-coverage.sh --show          # print measured coverage, gate nothing
#   scripts/check-coverage.sh --reseed        # rewrite floors from measurement

set -uo pipefail
cd "$(dirname "$0")/.."

FLOORS="scripts/coverage-floors.txt"
PROFILE="${COVERAGE_PROFILE:-$(mktemp -t aria-cover.XXXXXX)}"
# Statement counting can differ by a hair across Go minor versions; this is
# slack for that, not for a real regression.
#
# "A hair" understates it, and the floors in this repo were seeded in the CI
# CONTAINER for that reason. Measured 2026-09-13, desktop go1.27.1 against the
# container's go1.26.8, same commit:
#
#   app       27.4 vs 26.7      imgproxy  88.7 vs 87.0
#   auth      59.8 vs 59.2      mpris     14.9 vs 13.6
#   audio/eq  94.6 vs 94.0      settings  78.5 vs 77.8
#
# Every one of those is larger than EPSILON, and every one is HIGHER locally —
# so floors reseeded on a developer machine are floors CI cannot meet, and the
# push fails on six packages at once. See the --reseed warning below.
EPSILON=0.05

mode="gate"
case "${1:-}" in
  --show)   mode="show" ;;
  --reseed) mode="reseed" ;;
  "")       ;;
  *) echo "unknown argument: $1" >&2; exit 2 ;;
esac

echo "running the suite with coverage (go $(go env GOVERSION))..."
if ! go test ./... -count=1 -coverprofile="$PROFILE" > "$PROFILE.log" 2>&1; then
  echo "FAIL  the test suite did not pass; coverage is not meaningful until it does"
  grep -E '^(FAIL|---)' "$PROFILE.log" | head -20
  exit 1
fi

# pkg -> measured percent, from the per-package summary lines.
declare -A measured
while read -r pkg pct; do
  measured["$pkg"]="$pct"
done < <(sed -E 's/^ok[[:space:]]+//; s/^[[:space:]]+//' "$PROFILE.log" |
         grep -E 'coverage: [0-9.]+% of statements' |
         sed -E 's/^([^[:space:]]+).*coverage: ([0-9.]+)%.*/\1 \2/')

if [ "$mode" = "show" ]; then
  for pkg in $(printf '%s\n' "${!measured[@]}" | sort); do
    printf '%-40s %s%%\n' "$pkg" "${measured[$pkg]}"
  done
  exit 0
fi

if [ "$mode" = "reseed" ]; then
  tmp=$(mktemp)
  grep -E '^\s*#|^\s*$' "$FLOORS" > "$tmp"
  while read -r pkg floor; do
    [ -n "${measured[$pkg]:-}" ] && printf '%s\t%s\n' "$pkg" "${measured[$pkg]}" >> "$tmp"
  done < <(grep -vE '^\s*#|^\s*$' "$FLOORS")
  mv "$tmp" "$FLOORS"
  echo "reseeded $FLOORS from this run — review the diff before committing"
  echo
  echo "WARNING: these numbers come from $(go env GOVERSION) on this machine."
  echo "The CI container runs an older Go that counts statements differently and"
  echo "measures LOWER on several packages — by more than EPSILON, so a reseed"
  echo "here produces floors CI cannot meet. Verify with a push (the pre-push"
  echo "hook runs the real job in the real image) before trusting this diff, and"
  echo "prefer raising a single floor by hand over reseeding the whole file."
  exit 0
fi

fail=0
checked=0
while read -r pkg floor; do
  [ -n "$pkg" ] || continue
  checked=$((checked + 1))

  # A floored package that reports nothing has been renamed, or its tests
  # stopped compiling. Either way the floor is no longer being enforced, and
  # silently passing is how a ratchet becomes decoration.
  if [ -z "${measured[$pkg]:-}" ]; then
    echo "FAIL  $pkg is floored at ${floor}% but reported no coverage at all"
    echo "      (package renamed, removed, or its tests no longer compile)"
    fail=1
    continue
  fi

  # Deleting the tests and keeping the percentage is the other way to satisfy
  # a floor without doing the work.
  dir="${pkg#aria.fm/}"
  if [ -d "$dir" ] && ! ls "$dir"/*_test.go >/dev/null 2>&1; then
    echo "FAIL  $pkg is floored at ${floor}% but has no test files"
    fail=1
    continue
  fi

  got="${measured[$pkg]}"
  if awk -v g="$got" -v f="$floor" -v e="$EPSILON" 'BEGIN { exit !(g < f - e) }'; then
    echo "FAIL  $pkg  ${got}%  below its floor of ${floor}%"
    fail=1
  else
    printf 'ok:   %-40s %s%% (floor %s%%)\n' "$pkg" "$got" "$floor"
  fi
done < <(grep -vE '^\s*#|^\s*$' "$FLOORS")

echo
if [ "$fail" -eq 0 ]; then
  echo "$checked floored package(s) at or above their floors."
else
  echo "Coverage dropped. Either restore it, or lower the floor in $FLOORS"
  echo "as a deliberate one-line diff and say why in the commit message."
fi
exit "$fail"
