#!/usr/bin/env bash
# perf-harness.sh — measure what the Providers SDK migration may not make
# worse by more than 10% (plan D12, aria.fm-lf48.13): cold and warm library
# load, search latency and time-to-first-audio, on the signed-in account.
#
# Each sample is a fresh harness process running app.App in-process, as the
# window does (internal/boot; aria.fm-i24e.8), with empty cache and config
# dirs, so "cold" means a process that has fetched nothing yet. The sign-in
# comes from the keyring as usual. Audio goes to a temporary null sink:
# nothing is audible, and time-to-first-audio is read off the sink itself,
# from outside the app. The app plays to ALSA "default". Where that is
# PipeWire's ALSA plugin, only PIPEWIRE_NODE steers it: PULSE_SINK alone sent
# a gate run's samples to the real speakers. PULSE_SINK covers the
# PulseAudio plugin.
#
# The gate is --base. Spotify's latency drifts by more than 10% over an hour,
# so the base commit and the working tree are built side by side and sampled
# alternately in one session. compare gates on aria.fm's own time where it can
# be split from the service's (internal/upstream's busy time, per call), and
# on first audio end to end, with Holm's correction across the gated metrics
# (aria.fm-lf48.17). The base must be a commit with the in-process harness
# (internal/boot); older ones measured the deleted HTTP server.
#
# It plays a track on your account, which takes over Spotify Connect for a
# few seconds per sample. Close aria.fm first: a second copy of the app would
# appear as a second device with the same name.
#
# Usage:
#   scripts/perf-harness.sh --base <ref> [--samples N]   the phase gate
#   scripts/perf-harness.sh [--samples N] [--out NAME]   one run, for the record
#   go run ./cmd/perf-harness compare BASE.json RUN.json
#
# Linux only: the audio capture is PipeWire/PulseAudio.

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

running=$(pgrep -f '(^|/)(aria-fm|aria\.fm[^ ]*\.AppImage)( |$)' | tr '\n' ' ')
if [ -n "$running" ]; then
  echo "aria.fm is running (pid $running)." >&2
  echo "Close it first: a second copy would register a second playback device under the same name." >&2
  exit 2
fi
for tool in parec pactl; do
  command -v "$tool" >/dev/null || { echo "missing $tool" >&2; exit 2; }
done
if [ -n "$BASE_REF" ] && ! git rev-parse --verify -q "$BASE_REF^{commit}" >/dev/null; then
  echo "unknown base ref: $BASE_REF" >&2; exit 2
fi

WORK=$(mktemp -d)
SINK="aria_perf_$$"
SINK_MODULE=""

cleanup() {
  [ -n "$SINK_MODULE" ] && pactl unload-module "$SINK_MODULE" 2>/dev/null
  rm -rf "$WORK"
}
trap cleanup EXIT INT TERM

# build_harness <tree> <out>: the harness, with the app it measures, from a
# source tree. The tree must open the app through internal/boot.
build_harness() {
  if [ ! -d "$1/internal/boot" ]; then
    echo "$1 has no internal/boot: it predates the in-process harness (aria.fm-i24e.8)" >&2
    echo "and cannot be measured by it. Pick a base at or after that commit." >&2
    return 1
  fi
  (cd "$1" && go build -o "$2" ./cmd/perf-harness)
}

echo "building the working tree's harness..."
build_harness . "$WORK/head-harness" || exit 2
HARNESS="$WORK/head-harness"

if [ -n "$BASE_REF" ]; then
  echo "building $BASE_REF's harness..."
  mkdir -p "$WORK/base-tree"
  git archive "$BASE_REF" | tar -x -C "$WORK/base-tree" || exit 2
  # The native library is staged, not tracked: let the base stage its own
  # pinned version.
  (cd "$WORK/base-tree" && scripts/fetch-librespot-ffi.sh linux >/dev/null) || exit 2
  build_harness "$WORK/base-tree" "$WORK/base-harness" || exit 2
fi

SINK_MODULE=$(pactl load-module module-null-sink "sink_name=$SINK" "sink_properties=device.description=aria.fm-perf-harness") || exit 2

HEAD_COMMIT="$(git rev-parse HEAD)"
git diff --quiet HEAD -- . ':!.beads' 2>/dev/null || HEAD_COMMIT="$HEAD_COMMIT-dirty"
STAMP=$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p artifacts

# sample <label> <harness> <n>: one fresh process, one sample file. A sample
# whose Play produced no sound (perf-harness exit 3) is a delivery failure,
# not a latency: every harness process registers the same Connect device id,
# and Spotify can deliver to the previous, exited one for a while. It is
# retried in a fresh process after a pause, at most twice, and every retry is
# reported with the results.
RETRIES="$WORK/retries"
: > "$RETRIES"
sample() {
  local attempt rc
  for attempt in 1 2 3; do
    sample_once "$@"; rc=$?
    [ "$rc" -eq 0 ] && return 0
    if [ "$rc" -ne 3 ] || [ "$attempt" -eq 3 ]; then
      echo "$1 sample $3 failed; log tail:" >&2; tail -20 "$WORK/$1-$3/harness.log" >&2; exit 1
    fi
    echo "$1 sample $3: no audio (attempt $attempt); retrying in a fresh process in 15s" | tee -a "$RETRIES"
    sleep 15
  done
}

sample_once() {
  local dir="$WORK/$1-$3"
  rm -rf "$dir"; mkdir -p "$dir/cache" "$dir/config" "$dir/data"
  echo "$1 sample $3/$SAMPLES"
  XDG_CACHE_HOME="$dir/cache" XDG_CONFIG_HOME="$dir/config" XDG_DATA_HOME="$dir/data" \
    PULSE_SINK="$SINK" PIPEWIRE_NODE="$SINK" \
    "$2" sample -query "$QUERY" -track "$TRACK" -monitor "$SINK.monitor" \
    -out "$dir/sample.json" > "$dir/harness.log" 2>&1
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
  for i in $(seq 1 "$SAMPLES"); do sample head "$WORK/head-harness" "$i"; done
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
    sample base "$WORK/base-harness" "$i"; sample head "$WORK/head-harness" "$i"
  else
    sample head "$WORK/head-harness" "$i"; sample base "$WORK/base-harness" "$i"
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
