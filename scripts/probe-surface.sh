#!/usr/bin/env bash
# probe-surface.sh — build the server, start it on a scratch loopback port,
# drive cmd/surface-probe against it, tear it down, and keep the transcript.
#
# The probe is the evidence; this is what makes producing it repeatable and
# what stops it lying about which build it describes. It defaults to a
# -tags production binary because that is the shipped thing: a dev build
# serves frontend/dist from the working directory, while the release serves an
# embedded copy, and "we built it" is not "it is being served" (aria.fm-ogie).
#
# Usage: scripts/probe-surface.sh [--dev] [--port N] [--keep]

set -uo pipefail
cd "$(dirname "$0")/.."

TAGS="production"
PORT=""
KEEP=0
while [ $# -gt 0 ]; do
  case "$1" in
    --dev)  TAGS="" ;;
    --port) PORT="${2:-}"; shift ;;
    --keep) KEEP=1 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
  shift
done

WORK=$(mktemp -d)
BIN="$WORK/aria-server"
SERVER_PID=""

cleanup() {
  if [ -n "$SERVER_PID" ] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null
    # Give it a moment to close the listener, then insist.
    for _ in 1 2 3 4 5 6 7 8 9 10; do
      kill -0 "$SERVER_PID" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "$SERVER_PID" 2>/dev/null
    wait "$SERVER_PID" 2>/dev/null
  fi
  [ "$KEEP" -eq 1 ] || rm -rf "$WORK"
}
# Trap every exit path, including an interrupted run — an orphaned server
# holding a port is how the next run produces confusing results.
trap cleanup EXIT INT TERM

# A free ephemeral port, so the probe never collides with a running aria.fm.
if [ -z "$PORT" ]; then
  PORT=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')
fi
ADDR="127.0.0.1:$PORT"
ORIGIN="http://$ADDR"

echo "building the server (tags: ${TAGS:-none})..."
if [ "$TAGS" = "production" ]; then
  # -tags production go:embeds internal/webui/dist. Stage it from the frontend
  # build so the binary serves the bundle that is actually on disk.
  if [ ! -d frontend/dist/assets ]; then
    echo "frontend/dist is missing — run: (cd frontend && bun run build)" >&2
    exit 2
  fi
  rm -rf internal/webui/dist && cp -r frontend/dist internal/webui/dist
  go build -tags production -o "$BIN" ./cmd/aria-server || exit 2
else
  go build -o "$BIN" ./cmd/aria-server || exit 2
fi

# One API credential for both sides (aria.fm-hl3n.6): the server refuses every
# /api call and /ws upgrade without it, and the probe checks both that it is
# required and that it works. Random per run; it lives only in this process's
# environment and the two children's.
export ARIA_API_CREDENTIAL="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"

echo "starting on $ADDR..."
ARIA_SERVER_ADDR="$ADDR" "$BIN" > "$WORK/server.log" 2>&1 &
SERVER_PID=$!

ready=0
for _ in $(seq 1 60); do
  if curl -fsS --max-time 1 "$ORIGIN/health" >/dev/null 2>&1; then ready=1; break; fi
  kill -0 "$SERVER_PID" 2>/dev/null || { echo "server exited during startup:" >&2; cat "$WORK/server.log" >&2; exit 2; }
  sleep 0.25
done
if [ "$ready" -ne 1 ]; then
  echo "server never answered /health within 15s:" >&2
  cat "$WORK/server.log" >&2
  exit 2
fi

# NOT the place for scripts/verify-served-bundle.sh, and the reason is worth
# writing down: this script re-stages internal/webui/dist from frontend/dist
# immediately before building, so the binary it starts is fresh against disk BY
# CONSTRUCTION. A served-bundle check here can never fail — tried it, then
# deliberately rebuilt the frontend behind a stale embed, and the probe still
# reported 28 passed.
#
# A check placed where it cannot fail is decoration that reads like rigour.
# That one belongs against a server someone ELSE started: `task dev`, a
# packaged install, the app already running on :34115 (aria.fm-aca8).

mkdir -p artifacts
SHA=$(git rev-parse --short HEAD 2>/dev/null || echo nogit)
TXT="artifacts/probe-surface-${SHA}.txt"
JSON="artifacts/probe-surface-${SHA}.json"

{
  echo "# aria.fm local surface probe"
  echo "# commit:      $(git rev-parse HEAD 2>/dev/null || echo unknown)"
  echo "# build tags:  ${TAGS:-none}"
  echo "# binary:      sha256 $(sha256sum "$BIN" | cut -c1-16)…"
  echo "# date:        $(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo
} > "$TXT"

go run ./cmd/surface-probe -origin "$ORIGIN" -json "$JSON" >> "$TXT" 2>&1
probe_status=$?

cat "$TXT"
echo
echo "transcript: $TXT"
echo "json:       $JSON"

# Also record the server's own log next to the transcript — a probe row that
# says 403 is more useful beside the line where the server said why.
cp "$WORK/server.log" "artifacts/probe-surface-${SHA}.server.log" 2>/dev/null

exit "$probe_status"
