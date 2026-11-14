#!/usr/bin/env bash
# check-coverage.sh — a ratchet, not a report.
#
# Fails when a floored package drops below its floor, stops reporting coverage
# at all (renamed, or its tests stopped compiling), or has its tests deleted
# (aria.fm-x0my).
#
# Usage:
#   scripts/check-coverage.sh                 # gate against the floors
#   scripts/check-coverage.sh --show          # print measured coverage, gate nothing
#   scripts/check-coverage.sh --reseed        # rewrite floors from measurement
#   scripts/check-coverage.sh --from-log FILE # gate a run already made with
#                                             # go test -cover ./... (CI's own,
#                                             # so the suite runs once; aria.fm-i24e.37)

set -uo pipefail
cd "$(dirname "$0")/.."

FLOORS="scripts/coverage-floors.txt"
PROFILE="${COVERAGE_PROFILE:-$(mktemp -t aria-cover.XXXXXX)}"
# Slack for rounding only. Newer Go measures up to ~1.7 points higher than the
# CI container's, far more than this, so floors are seeded in the container.
# See the --reseed warning below.
EPSILON=0.05

mode="gate"
fromlog=""
case "${1:-}" in
  --show)   mode="show" ;;
  --reseed) mode="reseed" ;;
  --from-log) fromlog="${2:?--from-log needs the log of a go test -cover run}" ;;
  "")       ;;
  *) echo "unknown argument: $1" >&2; exit 2 ;;
esac

if [ -n "$fromlog" ]; then
  # A run someone else made: CI's go test -cover ./..., which already failed
  # the job if a test failed. Read its per-package lines; run nothing.
  if [ ! -s "$fromlog" ]; then
    echo "FAIL  $fromlog is missing or empty; no coverage was read"
    exit 1
  fi
  if grep -qE '^(FAIL|--- FAIL)' "$fromlog"; then
    echo "FAIL  the run in $fromlog did not pass; coverage is not meaningful until it does"
    grep -E '^(FAIL|--- FAIL)' "$fromlog" | head -20
    exit 1
  fi
  cp "$fromlog" "$PROFILE.log"
else
  echo "running the suite with coverage (go $(go env GOVERSION))..."
  if ! go test ./... -count=1 -timeout 40m -coverprofile="$PROFILE" > "$PROFILE.log" 2>&1; then
    echo "FAIL  the test suite did not pass; coverage is not meaningful until it does"
    grep -E '^(FAIL|---)' "$PROFILE.log" | head -20
    exit 1
  fi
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

  # Reporting nothing means the floor is no longer enforced.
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
