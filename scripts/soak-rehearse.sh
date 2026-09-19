#!/usr/bin/env bash
# soak-rehearse.sh — run the whole soak rig end to end against a stub app and
# a tone generator, with no live lock, no Spotify account and no aria.fm
# (aria.fm-0fdd).
#
#   scripts/soak-rehearse.sh <outdir> [--mode green|red] [--minutes 5]
#
# WHY. The deliverable is sixty minutes of a shared instance that three agents
# queue on. Discovering at minute fifty-five that a path in soak-run.sh had
# never executed costs that hour twice — once to spend it and once to spend it
# again. So every path runs here first, against something that costs nothing.
#
# AND, MORE IMPORTANTLY: this is where the assertions are shown FAILING
# against the real harness rather than against a fixture.
# scripts/soak-analyze.test.mjs red-proves each check on synthetic data, which
# proves the arithmetic; it does not prove that the arithmetic is wired to the
# files the run actually writes. `--mode red` stops the tone in the middle of
# the body while the stub keeps reporting is_playing — aria.fm-2ve's exact
# shape, swallowed event and all — and the run has to notice it live, screenshot
# it, and come out of soak-verify.mjs as a FAIL. A soak harness that has never
# produced a FAIL is a harness whose clean result means nothing.
#
# WHAT IS FAKE HERE AND WHAT IS NOT. The app is fake. The route, the
# recorders, the analyser, the driver, the screenshotting, the phase handling
# and the verdict are the real ones — the same files, invoked the same way.
# The stub plays the role the 440 Hz tone plays in
# scripts/audio-probe-selftest.sh: a known signal, so that a wrong answer is
# recognisable as wrong.
set -euo pipefail

OUT="${1:?usage: soak-rehearse.sh <outdir> [--mode green|red] [--minutes N]}"
shift
MODE="green"
MINUTES="5"
# When the injected fault starts, in seconds from this script's launch, and
# how long it lasts. The body does not begin until roughly 50s in (the audio
# self-test, the app handshake, the opening negative control), so a fault
# before that lands in the warm-up and proves nothing.
FAULT_AT="180"
FAULT_FOR="50"
while [ $# -gt 0 ]; do
  case "$1" in
    --mode) MODE="$2"; shift 2 ;;
    --minutes) MINUTES="$2"; shift 2 ;;
    --fault-at) FAULT_AT="$2"; shift 2 ;;
    --fault-for) FAULT_FOR="$2"; shift 2 ;;
    *) echo "soak-rehearse: unknown arg $1" >&2; exit 2 ;;
  esac
done

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
mkdir -p "$OUT"; OUT="$(cd "$OUT" && pwd)"
PORT="${STUB_PORT:-34211}"
FAKE_SINK="ariasoakfakeout"
PROBE_SINK="ariasoakrehearse"
say() { printf '[rehearse] %s\n' "$*"; }

FAKE_MOD=""; TONEPID=""; FFPID=""; STUBPID=""; REDPID=""
cleanup() {
  set +e
  [ -n "$REDPID" ] && kill "$REDPID" 2>/dev/null
  [ -n "$TONEPID" ] && { kill -CONT "$TONEPID" 2>/dev/null; kill "$TONEPID" 2>/dev/null; }
  [ -n "$FFPID" ] && kill "$FFPID" 2>/dev/null
  [ -n "$STUBPID" ] && kill "$STUBPID" 2>/dev/null
  [ -n "$FAKE_MOD" ] && pactl unload-module "$FAKE_MOD" >/dev/null 2>&1
  set -e
}
trap cleanup EXIT

# The tone plays into a null sink of its own, never the default one: a
# rehearsal must not put a 440 Hz sine through the user's speakers for five
# minutes. soak-run.sh then moves that stream onto ITS probe sink, which is
# the same move it will make on aria-server.
FAKE_MOD="$(pactl load-module module-null-sink sink_name=$FAKE_SINK sink_properties=device.description=$FAKE_SINK)"
say "fake output sink loaded (module $FAKE_MOD)"

# A sine forever, rather than a long file: an hour of s16le on disk to
# rehearse against would be its own disk problem.
ffmpeg -v error -f lavfi -i "sine=frequency=440:sample_rate=48000" -ac 2 -f s16le - 2>/dev/null \
  | paplay --raw --format=s16le --rate=48000 --channels=2 --device="$FAKE_SINK" &
sleep 2
# Two different names for one process, and they are not interchangeable: the
# executable is `paplay`, which is what pgrep matches, but it reports itself
# to PulseAudio as `pacat`, which is what lands in application.process.binary
# and therefore what soak-run.sh matches on. Getting this backwards fails
# with "tone generator did not start" while the tone is audibly running.
TONEPID="$(pgrep -n -x paplay || true)"
FFPID="$(pgrep -n -f 'sine=frequency=440:sample_rate=48000' || true)"
[ -n "$TONEPID" ] || { say "FATAL: tone generator did not start"; exit 1; }
say "tone running (pacat pid $TONEPID, ffmpeg pid $FFPID)"

TONE_PID="$TONEPID" STUB_PORT="$PORT" node "$ROOT/scripts/soak-rehearse-stub.mjs" > "$OUT/stub.log" 2>&1 &
STUBPID=$!
sleep 1
curl -sf -o /dev/null "http://127.0.0.1:$PORT/" || { say "FATAL: stub did not come up"; cat "$OUT/stub.log"; exit 1; }
say "stub up on 127.0.0.1:$PORT (pid $STUBPID)"

if [ "$MODE" = "red" ]; then
  # THE INJECTED FAULT. The tone stops; the stub is not told and keeps
  # reporting is_playing with an advancing progress_ms. That is aria.fm-2ve as
  # described: audio gone, backend and UI both still claiming playback, and no
  # player:stopped anywhere. The harness has to find it from channel 3 alone.
  (
    sleep "$FAULT_AT"
    kill -STOP "$TONEPID" 2>/dev/null && echo "[rehearse] FAULT INJECTED at $(date -Is): tone stopped, stub still says is_playing"
    sleep "$FAULT_FOR"
    kill -CONT "$TONEPID" 2>/dev/null && echo "[rehearse] fault lifted at $(date -Is): tone resumed"
  ) &
  REDPID=$!
  say "red mode: the tone will stop ${FAULT_AT}s from now for ${FAULT_FOR}s"
fi

say "handing off to the real soak-run.sh"
set +e
bash "$ROOT/scripts/soak-run.sh" "$OUT" "$MINUTES" \
  --origin "http://127.0.0.1:$PORT" --no-app --stream-binary pacat --sink "$PROBE_SINK" --min-free-mb 300
RC=$?
set -e
say "soak-run exit $RC"

say "verifying"
set +e
# The body is MINUTES long, so asserted playback is MINUTES minus the seconds
# at each edge that no fresh frame vouches for. Requiring the full nominal
# figure would make C1 fail for arithmetic reasons in every rehearsal and
# teach nobody anything.
REQ="$(awk "BEGIN{printf \"%.2f\", $MINUTES*0.85}")"
SOAK_REQUIRED_MINUTES="$REQ" node "$ROOT/scripts/soak-verify.mjs" "$OUT" | tee "$OUT/verify.txt"
VRC=${PIPESTATUS[0]}
set -e
say "soak-verify exit $VRC (0 = pass/inconclusive, 1 = FAIL)"

# The rehearsal's own assertion. Green must not fail and red must not pass;
# either way round is a harness that cannot tell the two apart, which is the
# only thing this script exists to rule out.
if [ "$MODE" = "green" ]; then
  [ "$VRC" -eq 0 ] || { say "REHEARSAL FAILED: a clean run came out as FAIL"; exit 1; }
  grep -q "VERDICT: PASS" "$OUT/verify.txt" || { say "REHEARSAL FAILED: a clean run did not come out PASS"; exit 1; }
  say "GREEN rehearsal OK — a clean run reads as clean"
else
  [ "$VRC" -eq 1 ] || { say "REHEARSAL FAILED: an injected silent stop came out as $VRC, not a FAIL"; exit 1; }
  grep -q "the swallow, observed" "$OUT/verify.txt" || { say "REHEARSAL FAILED: the swallowed stop was not named as such"; exit 1; }
  [ -s "$OUT/incidents.jsonl" ] || { say "REHEARSAL FAILED: the stop was not detected live, only in post"; exit 1; }
  ls "$OUT"/frames/*incident* >/dev/null 2>&1 || { say "REHEARSAL FAILED: no screenshot was taken at the incident"; exit 1; }
  say "RED rehearsal OK — an injected silent stop is detected live, screenshotted, and fails the verdict"
fi
