#!/usr/bin/env bash
# live-lock.sh — serialize live-app verification runs across worktrees.
#
# WHY. The four gated issues from the delivery audit (aria.fm-a8t, -80l, -ota,
# -b1h) each need a running aria.fm with a real signed-in session, and they are
# being worked in parallel worktrees. Exactly one such run may exist at a time:
#
#   - The app holds a single-instance lock; a second launch quits rather
#     than starting a session of its own.
#   - ~/.config/aria.fm is one profile, shared by every checkout.
#     settings.json is the very thing aria.fm-80l asserts on, so a second
#     instance writing it invalidates the reading.
#   - There is one Spotify account and one active device.
#   - Two sessions refreshing the same token race and rotate each other out
#     (aria.fm-8bm), which costs a human re-sign-in to recover.
#
# So the constraint is not politeness about CPU. A concurrent run does not slow
# a verification down, it makes its result untrue, and the failure looks like a
# real defect rather than like contention. That is the mistake this prevents.
#
# USAGE.
#   scripts/live-lock.sh -- task dev
#   scripts/live-lock.sh --timeout 1800 -- scripts/signin-proof-run.sh
#   scripts/live-lock.sh --timeout 5400 -- scripts/live-proof-run.sh soak
#   scripts/live-lock.sh --status
#
# The lock is released when the command exits, including on kill -9, because it
# is an flock on a file descriptor rather than a file whose existence means
# something. A crashed agent does not wedge the queue.
set -euo pipefail

LOCK="${ARIA_LIVE_LOCK:-/tmp/aria-fm-live-verify.lock}"
HOLDER="${LOCK}.holder"
TIMEOUT=3600

usage() { sed -n '2,30p' "$0" | sed 's/^# \{0,1\}//'; exit "${1:-0}"; }

while [ $# -gt 0 ]; do
  case "$1" in
    --timeout) TIMEOUT="$2"; shift 2 ;;
    --status)
      if flock -n "$LOCK" true 2>/dev/null; then
        echo "live-lock: free"
      else
        echo "live-lock: HELD — $(cat "$HOLDER" 2>/dev/null || echo 'holder unknown')"
      fi
      exit 0 ;;
    --help|-h) usage 0 ;;
    --) shift; break ;;
    *) echo "live-lock: unexpected argument '$1' (did you forget --?)" >&2; usage 2 ;;
  esac
done

[ $# -gt 0 ] || { echo "live-lock: no command given" >&2; usage 2; }

touch "$LOCK"

if ! flock -n "$LOCK" true 2>/dev/null; then
  echo "live-lock: waiting (up to ${TIMEOUT}s) — $(cat "$HOLDER" 2>/dev/null || echo 'holder unknown')" >&2
fi

exec 9>"$LOCK"
if ! flock -w "$TIMEOUT" 9; then
  echo "live-lock: timed out after ${TIMEOUT}s waiting for $LOCK" >&2
  echo "live-lock: current holder — $(cat "$HOLDER" 2>/dev/null || echo 'unknown')" >&2
  exit 75   # EX_TEMPFAIL: a retryable condition, not a failed verification
fi

printf '%s | pid %s | %s | %s\n' \
  "$(date -Is)" "$$" "$(git -C "$(dirname "$0")/.." rev-parse --abbrev-ref HEAD 2>/dev/null || echo '?')" "$*" \
  > "$HOLDER"
trap 'rm -f "$HOLDER"' EXIT

"$@"
