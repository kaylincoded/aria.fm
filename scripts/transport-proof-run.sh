#!/usr/bin/env bash
# transport-proof-run.sh — one lock window that produces the whole C-1
# artifact: a screen recording, the websocket event log for the same window,
# and an independent capture of the PCM aria-server actually emitted while it
# was recorded (aria.fm-e45f).
#
# ALWAYS RUN IT UNDER THE LOCK:
#
#   scripts/live-lock.sh -- scripts/transport-proof-run.sh <outdir> [dwell-seconds]
#
# Exit 75 from live-lock.sh means the lock was not obtained. That is a retry,
# never a failed verification.
#
# The audio evidence comes from PipeWire, not an app metric: C-1 forbids "a
# test that passes when the audio pipeline is silent", and the app's idea of
# playing can diverge from the speaker's (docs/verification/aria.fm-a8t.md).
#
# Route: a null sink for this run only, aria-server's stream moved onto it,
# parec on its monitor. Not `pw-record --target=<node>`, which silently falls
# back to the default source (the microphone). scripts/audio-probe-selftest.sh
# proves the route with a known tone; the stream is moved back and the sink
# unloaded on every exit path.
set -euo pipefail

OUT="${1:?usage: transport-proof-run.sh <outdir> [dwell-seconds]}"
DWELL="${2:-8}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ORIGIN="http://127.0.0.1:34115"
PROBE_SINK="ariac1probe"
mkdir -p "$OUT"
say() { printf '[%s] %s\n' "$(date -Is)" "$*"; }

PROBE_MOD=""
ORIG_SINK=""
SINK_INPUT=""
PARECPID=""
APPPID=""

# Torn down by pattern, not pid: killing the `npm start` wrapper leaves
# Electron and the sidecar holding 34115.
stop_app() {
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
  [ -n "$PARECPID" ] && kill "$PARECPID" 2>/dev/null
  restore_audio
  [ -n "$APPPID" ] && kill "$APPPID" 2>/dev/null
  stop_app
  sleep 2
  stop_app
  set -e
}
trap cleanup EXIT

# 0. The instrument, before anything depends on it.
say "audio probe self-test"
bash "$ROOT/scripts/audio-probe-selftest.sh" > "$OUT/audio-selftest.log" 2>&1 \
  || { say "FATAL: audio probe self-test failed — see $OUT/audio-selftest.log"; exit 1; }
say "audio probe self-test PASS"

# 1. One instance only: a leftover instance from another worktree is a
#    different build of the code under test.
say "port 34115 before:"; ss -ltnp 2>/dev/null | grep 34115 || say "  free"
stop_app
for i in $(seq 1 30); do ss -ltn 2>/dev/null | grep -q ':34115 ' || break; sleep 1; done
ss -ltn 2>/dev/null | grep -q ':34115 ' && { say "FATAL: 34115 still held"; exit 1; }

# 2. This worktree's build, staged by the caller. Not `task dev`: rebuilding
#    inside the lock wastes a window others are queued on.
say "binary: $(ls -l "$ROOT/build/bin/aria-server" | awk '{print $5, $6, $7, $8}')  commit $(git -C "$ROOT" rev-parse --short HEAD)"
( cd "$ROOT/electron" && exec npm start ) > "$OUT/app.log" 2>&1 &
APPPID=$!
say "app started (npm pid $APPPID)"

for i in $(seq 1 90); do
  curl -sf -o /dev/null -X POST -H 'Content-Type: application/json' -d '[]' "$ORIGIN/api/GetVersion" && break
  sleep 1
done
curl -sf -o /dev/null -X POST -H 'Content-Type: application/json' -d '[]' "$ORIGIN/api/GetVersion" \
  || { say "FATAL: aria-server never answered on $ORIGIN"; exit 1; }
say "aria-server answering"

# 3. The audio route. aria-server's stream appears at session bring-up; wait
#    for it, since a late capture loses the baseline the pause is compared to.
for i in $(seq 1 90); do
  SINK_INPUT="$(pactl -f json list sink-inputs 2>/dev/null | python3 -c '
import json,sys
try: d=json.load(sys.stdin)
except Exception: sys.exit(0)
for si in d:
    if si.get("properties",{}).get("application.process.binary")=="aria-server":
        print(si["index"]); break
')"
  [ -n "$SINK_INPUT" ] && break
  sleep 1
done
[ -n "$SINK_INPUT" ] || { say "FATAL: aria-server has no audio stream; refusing to record a run with no audio channel"; exit 1; }
ORIG_SINK="$(pactl -f json list sink-inputs | python3 -c '
import json,sys
i=sys.argv[1]
for si in json.load(sys.stdin):
    if str(si["index"])==i: print(si["sink"]); break
' "$SINK_INPUT")"
say "aria-server sink-input $SINK_INPUT currently on sink $ORIG_SINK"

PROBE_MOD="$(pactl load-module module-null-sink sink_name=$PROBE_SINK sink_properties=device.description=$PROBE_SINK)"
pactl move-sink-input "$SINK_INPUT" "$PROBE_SINK"
say "moved sink-input $SINK_INPUT onto $PROBE_SINK (module $PROBE_MOD)"

parec --device="$PROBE_SINK.monitor" --format=s16le --rate=48000 --channels=2 \
  --file-format=wav "$OUT/audio.wav" > "$OUT/parec.log" 2>&1 &
PARECPID=$!
AUDIO_T0="$(date +%s%3N)"
sleep 1
kill -0 "$PARECPID" 2>/dev/null || { say "FATAL: parec died immediately"; cat "$OUT/parec.log"; exit 1; }
printf '{\n "sink": "%s",\n "sinkInput": %s,\n "originalSink": "%s",\n "audioStartedAtMs": %s,\n "rate": 48000,\n "channels": 2,\n "format": "s16le",\n "method": "null-sink monitor, validated by scripts/audio-probe-selftest.sh"\n}\n' \
  "$PROBE_SINK" "$SINK_INPUT" "$ORIG_SINK" "$AUDIO_T0" > "$OUT/audio.json"
say "recording PCM from $PROBE_SINK.monitor at $AUDIO_T0"

# 4. The run.
set +e
node "$ROOT/scripts/transport-observe.mjs" "$OUT" "--dwell=$DWELL" 2>&1 | tee "$OUT/observe.log"
RC=${PIPESTATUS[0]}
set -e
say "observer exit $RC"

# Did the stream stay on the probe sink? If librespot reopened the device it
# lands on the default sink, and the capture's silence is not a pause.
STILL="$(pactl -f json list sink-inputs | python3 -c '
import json,sys
i=sys.argv[1]
for si in json.load(sys.stdin):
    if str(si["index"])==i: print(si["sink"]); break
' "$SINK_INPUT")"
say "sink-input $SINK_INPUT is on sink ${STILL:-GONE} at end of run"
printf '{"sinkInputAtEnd": "%s"}\n' "${STILL:-GONE}" > "$OUT/audio-end.json"

kill "$PARECPID" 2>/dev/null || true
wait "$PARECPID" 2>/dev/null || true
PARECPID=""
restore_audio
say "audio: $(ffprobe -v error -show_entries format=duration -of default=nw=1:nk=1 "$OUT/audio.wav" 2>/dev/null || echo '?')s"

# 5. Per-100ms RMS, computed by ffmpeg from the wav. 100ms windows resolve a
#    pause and a volume step without smearing them into the music either side.
ffmpeg -v error -i "$OUT/audio.wav" \
  -af "asetnsamples=n=4800:p=0,astats=metadata=1:reset=1,ametadata=print:key=lavfi.astats.Overall.RMS_level:file=$OUT/rms.txt" \
  -f null - 2>"$OUT/ffmpeg.log"
say "rms windows: $(grep -c RMS_level "$OUT/rms.txt" 2>/dev/null || echo 0)"

exit "$RC"
