#!/usr/bin/env bash
# perf-harness.sh — measure what the Providers SDK migration may not make
# worse by more than 10% (plan D12, aria.fm-lf48.13): cold and warm library
# load, search latency and time-to-first-audio, on the signed-in account.
#
# Each sample is a fresh -tags production server on a scratch port, with
# empty cache and config dirs, so "cold" means a process that has fetched
# nothing yet. The sign-in comes from the keyring as usual. Audio goes to a
# temporary PipeWire null sink: nothing is audible, and time-to-first-audio
# is read off the sink itself, from outside the app.
#
# The gate is --base. Spotify's own latency drifts by more than 10% over an
# hour, so a phase isn't compared with numbers taken earlier: the base commit
# and the working tree are built side by side and sampled alternately in one
# session, so both see the same network. compare gates on aria.fm's own time
# where it can be split from the service's (each server runs with
# ARIA_TIMING=1 and logs it per call), and on first audio end to end, with
# Holm's correction across the gated metrics (aria.fm-lf48.17). Both builds
# need the timing lines, so the base must be a commit that has them.
#
# It plays a track on your account, which takes over Spotify Connect for a
# few seconds per sample. Close aria.fm first: a second server would appear as
# a second device with the same name.
#
# Usage:
#   scripts/perf-harness.sh --base <ref> [--samples N]   the phase gate
#   scripts/perf-harness.sh [--samples N] [--out NAME]   one run, for the record
#   go run ./cmd/perf-harness compare BASE.json RUN.json
#
# Linux only: the audio capture is PipeWire/PulseAudio. Both builds embed the
# working tree's frontend/dist; the gate measures the server's API, which
# the bundle doesn't take part in.

set -uo pipefail
cd "$(dirname "$0")/.."

SAMPLES=""
NAME=""
BASE_REF=""
# Fixed inputs, so every run measures the same work. Changing either makes
# earlier runs incomparable; compare refuses a mismatch.
QUERY="daft punk"
TRACK="spotify:track:4cOdK2wGLETKBW3PvgPWqT"
while [ $# -gt 0 ]; do
  case "$1" in
    --samples) SAMPLES="${2:-}"; shift ;;
    --out)     NAME="${2:-}"; shift ;;
    --base)    BASE_REF="${2:-}"; shift ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
  shift
done
if [ -z "$SAMPLES" ]; then
  if [ -n "$BASE_REF" ]; then SAMPLES=7; else SAMPLES=5; fi
fi

if pgrep -x aria-server >/dev/null; then
  echo "aria.fm is running (aria-server pid $(pgrep -x aria-server | tr '\n' ' '))." >&2
  echo "Close it first: a second server would register a second playback device under the same name." >&2
  exit 2
fi
for tool in parec pactl curl; do
  command -v "$tool" >/dev/null || { echo "missing $tool" >&2; exit 2; }
done
if [ -n "$BASE_REF" ] && ! git rev-parse --verify -q "$BASE_REF^{commit}" >/dev/null; then
  echo "unknown base ref: $BASE_REF" >&2; exit 2
fi
if [ ! -d frontend/dist/assets ]; then
  echo "frontend/dist is missing — run: (cd frontend && bun run build)" >&2
  exit 2
fi

WORK=$(mktemp -d)
HARNESS="$WORK/perf-harness"
SINK="aria_perf_$$"
SINK_MODULE=""
SERVER_PID=""

stop_server() {
  if [ -n "$SERVER_PID" ] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null
    for _ in $(seq 1 25); do
      kill -0 "$SERVER_PID" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "$SERVER_PID" 2>/dev/null
    wait "$SERVER_PID" 2>/dev/null
  fi
  SERVER_PID=""
}
cleanup() {
  stop_server
  [ -n "$SINK_MODULE" ] && pactl unload-module "$SINK_MODULE" 2>/dev/null
  rm -rf "$WORK"
}
trap cleanup EXIT INT TERM

# build_server <tree> <out>: a -tags production server from a source tree,
# embedding this working tree's frontend build.
build_server() {
  rm -rf "$1/internal/webui/dist" && cp -r frontend/dist "$1/internal/webui/dist"
  (cd "$1" && go build -tags production -o "$2" ./cmd/aria-server)
}

echo "building the harness and the working tree's server..."
go build -o "$HARNESS" ./cmd/perf-harness || exit 2
build_server . "$WORK/head-server" || exit 2

if [ -n "$BASE_REF" ]; then
  echo "building $BASE_REF's server..."
  mkdir -p "$WORK/base-tree"
  git archive "$BASE_REF" | tar -x -C "$WORK/base-tree" || exit 2
  # The native library is staged, not tracked: let the base stage its own
  # pinned version, or reuse this tree's when it has no fetch script.
  if [ -x "$WORK/base-tree/scripts/fetch-librespot-ffi.sh" ]; then
    (cd "$WORK/base-tree" && scripts/fetch-librespot-ffi.sh linux >/dev/null) || exit 2
  elif [ -d internal/librespot/embedded ]; then
    mkdir -p "$WORK/base-tree/internal/librespot"
    cp -r internal/librespot/embedded "$WORK/base-tree/internal/librespot/"
  fi
  build_server "$WORK/base-tree" "$WORK/base-server" || exit 2
fi

SINK_MODULE=$(pactl load-module module-null-sink "sink_name=$SINK" "sink_properties=device.description=aria.fm-perf-harness") || exit 2

HEAD_COMMIT="$(git rev-parse HEAD)"
git diff --quiet HEAD -- . ':!.beads' 2>/dev/null || HEAD_COMMIT="$HEAD_COMMIT-dirty"
STAMP=$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p artifacts

# sample <label> <server> <n>: one fresh server, one sample file. A sample
# whose Play produced no sound (perf-harness exit 3) is a delivery failure,
# not a latency: every harness server registers the same Connect device id,
# and Spotify can deliver to the previous, killed server for a while. It is
# retried on a fresh server after a pause, at most twice, and every retry is
# reported with the results.
RETRIES="$WORK/retries"
: > "$RETRIES"
sample() {
  local attempt rc
  for attempt in 1 2 3; do
    sample_once "$@"; rc=$?
    [ "$rc" -eq 0 ] && return 0
    if [ "$rc" -ne 3 ] || [ "$attempt" -eq 3 ]; then
      echo "$1 sample $3 failed; server log tail:" >&2; tail -20 "$WORK/$1-$3/server.log" >&2; exit 1
    fi
    echo "$1 sample $3: no audio (attempt $attempt); retrying on a fresh server in 15s" | tee -a "$RETRIES"
    sleep 15
  done
}

sample_once() {
  local dir="$WORK/$1-$3"
  mkdir -p "$dir/cache" "$dir/config" "$dir/data"
  local port origin
  port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')
  origin="http://127.0.0.1:$port"
  export ARIA_API_CREDENTIAL="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"

  echo "$1 sample $3/$SAMPLES on $origin"
  XDG_CACHE_HOME="$dir/cache" XDG_CONFIG_HOME="$dir/config" XDG_DATA_HOME="$dir/data" \
    PULSE_SINK="$SINK" ARIA_SERVER_ADDR="127.0.0.1:$port" ARIA_TIMING=1 \
    "$2" > "$dir/server.log" 2>&1 &
  SERVER_PID=$!
  local ready=0
  for _ in $(seq 1 60); do
    if curl -fsS --max-time 1 "$origin/health" >/dev/null 2>&1; then ready=1; break; fi
    kill -0 "$SERVER_PID" 2>/dev/null || break
    sleep 0.25
  done
  if [ "$ready" -ne 1 ]; then
    echo "server didn't come up:" >&2; tail -20 "$dir/server.log" >&2; exit 2
  fi
  local rc=0
  "$HARNESS" sample -origin "$origin" -query "$QUERY" -track "$TRACK" \
    -monitor "$SINK.monitor" -log "$dir/server.log" -out "$dir/sample.json" || rc=$?
  stop_server
  return "$rc"
}

# retries_note prints the retries this run needed, for the record.
retries_note() {
  if [ -s "$RETRIES" ]; then
    echo "retried samples ($(wc -l < "$RETRIES")):"
    cat "$RETRIES"
  else
    echo "retried samples: none"
  fi
}

# report <label> <commit> <out-name>: fold that build's samples into a run.
report() {
  "$HARNESS" report -out "artifacts/$3.json" -commit "$2" -query "$QUERY" -track "$TRACK" \
    "$WORK/$1"-*/sample.json | tee "artifacts/$3.txt"
}

if [ -z "$BASE_REF" ]; then
  NAME="${NAME:-perf-$(git rev-parse --short HEAD)-${STAMP}}"
  for i in $(seq 1 "$SAMPLES"); do sample head "$WORK/head-server" "$i"; done
  report head "$HEAD_COMMIT" "$NAME"
  retries_note | tee -a "artifacts/$NAME.txt"
  echo
  echo "run: artifacts/$NAME.json"
  exit 0
fi

# Alternate the builds, and which one goes first each round, so drift in the
# network over the session lands on both sides equally.
for i in $(seq 1 "$SAMPLES"); do
  if [ $((i % 2)) -eq 1 ]; then
    sample base "$WORK/base-server" "$i"; sample head "$WORK/head-server" "$i"
  else
    sample head "$WORK/head-server" "$i"; sample base "$WORK/base-server" "$i"
  fi
done

NAME="${NAME:-perf-gate-${STAMP}}"
report base "$(git rev-parse "$BASE_REF^{commit}")" "$NAME-base" >/dev/null
report head "$HEAD_COMMIT" "$NAME-head" >/dev/null
echo
"$HARNESS" compare "artifacts/$NAME-base.json" "artifacts/$NAME-head.json" | tee "artifacts/$NAME-compare.txt"
status=${PIPESTATUS[0]}
retries_note | tee -a "artifacts/$NAME-compare.txt"
echo
echo "gate: artifacts/$NAME-compare.txt"
exit "$status"
