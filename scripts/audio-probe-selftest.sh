#!/usr/bin/env bash
# audio-probe-selftest.sh — prove the C-1 audio channel measures what it says
# it measures, before a run depends on it (aria.fm-e45f).
#
#   scripts/audio-probe-selftest.sh
#
# WHY THIS FILE EXISTS. Run 1 of the C-1 rig recorded 95 seconds of audio with
# `pw-record --target=<aria-server's stream node>` and produced a plausible
# waveform with loud and quiet stretches in it. It was the default source — a
# microphone. pw-record does not capture a Stream/Output/Audio node's output
# through --target; it silently falls back, and nothing in the run logged a
# word about it. The numbers were real, the instrument was pointed at the
# wrong thing, and the only reason it was caught is that the loud stretches
# did not line up with the steps that caused them.
#
# That is the same failure aria.fm-tebo's first harness had (an age-stamped
# reading it could not vouch for) and the same one C-1 itself is about (a
# check that passes for a reason other than the one claimed). So the
# instrument gets a test, and the test runs a KNOWN signal through the exact
# path a run uses: a null sink, an application stream moved onto it, and
# parec on that sink's monitor.
#
# PASS means a continuous 440 Hz tone comes back at a steady level, and that
# silence comes back as silence. FAIL means do not run the rig.
set -euo pipefail

TMP="$(mktemp -d)"
SINK="ariac1selftest"
MOD=""
cleanup() {
  set +e
  [ -n "$MOD" ] && pactl unload-module "$MOD" >/dev/null 2>&1
  rm -rf "$TMP"
  set -e
}
trap cleanup EXIT
say() { printf '[audio-probe-selftest] %s\n' "$*"; }

for bin in ffmpeg ffprobe pactl parec pw-play; do
  command -v "$bin" >/dev/null || { say "FAIL: $bin not on PATH"; exit 1; }
done

ffmpeg -v error -y -f lavfi -i "sine=frequency=440:duration=14:sample_rate=44100" \
  -ac 2 -c:a pcm_s16le "$TMP/tone.wav"

MOD="$(pactl load-module module-null-sink sink_name=$SINK sink_properties=device.description=$SINK)"
say "null sink loaded (module $MOD)"

# 1. NEGATIVE CONTROL. Nothing is playing into the sink, so the monitor must
#    read digital silence. An instrument that reports noise here is picking up
#    something that is not the stream under test — which is exactly the run-1
#    failure, and it would show up as a pause window that is never silent.
timeout 4 parec --device="$SINK.monitor" --format=s16le --rate=48000 --channels=2 \
  --file-format=wav "$TMP/silence.wav" >/dev/null 2>&1 || true
SIL="$(ffmpeg -v error -i "$TMP/silence.wav" -af astats=metadata=1:reset=0 -f null - 2>&1 \
  | true; ffmpeg -v error -i "$TMP/silence.wav" -filter_complex \
  "astats=metadata=1:reset=0,ametadata=print:key=lavfi.astats.Overall.RMS_level:file=-" \
  -f null - 2>/dev/null | tail -1 | sed 's/.*=//')"
say "idle monitor RMS: ${SIL:-none}"
case "$SIL" in
  -inf|-1[0-9][0-9].*|-9[0-9].*) : ;;
  *) say "FAIL: an idle null sink should read silence, got '${SIL:-none}'"; exit 1 ;;
esac

# 2. POSITIVE CONTROL. A known continuous tone must come back continuous. The
#    run-1 capture failed this shape test without anyone running it: it had
#    ~3s gaps of digital silence in the middle of stretches where the app was
#    demonstrably playing.
pw-play --target="$(pactl list short sinks | awk -v s="$SINK" '$2==s{print $1}')" "$TMP/tone.wav" &
TONE=$!
sleep 1
timeout 8 parec --device="$SINK.monitor" --format=s16le --rate=48000 --channels=2 \
  --file-format=wav "$TMP/tone-cap.wav" >/dev/null 2>&1 || true
kill "$TONE" 2>/dev/null || true
wait "$TONE" 2>/dev/null || true

ffmpeg -v error -i "$TMP/tone-cap.wav" -filter_complex \
  "asetnsamples=n=48000:p=0,astats=metadata=1:reset=1,ametadata=print:key=lavfi.astats.Overall.RMS_level:file=$TMP/rms.txt" \
  -f null - 2>/dev/null
mapfile -t LEVELS < <(sed -n 's/.*RMS_level=//p' "$TMP/rms.txt")
say "tone windows: ${LEVELS[*]}"
[ "${#LEVELS[@]}" -ge 5 ] || { say "FAIL: only ${#LEVELS[@]} one-second windows captured"; exit 1; }

python3 - "$TMP/rms.txt" <<'PY'
import sys, re
v = [l.split('=')[1].strip() for l in open(sys.argv[1]) if 'RMS_level' in l]
vals = [float(x) for x in v if x != '-inf']
if len(vals) != len(v):
    print("[audio-probe-selftest] FAIL: a continuous tone produced silent windows"); sys.exit(1)
if max(vals) - min(vals) > 3.0:
    print(f"[audio-probe-selftest] FAIL: tone level varied by {max(vals)-min(vals):.1f} dB across the capture"); sys.exit(1)
if max(vals) < -60:
    print(f"[audio-probe-selftest] FAIL: tone captured at {max(vals):.1f} dB — the monitor is not carrying it"); sys.exit(1)
print(f"[audio-probe-selftest] tone steady at {sum(vals)/len(vals):.2f} dB over {len(vals)} windows")
PY

say "PASS"
