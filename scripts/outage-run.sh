#!/usr/bin/env bash
# outage-run.sh — one live outage observation, start to finish.
#
# Starts a real aria-server, waits until it has an authenticated librespot
# session, runs scripts/outage-observe.mjs against it, then stops the server
# and leaves the server log next to the observation.
#
# WHY THIS EXISTS. The observation harness needs a running app, and the running
# app and the harness must be inside ONE live-lock hold: taking the lock twice
# from nested processes deadlocks on the same flock, and taking it only for the
# harness would leave the app itself unserialized, which is the thing the lock
# is for (see scripts/live-lock.sh). So the lock wraps this script, and this
# script owns the app's whole lifetime.
#
# USAGE (always under the lock):
#   scripts/live-lock.sh -- scripts/outage-run.sh <out.json> <all|ap> <secs> [--play] [--tail=N]
#
# The server log path is <out.json>.server.log. A run that produced no
# 'context deadline exceeded' during the cut window is a cut that quietly did
# nothing, and the log is how that is told apart from a real null result
# (aria.fm-tebo).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${1:?usage: outage-run.sh <out.json> <all|ap> <secs> [--play] [--tail=N]}"
shift
LOG="${OUT}.server.log"
BIN="$ROOT/build/bin/aria-server"

# The lock must already be held — by our parent, via live-lock.sh. If flock can
# take it right now then nobody holds it, which means this run is not
# serialized against the other live verifications and its result would not be
# trustworthy. Refuse rather than produce a reading that looks fine.
LOCK="${ARIA_LIVE_LOCK:-/tmp/aria-fm-live-verify.lock}"
if flock -n "$LOCK" true 2>/dev/null; then
  echo "outage-run: the live lock is NOT held — run me under scripts/live-lock.sh --" >&2
  exit 2
fi

[ -x "$BIN" ] || { echo "outage-run: no $BIN (run: task frontend:build && task librespot:stage && go build -o build/bin/aria-server ./cmd/aria-server)" >&2; exit 2; }

if ss -ltn 2>/dev/null | grep -q '127.0.0.1:34115'; then
  echo "outage-run: something is already listening on 127.0.0.1:34115" >&2
  exit 2
fi

"$BIN" >"$LOG" 2>&1 &
SERVER=$!
cleanup() {
  kill "$SERVER" 2>/dev/null || true
  wait "$SERVER" 2>/dev/null || true
  echo "outage-run: server stopped; log at $LOG"
}
trap cleanup EXIT INT TERM

# Wait for the listener, then for a real Spotify session. An unauthenticated
# app would observe an outage against nothing at all.
for _ in $(seq 60); do
  curl -sf -m 2 http://127.0.0.1:34115/health >/dev/null 2>&1 && break
  sleep 1
done
curl -sf -m 2 http://127.0.0.1:34115/health >/dev/null || { echo "outage-run: server never came up" >&2; exit 1; }

for _ in $(seq 90); do
  grep -qi 'Authenticated as' "$LOG" && break
  sleep 1
done
if ! grep -qi 'Authenticated as' "$LOG"; then
  echo "outage-run: no authenticated librespot session after 90s — refusing to cut against a signed-out app" >&2
  tail -20 "$LOG" >&2
  exit 1
fi
echo "outage-run: $(grep -i -m1 'Authenticated as' "$LOG")"

node "$ROOT/scripts/outage-observe.mjs" "$OUT" "$@"
