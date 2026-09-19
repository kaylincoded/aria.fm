#!/usr/bin/env bash
# mutation-sentinel.sh — break the product on purpose, one line at a time, and
# record which tier notices (aria.fm-8w2r, w1-frontend-proof-10).
#
# Every claim about what a test suite covers is a prediction until something
# breaks and the suite says so. This project's audit exists because predictions
# were reported as results, and a green suite is the least informative run it
# can produce: it looks identical whether it is covering the code or merely
# executing next to it.
#
# So each mutation below changes ONE line of source that a specific tier claims
# to cover, and the tier is expected to fail. A mutation that SURVIVES is the
# useful output: it names something nobody is testing, and it is reported as an
# uncovered case rather than quietly dropped.
#
# This is not a mutation-testing framework and must not grow into one. It is a
# fixed, readable table of cases, each chosen because a human decided it was
# the thing that tier exists to catch.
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
# The sentinel's own risk is leaving a mutation behind. Two guards: it refuses
# to start against a dirty tree (so `git checkout` can always restore), and it
# restores on EVERY exit path including an interrupt.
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
  # The browser tier runs against frontend/dist, so a mutated bundle outlives
  # the mutated source. Rebuild from the restored tree or the next unrelated
  # run inherits this one's damage.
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
    # The browser tier drives the BUILT bundle, so a source mutation is
    # invisible to it until the bundle is rebuilt. Skipping this is how a
    # sentinel reports "caught" or "survived" about the wrong code entirely.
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
    # Name the spec that caught it: "which test failed" is the part that makes
    # this a coverage record rather than a pass/fail bit.
    #
    # `.` not `[^\n]`: inside a POSIX bracket expression that is "not a
    # backslash and not the letter n", so it truncated every captured name at
    # its first n — "queueCou", "e2e/tra". grep is line-based regardless.
    # ANSI is stripped first so colour codes do not eat the width.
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

# The progress clock's one load-bearing number (aria.fm-yvdb). Absorbing a
# drift over twice its size is what keeps the correction under real time, so
# the bar converges without ever reversing. Halve the ratio and it absorbs at
# 2x, which means any bar that was AHEAD of the truth has to run backwards to
# meet it — the exact thing a glide is supposed to stop doing.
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

# A focused slider swallowing the transport's shortcuts (aria.fm-yvdb). The
# global key handler used to treat every <input> as somewhere the user is
# typing, so clicking the seek bar left play/pause, next and previous dead
# until you clicked somewhere else. Putting "range" back in the typing set
# restores that exactly.
#
# Note which spec has to catch it: a pointer seek also blurs the bar now, so
# every mouse-driven test still passes with this mutation in place. Only the
# one that tabs to the bar first can see it.
mutate browser \
  frontend/src/App.tsx \
  "a focused slider swallows the play/pause shortcut again" \
  'const TYPING_INPUT_TYPES = new Set([
  "text",' \
  'const TYPING_INPUT_TYPES = new Set([
  "range",
  "text",' \
  "(cd frontend && ./node_modules/.bin/playwright test seek-focus --reporter=list)"

# The bug that shipped once already (aria.fm-yvdb). The first fix made the
# VALUE move every frame and left the fill as a gradient hard stop, which
# cannot land between two pixels — so the bar still ticked, about eight times a
# second, and the spec covering it went green the whole time because it read
# the property rather than the pixels.
#
# This mutation reproduces that exactly: quantise the fill's transform to whole
# pixels at the harness's 1280px viewport. Nothing about the page looks broken
# to a spec reading positions; the bar still advances and still lands in the
# right place. Only the screenshot comparison in progress-glide.spec.ts sees it.
mutate browser \
  frontend/src/lib/progressGlide.ts \
  "the progress bar snaps to whole pixels again" \
  'return `translateX(${(pct - 100).toFixed(4)}%)`;' \
  'return `translateX(${(Math.round((pct - 100) * 12.8) / 12.8).toFixed(4)}%)`;' \
  "(cd frontend && ./node_modules/.bin/playwright test progress-glide --reporter=list)"

# ----------------------------------------------------------------- shell ----
# Tier 3: node --test over the Electron shell. No browser, no Go.
#
# The mutation is the shell's central safety rule: a packaged build that
# launched no sidecar must refuse to load whatever is answering on the port,
# because it is not ours.
#
# The first candidate here was rejected, and why is worth keeping. Changing
# rendererNeedsReload's origin comparison from `!==` to `!startsWith` survives
# the whole shell suite — including a test called "origin match is exact, not a
# prefix" — and that is NOT an uncovered case. It is an EQUIVALENT mutation: an
# origin is scheme://host:port, a valid port cannot carry trailing characters,
# and so no parseable origin can start with ours without being ours. The
# test's three look-alikes all fail to parse and take the catch branch instead.
# A sentinel cannot tell an equivalent mutant from a coverage hole, which is
# why each case here has to be one a human checked is actually observable.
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
# The tier exists because of what the decomposition work covered. app.go's
# library, catalog and radio code is mostly delegation and bookkeeping, and
# coverage over code shaped like that is worth very little: a test that calls
# SaveTracks and checks it returned nil executes every statement in it and
# would pass against a body that called SaveAlbums. The tests assert the
# OUTGOING call for exactly that reason, and these mutations are the argument
# that they do.
#
# Every case below is a one-token change that leaves the app working. Music
# still plays, pages still render, nothing errors — which is why none of them
# would be found by running the app and looking at it.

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
