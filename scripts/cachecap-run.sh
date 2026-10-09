#!/usr/bin/env bash
# cachecap-run.sh — one live-app run for aria.fm-80l: launch the app, drive the
# cache-limit slider, tear the app down again.
#
#   scripts/live-lock.sh -- scripts/cachecap-run.sh <out.json> [targetGiB] [restoreGiB]
#
# One script, not two commands: the live lock is held for the wrapped
# command's lifetime, so a separately locked driver would deadlock on the app.
#
# `task dev` launches Electron, whose sidecar binds 127.0.0.1:34115 and owns
# settings.json. The driver attaches its own browser to that origin.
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

# The driver aborts when there is no session, so let librespot finish
# authenticating first.
say "settling 20s for the librespot session"
sleep 20

say "driving: node scripts/cachecap-observe.mjs $OUT $TARGET $RESTORE"
set +e
node scripts/cachecap-observe.mjs "$OUT" "$TARGET" $RESTORE
RC=$?
set -e
say "driver exit $RC"
exit "$RC"
