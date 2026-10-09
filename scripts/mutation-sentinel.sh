#!/usr/bin/env bash
# mutation-sentinel.sh — break the product on purpose, one line at a time, and
# record which tier notices (aria.fm-8w2r, w1-frontend-proof-10).
#
# Each mutation changes ONE line a specific tier claims to cover; the tier is
# expected to fail. A mutation that SURVIVES names something nobody is testing.
# This is a fixed, hand-picked table of cases, not a mutation-testing
# framework, and must not grow into one.
#
# Usage:
#   scripts/mutation-sentinel.sh              # every tier
#   scripts/mutation-sentinel.sh unit         # one tier: unit | browser | shell | go
#
# Writes artifacts/mutation-sentinel-<commit>.txt.

set -uo pipefail
cd "$(dirname "$0")/.."

ONLY="${1:-}"

# ---------------------------------------------------------------- safety ----
# Refuses a dirty tree so `git checkout` can always restore, and restores on
# every exit path including an interrupt.
TOUCHED=(
  frontend/src/lib/queueCount.ts
  frontend/src/lib/progressGlide.ts
  frontend/src/App.tsx
  electron/shell-guard.js
  app/library.go
  app/catalog.go
  app/radio.go
)

dirty=$(git status --porcelain -- "${TOUCHED[@]}" 2>/dev/null)
if [ -n "$dirty" ]; then
  echo "These files have uncommitted changes, and this script restores them with" >&2
  echo "git checkout — which would destroy that work:" >&2
  printf '%s\n' "$dirty" >&2
  echo >&2
  echo "Commit or stash first." >&2
  exit 2
fi

restore() {
  git checkout -- "${TOUCHED[@]}" 2>/dev/null
  # A mutated frontend/dist outlives the mutated source; rebuild it clean.
  if [ "$REBUILT" = "1" ]; then
    echo "restoring frontend/dist from clean source..."
    (cd frontend && bun run build) >/dev/null 2>&1
  fi
}
REBUILT=0
trap restore EXIT INT TERM

SHA=$(git rev-parse --short HEAD 2>/dev/null || echo nogit)
mkdir -p artifacts
OUT="artifacts/mutation-sentinel-${SHA}.txt"
: > "$OUT"

say() { printf '%s\n' "$*" | tee -a "$OUT"; }

say "mutation sentinel — ${SHA}"
say "date: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
say ""

CAUGHT=0
SURVIVED=0

# Applies a python replacement to a file, runs a command, and records whether
# the command failed (caught) or passed (survived).
#
# $1 tier  $2 file  $3 description  $4 python-literal old  $5 new  $6 command
mutate() {
  local tier="$1" file="$2" desc="$3" old="$4" new="$5" cmd="$6"

  if [ -n "$ONLY" ] && [ "$ONLY" != "$tier" ]; then return 0; fi

  python3 - "$file" "$old" "$new" <<'PY' || { say "SKIP   [$tier] $desc — the line to mutate is not there any more"; return 0; }
import sys
path, old, new = sys.argv[1], sys.argv[2], sys.argv[3]
s = open(path).read()
if s.count(old) != 1:
    sys.exit(1)
open(path, "w").write(s.replace(old, new))
PY

  if [ "$tier" = "browser" ]; then
    # The browser tier drives the BUILT bundle; without a rebuild it would
    # test the unmutated code.
    REBUILT=1
    (cd frontend && bun run build) >/dev/null 2>&1
  fi

  local log
  log=$(mktemp)
  if eval "$cmd" > "$log" 2>&1; then
    say "SURVIVED  [$tier] $desc"
    say "          nothing failed. This is an UNCOVERED case, not a pass."
    SURVIVED=$((SURVIVED + 1))
  else
    say "caught    [$tier] $desc"
    # Name the spec that caught it. `.` not `[^\n]`: in a POSIX bracket
    # expression that means "not backslash, not n". ANSI is stripped first so
    # color codes do not eat the width.
    sed -r 's/\x1B\[[0-9;]*[A-Za-z]//g' "$log" |
      grep -oE '(✘|✖|✕|×|✗|FAIL|not ok).{0,90}' |
      head -3 | sed 's/^/          /' | tee -a "$OUT"
    CAUGHT=$((CAUGHT + 1))
  fi
  rm -f "$log"

  git checkout -- "$file" 2>/dev/null
}

# ------------------------------------------------------------------ unit ----
# Tier 1: vitest over frontend/src. Pure logic, no DOM, no server.
mutate unit \
  frontend/src/lib/queueCount.ts \
  "the queue badge stops capping at 99+" \
  'return n > 99 ? "99+" : String(n);' \
  'return String(n);' \
  "(cd frontend && bun run test:unit)"

# The progress clock's one load-bearing number (aria.fm-yvdb): below 1, a bar
# that is ahead of the truth has to run backwards to meet it.
mutate unit \
  frontend/src/lib/progressGlide.ts \
  "a drift is absorbed faster than real time, so the bar runs backwards" \
  'export const ABSORB_RATIO = 2;' \
  'export const ABSORB_RATIO = 0.5;' \
  "(cd frontend && bun run test:unit)"

# --------------------------------------------------------------- browser ----
# Tier 2: Playwright over the built bundle with a fixture backend.
mutate browser \
  frontend/src/App.tsx \
  "Previous calls Next — the transport points one way" \
  'const handlePrev = () => runQuiet(() => backend.Previous());' \
  'const handlePrev = () => runQuiet(() => backend.Next());' \
  "(cd frontend && ./node_modules/.bin/playwright test transport --reporter=list)"

# A focused seek bar must not swallow transport shortcuts (aria.fm-yvdb). A
# pointer seek blurs the bar, so only the spec that tabs to it can catch this.
mutate browser \
  frontend/src/App.tsx \
  "a focused slider swallows the play/pause shortcut again" \
  'const TYPING_INPUT_TYPES = new Set([
  "text",' \
  'const TYPING_INPUT_TYPES = new Set([
  "range",
  "text",' \
  "(cd frontend && ./node_modules/.bin/playwright test seek-focus --reporter=list)"

# A fill quantized to whole pixels (at the harness's 1280px viewport) ticks
# visibly but reads correctly as a property (aria.fm-yvdb). Only the screenshot
# comparison in progress-glide.spec.ts sees it.
mutate browser \
  frontend/src/lib/progressGlide.ts \
  "the progress bar snaps to whole pixels again" \
  'return `translateX(${(pct - 100).toFixed(4)}%)`;' \
  'return `translateX(${(Math.round((pct - 100) * 12.8) / 12.8).toFixed(4)}%)`;' \
  "(cd frontend && ./node_modules/.bin/playwright test progress-glide --reporter=list)"

# ----------------------------------------------------------------- shell ----
# Tier 3: node --test over the Electron shell. No browser, no Go.
#
# The shell's central safety rule: a packaged build that launched no sidecar
# must not load whatever is answering on the port.
#
# Not used: rendererNeedsReload's `!==` -> `!startsWith` survives, but it is an
# EQUIVALENT mutant (no parseable origin can start with ours without being
# ours), not a coverage hole. Every case here must be checked as observable.
mutate shell \
  electron/shell-guard.js \
  "a packaged build loads a sidecar it never launched" \
  '  if (!spawnedOwnSidecar) {
    return {
      load: false,' \
  '  if (!spawnedOwnSidecar) {
    return {
      load: true,' \
  "(cd electron && npm test)"

# -------------------------------------------------------------------- go ----
# Tier 4: go test over the app package (aria.fm-q2w8).
#
# Library, catalog and radio code is mostly delegation, where statement
# coverage proves little; the tests assert the OUTGOING call, and these
# one-token mutations (each leaving the app visibly working) check that they do.

mutate go \
  app/library.go \
  "RemoveSavedAlbums removes saved TRACKS — the copy-paste this block invites" \
  'return a.api.RemoveSavedAlbums(a.ctx, ids)' \
  'return a.api.RemoveSavedTracks(a.ctx, ids)' \
  "go test ./app/ -count=1"

mutate go \
  app/library.go \
  "saving a playlist to the library makes the follow public" \
  'return a.api.FollowPlaylist(a.ctx, playlistID, false)' \
  'return a.api.FollowPlaylist(a.ctx, playlistID, true)' \
  "go test ./app/ -count=1"

mutate go \
  app/catalog.go \
  "the album batch reads the artist cache — a permanent cold cache, not an error" \
  'cached, _ := a.metaStore.GetEntities("albums", ids)' \
  'cached, _ := a.metaStore.GetEntities("artists", ids)' \
  "go test ./app/ -count=1"

mutate go \
  app/catalog.go \
  "the artist batch refetches its cache hits, burning the rate limit it exists to save" \
  'got, err := a.api.GetArtists(a.ctx, miss)' \
  'got, err := a.api.GetArtists(a.ctx, ids)' \
  "go test ./app/ -count=1"

mutate go \
  app/radio.go \
  "StartRadio plays the page-sized batch over /play's undocumented uris ceiling" \
  'first, err := station.Take(radioInitialBatch)' \
  'first, err := station.Take(stationViewTracks)' \
  "go test ./app/ -count=1"

mutate go \
  app/radio.go \
  "the station page caches under the resolved seed, so a track seed never hits" \
  'a.stationCache.put(seedURI, view)' \
  'a.stationCache.put(station.Seed, view)' \
  "go test ./app/ -count=1"

mutate go \
  app/radio.go \
  "the radio top-up fires on every poll instead of at the low-water mark" \
  'if len(q.Queue) >= radioLowWater {' \
  'if len(q.Queue) >= radioRefillTo {' \
  "go test ./app/ -count=1"

mutate go \
  app/radio.go \
  "a failing queue write is retried for the rest of the batch" \
  'return // back off; retry on the next poll' \
  'continue' \
  "go test ./app/ -count=1"

say ""
say "${CAUGHT} caught, ${SURVIVED} survived"
if [ "$SURVIVED" -gt 0 ]; then
  say ""
  say "A survived mutation means that tier does not cover the case. That is a"
  say "real result and belongs on an issue — it is not a reason to weaken the"
  say "mutation until it is caught."
fi
say ""
say "transcript: $OUT"

[ "$SURVIVED" -eq 0 ]
