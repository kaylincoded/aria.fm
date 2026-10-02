#!/usr/bin/env bash
# check-provider-boundary.sh — the Spotify-specific surface may only shrink.
#
# ADR 0001's boundary rule says aria.fm itself carries no provider-specific
# logic; everything specific to a service lives in that provider's own repo.
# Today the whole app is wired to one provider, so the rule starts as a count
# to work down rather than a line already held. This is that count, as a
# ratchet (aria.fm-lf48.12), in the same spirit as check-coverage.sh: a number
# nobody gates on is a number that drifts.
#
# What it counts: tracked lines in the product tree (app internal pkg cmd
# frontend/src electron) that match a provider identifier, case-insensitively,
# anywhere in the line — spotifyAPI and librespot_ffi count, on purpose.
#
# "Liked Songs" is aria.fm's own name for the Like collection, not a Spotify
# leak, and matches no pattern here. It needs no allowlist.
#
# The floor in scripts/provider-boundary-floor.txt must EQUAL the count:
#   count > floor   new provider coupling crept in — fail
#   count < floor   coupling was removed, but the floor wasn't lowered in the
#                   same commit — fail, and say which number to write
# The second case is deliberate. A phase that removes coupling records the new
# floor in its own diff, so every reduction is visible in review and the floor
# can never sit above the real count with slack to re-grow into.
#
# Usage:
#   scripts/check-provider-boundary.sh            # gate against the floor
#   scripts/check-provider-boundary.sh --show     # per-directory counts, gate nothing
#   scripts/check-provider-boundary.sh --lower    # write the current count as the floor,
#                                                 # only when it is BELOW the floor
#
# PROVIDER_BOUNDARY_ROOT overrides the repo root; the fixture test uses it.

set -uo pipefail
cd "${PROVIDER_BOUNDARY_ROOT:-$(dirname "$0")/..}" || exit 2

FLOOR_FILE="scripts/provider-boundary-floor.txt"
SCOPE=(app internal pkg cmd frontend/src electron)
PATTERN='spotify|librespot|spclient|scdn'

mode="gate"
case "${1:-}" in
  --show)  mode="show" ;;
  --lower) mode="lower" ;;
  "")      ;;
  *) echo "usage: $0 [--show|--lower]" >&2; exit 2 ;;
esac

# A scope directory that silently vanished would make the count drop and the
# gate demand a lower floor for the wrong reason. Refuse instead.
for d in "${SCOPE[@]}"; do
  if [ ! -d "$d" ]; then
    echo "check-provider-boundary: scope directory '$d' is missing; refusing to count" >&2
    exit 2
  fi
done

count_in() {
  # git grep exits 1 on no match; that is a count of zero, not an error.
  { git grep -c -I -i -E "$PATTERN" -- "$@" || true; } | awk -F: '{s += $NF} END {print s + 0}'
}

count=$(count_in "${SCOPE[@]}")

if [ "$mode" = "show" ]; then
  for d in "${SCOPE[@]}"; do printf '%-14s %s\n' "$d" "$(count_in "$d")"; done
  printf '%-14s %s\n' "total" "$count"
  exit 0
fi

if [ ! -f "$FLOOR_FILE" ]; then
  echo "check-provider-boundary: $FLOOR_FILE is missing" >&2
  exit 2
fi
floor=$(grep -vE '^\s*(#|$)' "$FLOOR_FILE" | head -1 | tr -d '[:space:]')
case "$floor" in
  ''|*[!0-9]*) echo "check-provider-boundary: $FLOOR_FILE has no numeric floor" >&2; exit 2 ;;
esac

if [ "$mode" = "lower" ]; then
  if [ "$count" -ge "$floor" ]; then
    echo "check-provider-boundary: count $count is not below floor $floor; --lower only ever lowers" >&2
    exit 1
  fi
  sed -i -E "s/^[0-9]+\$/$count/" "$FLOOR_FILE"
  echo "check-provider-boundary: floor lowered $floor -> $count"
  exit 0
fi

if [ "$count" -gt "$floor" ]; then
  echo "check-provider-boundary: $count provider-specific lines, floor is $floor (+$((count - floor)))." >&2
  echo "New Spotify-specific code in aria.fm. It belongs in the provider's own repo (ADR 0001)." >&2
  # A count can't say WHICH line is new, and listing matches would only
  # pretend to. The diff against your base branch can:
  echo "Find the new lines with:" >&2
  echo "  git diff develop -- ${SCOPE[*]} | grep -iE '^\\+.*($PATTERN)'" >&2
  exit 1
fi
if [ "$count" -lt "$floor" ]; then
  echo "check-provider-boundary: $count provider-specific lines, floor is $floor ($((count - floor)))." >&2
  echo "Coupling went down — lower the floor in this same commit:" >&2
  echo "  scripts/check-provider-boundary.sh --lower" >&2
  exit 1
fi

echo "check-provider-boundary: $count provider-specific lines (floor $floor)"
