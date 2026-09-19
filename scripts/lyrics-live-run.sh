#!/usr/bin/env bash
# lyrics-live-run.sh — launch aria.fm and drive scripts/lyrics-live-probe.mjs
# against it, for aria.fm-ota (backend returns lyrics) and aria.fm-b1h (the
# view renders them).
#
# Usage:
#   scripts/live-lock.sh -- scripts/lyrics-live-run.sh [outdir]
#
# ONE LOCK, BOTH HALVES. The launch and the driving are in the same process
# tree on purpose. Wrapping them as two live-lock.sh invocations deadlocks:
# `task dev` holds the flock for as long as the app is up, so a separately
# wrapped driver can never obtain it and exits 75 against its own app.
# outage-observe.mjs does not hit this because it attaches to a server someone
# else is already running.
#
# Exit codes: 0 both halves passed · 1 probe recorded a defect · 2 the app
# never came up · 10 not signed in (a human action — see the probe).
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(dirname "$HERE")"
OUT="${1:-${TMPDIR:-/tmp}/aria-lyrics-proof-$(date +%Y%m%d-%H%M%S)}"
mkdir -p "$OUT"
cd "$ROOT"

echo "--- output: $OUT ---"
setsid task dev > "$OUT/task-dev.log" 2>&1 &
DEV=$!
cleanup() {
  echo "--- tearing down aria.fm (pgid $DEV) ---"
  kill -TERM -- -"$DEV" 2>/dev/null
  for _ in 1 2 3 4 5 6; do kill -0 -- -"$DEV" 2>/dev/null || break; sleep 1; done
  kill -KILL -- -"$DEV" 2>/dev/null
}
trap cleanup EXIT

echo "--- waiting for 127.0.0.1:34115 ---"
up=0
for i in $(seq 1 240); do
  if curl -sf -o /dev/null --max-time 2 http://127.0.0.1:34115/; then up=1; echo "up after ${i}s"; break; fi
  if ! kill -0 "$DEV" 2>/dev/null; then echo "task dev exited early"; tail -40 "$OUT/task-dev.log"; exit 2; fi
  sleep 1
done
[ "$up" = 1 ] || { echo "server never came up"; tail -60 "$OUT/task-dev.log"; exit 2; }

# Let librespot finish connecting before asking it for spclient data.
# GetLyricsJSON returns ErrSessionNotReady until EventSessionConnected, and
# that would read as a lyrics failure rather than as a too-early question.
sleep 20

node "$HERE/lyrics-live-probe.mjs" "$OUT/lyrics-probe.json" "$OUT"
rc=$?
echo "--- probe exit $rc · artifacts in $OUT ---"
exit $rc
