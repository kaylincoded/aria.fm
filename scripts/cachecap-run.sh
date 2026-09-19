#!/usr/bin/env bash
# cachecap-run.sh — one live-app run for aria.fm-80l: launch the app, drive the
# cache-limit slider, tear the app down again.
#
#   scripts/live-lock.sh -- scripts/cachecap-run.sh <out.json> [targetGiB] [restoreGiB]
#
# WHY THIS IS ONE SCRIPT AND NOT TWO COMMANDS. The live lock is an flock held
# for the lifetime of the command it wraps. Wrapping `task dev` in one terminal
# and the driver in another would deadlock the second on the first, so the
# launch and the drive have to live inside a single lock acquisition. That is
# what this file is for: everything that touches the running app happens under
# the one holder.
#
# The app is `task dev` — the Electron shell, which spawns build/bin/aria-server
# as its sidecar, which is what binds 127.0.0.1:34115 and owns settings.json.
# The driver attaches its own browser to that origin, the way
# scripts/outage-observe.mjs does; the Electron window is along for the ride
# because it is how the sidecar gets launched in dev.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="${1:-$ROOT/cachecap.json}"
TARGET="${2:-23}"
RESTORE="${3:-}"
LOGDIR="$(dirname "$OUT")"
DEVLOG="$LOGDIR/cachecap-taskdev.log"

cd "$ROOT"

say() { printf '[cachecap-run] %s\n' "$*"; }

if curl -fsS -m 2 http://127.0.0.1:34115/health >/dev/null 2>&1; then
  echo "cachecap-run: something is ALREADY serving 127.0.0.1:34115 — refusing." >&2
  echo "The lock is held by this process, so that instance is outside the lock" >&2
  echo "and could write settings.json underneath the reading. Stop it first." >&2
  exit 3
fi

say "starting: task dev (log: $DEVLOG)"
setsid task dev >"$DEVLOG" 2>&1 &
DEV_PID=$!

cleanup() {
  say "tearing down (pgid $DEV_PID)"
  kill -TERM -- "-$DEV_PID" 2>/dev/null || kill -TERM "$DEV_PID" 2>/dev/null || true
  for _ in $(seq 20); do
    pgrep -f 'build/bin/aria-server' >/dev/null || break
    sleep 0.5
  done
  pkill -f 'build/bin/aria-server' 2>/dev/null || true
}
trap cleanup EXIT

say "waiting for /health (frontend build + go build + electron start; up to 300s)"
for i in $(seq 300); do
  if curl -fsS -m 2 http://127.0.0.1:34115/health >/dev/null 2>&1; then
    say "up after ${i}s"
    break
  fi
  if ! kill -0 "$DEV_PID" 2>/dev/null; then
    echo "cachecap-run: task dev exited before the server came up; tail of $DEVLOG:" >&2
    tail -30 "$DEVLOG" >&2
    exit 4
  fi
  sleep 1
done

curl -fsS -m 2 http://127.0.0.1:34115/health >/dev/null || {
  echo "cachecap-run: /health never answered; tail of $DEVLOG:" >&2
  tail -30 "$DEVLOG" >&2
  exit 4
}

# Let the librespot session finish authenticating before the driver asks
# whether it is connected — the driver aborts rather than testing the
# no-session path, and an abort for "we asked too early" would read as a
# result.
say "settling 20s for the librespot session"
sleep 20

say "driving: node scripts/cachecap-observe.mjs $OUT $TARGET $RESTORE"
set +e
node scripts/cachecap-observe.mjs "$OUT" "$TARGET" $RESTORE
RC=$?
set -e
say "driver exit $RC"
exit "$RC"
