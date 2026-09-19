#!/usr/bin/env bash
# soak-run.sh — one lock window that produces a playback soak artifact:
# an hour of continuous playback with the websocket frame log, the DOM
# sample stream, periodic stills, and an independent PCM capture of what
# aria-server actually emitted, running throughout (aria.fm-0fdd).
#
# ALWAYS RUN IT UNDER THE LOCK:
#
#   scripts/live-lock.sh --timeout 5400 -- scripts/soak-run.sh <outdir> [minutes]
#
# Exit 75 from live-lock.sh means the lock was not obtained. That is a retry,
# never a failed verification.
#
# WHAT THIS ADDS TO scripts/transport-proof-run.sh, WHICH IT IS OTHERWISE A
# SIBLING OF. Three things, each because an hour is not two minutes:
#
#   1. TWO RECORDERS ON THE SAME MONITOR. One writes audio.wav, exactly as the
#      C-1 rig does, and is reduced afterwards by the same ffmpeg pipeline —
#      that is the authoritative channel and the artifact. The other streams
#      raw PCM into scripts/soak-rms.mjs, which prints a dB figure per 100 ms
#      as it goes. The second exists because a tripwire that only fires after
#      the run is not a tripwire: the screenshot and the log tail that make an
#      incident diagnosable have to be taken while it is happening. They are
#      independently built, so soak-verify.mjs can cross-check them, and an
#      instrument that agrees with a differently-built instrument is much
#      harder to be wrong about than one that agrees with itself.
#   2. A DISK CHECK BEFORE, NOT A SURPRISE AFTER. An hour of s16le 48 kHz
#      stereo is about 700 MB. Finding that out at minute fifty is finding it
#      out twice.
#   3. THE APP IS NOT REBUILT INSIDE THE LOCK. Same rule as the C-1 rig, and
#      it matters more here: the window is thirty times longer and other
#      agents are queued behind it.
#
# WHY IT CAN ALSO DRIVE A REHEARSAL. --no-app and --stream-binary let the
# whole script run against a stub server and a tone generator, with no lock,
# no Spotify account and no real app (scripts/soak-rehearse.sh). Sixty minutes
# of the shared instance is too expensive to spend discovering that a path in
# this file was never executed, so the rehearsal executes them all.
set -euo pipefail

# RUN FROM A SNAPSHOT OF ITSELF, ALWAYS.
#
# bash reads a script incrementally, by byte offset, while it executes it. Edit
# the file mid-run and the next read lands in the middle of a different line:
# the red rehearsal of this rig died at "line 213: syntax error near unexpected
# token `('" the instant the observer finished, because a one-line edit
# upstream had shifted every offset after it. Everything before that point had
# already succeeded; the post-run steps — stopping the recorders, resolving the
# sink, reducing the wav to rms.txt — simply never ran, and the artifact came
# out with its authoritative audio channel missing.
#
# That is a five-minute rehearsal losing its tail. The same accident during a
# sixty-minute run under a lock three agents queue on costs the hour twice. So
# the first thing this script does is copy itself somewhere nobody is editing
# and hand over to that copy. ROOT is passed across, because the copy's $0 is
# in /tmp and would otherwise resolve the repo to the wrong place.
#
# The node programs do not need this: node reads a module once, in full, at
# import.
if [ -z "${SOAK_SNAPSHOT:-}" ]; then
  _snap="$(mktemp -t soak-run.XXXXXXXX.sh)"
  cat "$0" > "$_snap"
  SOAK_SNAPSHOT="$_snap" SOAK_ROOT="$(cd "$(dirname "$0")/.." && pwd)" exec bash "$_snap" "$@"
fi

OUT=""
MINUTES="62"
ORIGIN="http://127.0.0.1:34115"
STREAM_BINARY="aria-server"
PROBE_SINK="ariasoakprobe"
START_APP=1
MIN_FREE_MB=3000

while [ $# -gt 0 ]; do
  case "$1" in
    --origin) ORIGIN="$2"; shift 2 ;;
    --stream-binary) STREAM_BINARY="$2"; shift 2 ;;
    --sink) PROBE_SINK="$2"; shift 2 ;;
    --no-app) START_APP=0; shift ;;
    --min-free-mb) MIN_FREE_MB="$2"; shift 2 ;;
    -*) echo "soak-run: unknown flag $1" >&2; exit 2 ;;
    *) if [ -z "$OUT" ]; then OUT="$1"; else MINUTES="$1"; fi; shift ;;
  esac
done
[ -n "$OUT" ] || { echo "usage: soak-run.sh <outdir> [minutes] [--origin URL] [--no-app] [--stream-binary NAME] [--sink NAME]" >&2; exit 2; }

ROOT="${SOAK_ROOT:-$(cd "$(dirname "$0")/.." && pwd)}"
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"
say() { printf '[%s] %s\n' "$(date -Is)" "$*" | tee -a "$OUT/soak-run.log"; }

PROBE_MOD=""
ORIG_SINK=""
SINK_INPUT=""
WAVPID=""
RAWPID=""
RMSPID=""
FIFO=""
APPPID=""

stop_app() {
  [ "$START_APP" = 1 ] || return 0
  pkill -f 'electron/node_modules/electron/dist/electron \.' 2>/dev/null || true
  pkill -x aria-server 2>/dev/null || true
}
restore_audio() {
  if [ -n "$SINK_INPUT" ] && [ -n "$ORIG_SINK" ]; then
    pactl move-sink-input "$SINK_INPUT" "$ORIG_SINK" >/dev/null 2>&1 || true
  fi
  [ -n "$PROBE_MOD" ] && pactl unload-module "$PROBE_MOD" >/dev/null 2>&1 || true
  PROBE_MOD=""
}
cleanup() {
  set +e
  [ -n "$WAVPID" ] && kill "$WAVPID" 2>/dev/null
  [ -n "$RAWPID" ] && kill "$RAWPID" 2>/dev/null
  [ -n "$RMSPID" ] && kill "$RMSPID" 2>/dev/null
  [ -n "$FIFO" ] && rm -f "$FIFO"
  [ -n "${SOAK_SNAPSHOT:-}" ] && rm -f "$SOAK_SNAPSHOT"
  restore_audio
  [ -n "$APPPID" ] && kill "$APPPID" 2>/dev/null
  stop_app
  sleep 2
  stop_app
  set -e
}
trap cleanup EXIT

# 0. Room on disk, before an hour of recording discovers there is not.
FREE_MB="$(df -Pm "$OUT" | awk 'NR==2{print $4}')"
say "free space at $OUT: ${FREE_MB} MB (need >= ${MIN_FREE_MB})"
[ "$FREE_MB" -ge "$MIN_FREE_MB" ] || { say "FATAL: not enough disk for a ${MINUTES}-minute capture"; exit 1; }

# 1. The instrument, before anything depends on it. Same gate as the C-1 rig:
#    a null sink, a known tone through it, and a refusal to proceed if the
#    route does not come back what it was given.
say "audio probe self-test"
bash "$ROOT/scripts/audio-probe-selftest.sh" > "$OUT/audio-selftest.log" 2>&1 \
  || { say "FATAL: audio probe self-test failed — see $OUT/audio-selftest.log"; exit 1; }
say "audio probe self-test PASS"

# 2. One instance only.
if [ "$START_APP" = 1 ]; then
  say "port 34115 before:"; ss -ltnp 2>/dev/null | grep 34115 || say "  free"
  stop_app
  for i in $(seq 1 30); do ss -ltn 2>/dev/null | grep -q ':34115 ' || break; sleep 1; done
  ss -ltn 2>/dev/null | grep -q ':34115 ' && { say "FATAL: 34115 still held"; exit 1; }

  say "binary: $(ls -l "$ROOT/build/bin/aria-server" | awk '{print $5, $6, $7, $8}')  commit $(git -C "$ROOT" rev-parse --short HEAD)"
  ( cd "$ROOT/electron" && exec npm start ) > "$OUT/app.log" 2>&1 &
  APPPID=$!
  say "app started (npm pid $APPPID)"
else
  say "--no-app: not starting or stopping anything; expecting a server already on $ORIGIN"
  : > "$OUT/app.log"
fi

# Either probe counts. aria-server answers POST /api/GetVersion (the probe
# the C-1 rig uses) and also serves the bundle at /; the rehearsal stub only
# does the latter. Accepting both keeps one readiness check for both callers
# rather than two that can drift apart.
ready() {
  curl -sf -o /dev/null -X POST -H 'Content-Type: application/json' -d '[]' "$ORIGIN/api/GetVersion" && return 0
  curl -sf -o /dev/null "$ORIGIN/" && return 0
  return 1
}
for i in $(seq 1 90); do ready && break; sleep 1; done
ready || { say "FATAL: nothing answering on $ORIGIN"; exit 1; }
say "server answering on $ORIGIN"

# 3. The audio route: a null sink that exists only for this run, the stream
#    under test moved onto it, and recorders on that sink's monitor. NOT
#    `pw-record --target=<node>`, which falls back to the default source
#    without saying so and gave the C-1 rig's run 1 ninety-five seconds of
#    microphone (scripts/audio-probe-selftest.sh is the standing guard).
for i in $(seq 1 120); do
  SINK_INPUT="$(pactl -f json list sink-inputs 2>/dev/null | python3 -c '
import json,sys
want=sys.argv[1]
try: d=json.load(sys.stdin)
except Exception: sys.exit(0)
for si in d:
    if si.get("properties",{}).get("application.process.binary")==want:
        print(si["index"]); break
' "$STREAM_BINARY")"
  [ -n "$SINK_INPUT" ] && break
  sleep 1
done
[ -n "$SINK_INPUT" ] || { say "FATAL: $STREAM_BINARY has no audio stream; refusing to record a run with no audio channel"; exit 1; }
ORIG_SINK="$(pactl -f json list sink-inputs | python3 -c '
import json,sys
i=sys.argv[1]
for si in json.load(sys.stdin):
    if str(si["index"])==i: print(si["sink"]); break
' "$SINK_INPUT")"
say "$STREAM_BINARY sink-input $SINK_INPUT currently on sink $ORIG_SINK"

PROBE_MOD="$(pactl load-module module-null-sink sink_name=$PROBE_SINK sink_properties=device.description=$PROBE_SINK)"
pactl move-sink-input "$SINK_INPUT" "$PROBE_SINK"
say "moved sink-input $SINK_INPUT onto $PROBE_SINK (module $PROBE_MOD)"

AUDIO_T0="$(date +%s%3N)"
parec --device="$PROBE_SINK.monitor" --format=s16le --rate=48000 --channels=2 \
  --file-format=wav "$OUT/audio.wav" > "$OUT/parec-wav.log" 2>&1 &
WAVPID=$!

# The live tripwire. Its own parec, so a failure in one recorder cannot take
# the other with it, and so the two are genuinely independent readings of the
# same monitor rather than two views of one buffer.
#
# THROUGH A FIFO, NOT A PIPELINE, for two reasons that both cost a rehearsal
# to find. A backgrounded `( a | b ) &` yields only the subshell's pid, so
# the trap kills the subshell and leaves parec and node running — they
# outlived the first rehearsal by two minutes and kept recording. And
# --latency-msec matters: parec's default buffering meant the first bytes
# reached the analyser seconds after it started, so a tripwire meant to fire
# within three seconds was structurally late.
FIFO="$OUT/raw.fifo"
rm -f "$FIFO"; mkfifo "$FIFO"
node "$ROOT/scripts/soak-rms.mjs" "--t0=$AUDIO_T0" < "$FIFO" > "$OUT/rms-live.jsonl" &
RMSPID=$!
parec --device="$PROBE_SINK.monitor" --format=s16le --rate=48000 --channels=2 --raw \
  --latency-msec=200 > "$FIFO" 2> "$OUT/parec-raw.log" &
RAWPID=$!

sleep 2
kill -0 "$WAVPID" 2>/dev/null || { say "FATAL: the wav recorder died immediately"; cat "$OUT/parec-wav.log"; exit 1; }
kill -0 "$RAWPID" 2>/dev/null || { say "FATAL: the live PCM recorder died immediately"; cat "$OUT/parec-raw.log"; exit 1; }
kill -0 "$RMSPID" 2>/dev/null || { say "FATAL: the live RMS analyser died immediately"; exit 1; }
# Wait for the stream to actually carry something rather than assume it does.
# "The process is alive" is the check that lets a recorder which never
# produces a byte pass for a working one.
for i in $(seq 1 20); do [ -s "$OUT/rms-live.jsonl" ] && break; sleep 1; done
[ -s "$OUT/rms-live.jsonl" ] || { say "FATAL: the live RMS stream produced nothing in 20s"; cat "$OUT/parec-raw.log"; exit 1; }
say "live RMS flowing after $(wc -l < "$OUT/rms-live.jsonl") window(s)"
printf '{\n "sink": "%s",\n "sinkInput": %s,\n "originalSink": "%s",\n "streamBinary": "%s",\n "audioStartedAtMs": %s,\n "rate": 48000,\n "channels": 2,\n "format": "s16le",\n "method": "null-sink monitor, two independent recorders, route validated by scripts/audio-probe-selftest.sh"\n}\n' \
  "$PROBE_SINK" "$SINK_INPUT" "$ORIG_SINK" "$STREAM_BINARY" "$AUDIO_T0" > "$OUT/audio.json"
say "recording PCM from $PROBE_SINK.monitor at $AUDIO_T0 (wav pid $WAVPID, live pid $RAWPID)"

# 4. The soak.
set +e
node "$ROOT/scripts/soak-observe.mjs" "$OUT" "--minutes=$MINUTES" "--origin=$ORIGIN" "--rms=$OUT/rms-live.jsonl" 2>&1 | tee "$OUT/observe.log"
RC=${PIPESTATUS[0]}
set -e
say "observer exit $RC"

# Did the stream stay on the probe sink for the whole run? If it was reopened
# it would have landed back on the default sink and the capture would read
# silence for a reason that has nothing to do with playback. Say so rather
# than let an hour of it be read as the bug.
# pactl reports a sink-input's sink as an INDEX, not a name, so this has to
# resolve the probe sink's index to compare like with like. Comparing the
# index against "$PROBE_SINK" warned that the stream had wandered off on
# every single clean run, which is the kind of warning that gets ignored and
# then misses the one time it is true.
PROBE_IDX="$(pactl list short sinks | awk -v s="$PROBE_SINK" '$2==s{print $1}')"
STILL="$(pactl -f json list sink-inputs | python3 -c '
import json,sys
i=sys.argv[1]
for si in json.load(sys.stdin):
    if str(si["index"])==i: print(si["sink"]); break
' "$SINK_INPUT")"
say "sink-input $SINK_INPUT is on sink ${STILL:-GONE} at end of run (probe sink $PROBE_SINK is index ${PROBE_IDX:-?})"
printf '{"sinkInputAtEnd": "%s", "expected": "%s", "probeSink": "%s"}\n' "${STILL:-GONE}" "${PROBE_IDX:-?}" "$PROBE_SINK" > "$OUT/audio-end.json"

kill "$WAVPID" 2>/dev/null || true; wait "$WAVPID" 2>/dev/null || true; WAVPID=""
kill "$RAWPID" 2>/dev/null || true; wait "$RAWPID" 2>/dev/null || true; RAWPID=""
kill "$RMSPID" 2>/dev/null || true; wait "$RMSPID" 2>/dev/null || true; RMSPID=""
rm -f "$FIFO"; FIFO=""
restore_audio
say "audio: $(ffprobe -v error -show_entries format=duration -of default=nw=1:nk=1 "$OUT/audio.wav" 2>/dev/null || echo '?')s  $(du -h "$OUT/audio.wav" 2>/dev/null | cut -f1)"

# 5. The authoritative per-100ms RMS, computed from the finished wav by the
#    same ffmpeg pipeline the C-1 artifact used.
ffmpeg -v error -i "$OUT/audio.wav" \
  -af "asetnsamples=n=4800:p=0,astats=metadata=1:reset=1,ametadata=print:key=lavfi.astats.Overall.RMS_level:file=$OUT/rms.txt" \
  -f null - 2>"$OUT/ffmpeg.log"
say "rms windows: $(grep -c RMS_level "$OUT/rms.txt" 2>/dev/null || echo 0)  live windows: $(wc -l < "$OUT/rms-live.jsonl")"

exit "$RC"
