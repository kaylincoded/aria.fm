#!/usr/bin/env bash
# live-proof-run.sh — the native app's live proof rigs, recorded and decided
# (aria.fm-i24e.12). One script, six rigs:
#
#   outage     a network cut mid-playback: the unreachable strip within ~15s
#              of the cut, cleared when the network returns, the readout
#              withheld meanwhile (aria.fm-a8t, -o8dt, -tebo)
#   soak       an hour of playback left alone, judged on three channels, with
#              a silence control at each end (aria.fm-0fdd, for -2ve)
#   transport  contract C-1: each control you click reaches the player and the
#              bar, and the audio follows (aria.fm-e45f)
#   cachecap   Preferences ▸ Cache ▸ Apply really changes the cap (aria.fm-80l)
#   lyrics     the backend returns lyrics for a real track and the view renders
#              them (aria.fm-ota, aria.fm-b1h)
#   playshape  every shape of play the app sends starts the track it should on
#              the real player: album, album+offset, playlist+offset, artist,
#              list, list+offset, lone track, Liked Songs+offset, station,
#              radio, autoplay, resume (aria.fm-9soz; a release gate,
#              docs/RELEASING.md step 0). No one at the keyboard: its driver,
#              cmd/play-shape, opens the app without its window and sends each
#              shape through the App method a click calls.
#
# A RUN (always under the lock; the account, the device and the profile are
# shared by every checkout):
#
#   scripts/live-lock.sh -- scripts/live-proof-run.sh outage [--secs 60] [--mode all|ap]
#              (all, the default, cuts the session and the Web API: the app
#              reads reachability off its Web API polls, so an ap-only cut,
#              which leaves the Web API reachable, is not an outage it
#              reports, and the verdict's "reported unreachable" cannot pass)
#   scripts/live-lock.sh --timeout 5400 -- scripts/live-proof-run.sh soak [--minutes 62]
#   scripts/live-lock.sh -- scripts/live-proof-run.sh transport [--dwell 8]
#   scripts/live-lock.sh -- scripts/live-proof-run.sh cachecap [--target-gib 23]
#   scripts/live-lock.sh -- scripts/live-proof-run.sh lyrics
#   scripts/live-lock.sh -- scripts/live-proof-run.sh playshape [--within 15]
#
# It starts build/bin/aria-fm with $ARIA_RIG_LOG set (the app's rig log:
# events, the calls the window makes, and what each frame drew), waits for
# a signed-in session, asks you to do what the rig needs — and waits until
# the rig log shows you did it — and stops the app. Then it decides the run
# with `live-proof <rig> DIR`. Everything lands in --out DIR (default
# ~/aria-live-proof/<rig>-<time>): run.json, rig.jsonl, app.log, and for the
# audio rigs audio.wav, rms.txt and rms-live.jsonl.
#
# BEFORE THE FIRST REAL RUN, rehearse it, which touches nothing:
#
#   scripts/live-proof-run.sh <rig> --dry-run       # checks the tools, prints
#                                                   # the steps, decides the
#                                                   # bundled recording
#   scripts/live-proof-run.sh <rig> --replay DIR    # decides a recorded run again
#
# Needs: build/bin/aria-fm (scripts/fetch-librespot-ffi.sh linux && go build
# -o build/bin/aria-fm ./cmd/aria.fm), build/bin/live-proof (built here if
# missing), jq, flock, busctl (the volume steps go over MPRIS); for soak and
# transport pactl, parec, ffmpeg and scripts/audio-probe-selftest.sh's tools;
# for outage the aria-netcut sudoers rule (scripts/netcut.sudoers).
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT" || exit 1

RIG="${1:-}"
case "$RIG" in
  outage|soak|transport|cachecap|lyrics|playshape) shift ;;
  -h|--help|help) sed -n '2,55p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
  *) echo "live-proof-run: the first argument is the rig: outage, soak, transport, cachecap, lyrics or playshape" >&2; exit 2 ;;
esac

OUT=""
MODE_RUN="live"
REPLAY=""
SECS=60; CUT_MODE=all; RESTORE_ON_DROP=""; TAIL=45
MINUTES=62
DWELL=8
TARGET_GIB=23
TITLE="bohemian rhapsody"; OPENING="is this the real life"
WITHIN=15
while [ $# -gt 0 ]; do
  case "$1" in
    --out) OUT="$2"; shift 2 ;;
    --dry-run) MODE_RUN="dry"; shift ;;
    --replay) MODE_RUN="replay"; REPLAY="$2"; shift 2 ;;
    --secs) SECS="$2"; shift 2 ;;
    --mode) CUT_MODE="$2"; shift 2 ;;
    --restore-on-drop) RESTORE_ON_DROP="$2"; shift 2 ;;
    --tail) TAIL="$2"; shift 2 ;;
    --minutes) MINUTES="$2"; shift 2 ;;
    --dwell) DWELL="$2"; shift 2 ;;
    --target-gib) TARGET_GIB="$2"; shift 2 ;;
    --title) TITLE="$2"; shift 2 ;;
    --opening) OPENING="$2"; shift 2 ;;
    --within) WITHIN="$2"; shift 2 ;;
    *) echo "live-proof-run: unexpected argument '$1'" >&2; exit 2 ;;
  esac
done

say()  { printf '\n\033[1m== %s\033[0m\n' "$*"; }
note() { printf '   %s\n' "$*"; }
die()  { printf '\nlive-proof-run: %s\n' "$*" >&2; exit 2; }
now()  { date +%s%3N; }

BIN="$ROOT/build/bin/live-proof"
if [ ! -x "$BIN" ]; then
  go build -o "$BIN" ./cmd/live-proof || die "could not build $BIN"
fi

# The steps each rig asks of the person at the keyboard, printed by --dry-run
# and at the start of a run.
plan() {
  case "$RIG" in
    outage) cat <<EOF
  1. The app starts; the rig waits for a signed-in session.
  2. Playback starts over MPRIS (or you press Play when asked).
  3. The rig blackholes the app's traffic for ${SECS}s (aria-netcut, mode ${CUT_MODE})${RESTORE_ON_DROP:+, lifted ${RESTORE_ON_DROP}s after the session drops}.
  4. Watch the strip. Touch nothing. The rig watches ${TAIL}s past the outage.
EOF
    ;;
    soak) cat <<EOF
  1. The app starts; you start something long playing (a big playlist or
     Liked Songs with shuffle on). The rig waits until it plays.
  2. The opening silence control: volume 0 for 8s over MPRIS, then back.
  3. ${MINUTES} minutes with NO commands: don't touch the app.
  4. The closing silence control, and your volume put back.
EOF
    ;;
    transport) cat <<EOF
  1. The app starts; you start a track playing.
  2. You click, when asked, in the now-playing bar: Pause, Play, Next,
     Previous, Previous again at once, and once along the seek line.
     The rig waits for each click to reach the backend, then ${DWELL}s.
  3. The volume ladder (20/100 over MPRIS) and the silence control (0).
  Record the screen yourself if this run is C-1's artifact: the contract
  wants the recording reviewed beside the rig log.
EOF
    ;;
    cachecap) cat <<EOF
  1. The app starts; the rig copies settings.json.
  2. You open Preferences ▸ Cache and drag the cap to ${TARGET_GIB} GiB, and
     do NOT press Apply. The rig copies settings.json again.
  3. You press Apply. The rig waits for the restart and copies it once more.
EOF
    ;;
    playshape) cat <<EOF
  1. cmd/play-shape opens aria.fm without its window (internal/boot) and
     waits for a signed-in, connected session. Nothing is asked of you.
  2. It turns shuffle off and sends each shape through the app's own play
     call, giving the player ${WITHIN}s to start the expected track:
     album, album+offset, playlist+offset, artist, artist+offset (a
     question only), list, list+offset, lone, library+offset, station,
     radio, autoplay, resume. About three minutes of music on the account.
  3. The material is the account's own: first saved album, first owned
     playlist, first followed artist, first liked songs. The plays are
     not written to the listening history.
EOF
    ;;
    lyrics) cat <<EOF
  1. The app starts.
  2. You search for "${TITLE}", play it, let it run about 12s, and click
     the lyrics button (the microphone) in the bar.
  3. The rig waits for the lyrics view to draw, and checks its opening
     line against "${OPENING}".
EOF
    ;;
  esac
}

# ------------------------------------------------------------- replay/dry ---
if [ "$MODE_RUN" = replay ]; then
  [ -d "$REPLAY" ] || die "--replay: no directory $REPLAY"
  exec "$BIN" "$RIG" "$REPLAY"
fi

if [ "$MODE_RUN" = dry ]; then
  say "$RIG — dry run: nothing is started, cut, recorded or moved"
  plan
  say "tools"
  need=(jq flock busctl)
  case "$RIG" in
    soak|transport) need+=(pactl parec ffmpeg ffprobe pw-play python3) ;;
    outage) need+=(sudo) ;;
  esac
  missing=0
  for t in "${need[@]}"; do
    if command -v "$t" >/dev/null; then note "ok       $t"; else note "MISSING  $t"; missing=1; fi
  done
  if [ "$RIG" = playshape ]; then
    [ -x "$ROOT/build/bin/play-shape" ] && note "ok       build/bin/play-shape" || note "(build/bin/play-shape is built at the start of a real run)"
  else
    [ -x "$ROOT/build/bin/aria-fm" ] && note "ok       build/bin/aria-fm" || note "MISSING  build/bin/aria-fm (scripts/fetch-librespot-ffi.sh linux && go build -o build/bin/aria-fm ./cmd/aria.fm)"
  fi
  if [ "$RIG" = outage ]; then
    [ -x /usr/local/sbin/aria-netcut ] && note "ok       /usr/local/sbin/aria-netcut" || note "MISSING  /usr/local/sbin/aria-netcut (install scripts/netcut.sudoers as it says)"
  fi
  [ "$missing" = 0 ] || note "(a missing tool fails the real run before it starts anything)"
  say "deciding the bundled recording, scripts/testdata/live-proof/$RIG-pass"
  scratch="$(mktemp -d)"
  trap 'rm -rf "$scratch"' EXIT
  cp -r "$ROOT/scripts/testdata/live-proof/$RIG-pass/." "$scratch/"
  "$BIN" "$RIG" "$scratch"
  exit $?
fi

# ------------------------------------------------------------------ guards ---
# The parent must hold the live lock: if flock can take it now, nobody does,
# and a second live run on the same account makes this one's result untrue.
LOCK="${ARIA_LIVE_LOCK:-/tmp/aria-fm-live-verify.lock}"
touch "$LOCK" 2>/dev/null
if flock -n "$LOCK" true 2>/dev/null; then
  die "the live lock is NOT held — run me under scripts/live-lock.sh --"
fi

APP="$ROOT/build/bin/aria-fm"
APPLOG="${XDG_CONFIG_HOME:-$HOME/.config}/aria.fm/logs/aria.log"
SETTINGS="${XDG_CONFIG_HOME:-$HOME/.config}/aria.fm/settings.json"
if [ "$RIG" != playshape ]; then
  [ -x "$APP" ] || die "no $APP (build it: scripts/fetch-librespot-ffi.sh linux && go build -o build/bin/aria-fm ./cmd/aria.fm)"
  for t in jq busctl; do command -v "$t" >/dev/null || die "$t is required"; done
  [ -t 0 ] || [ -r /dev/tty ] || die "a run asks you to do things: it needs a terminal"
else
  command -v jq >/dev/null || die "jq is required"
fi

# A running copy holds the single-instance lock: the app this rig starts would
# hand over to it and exit, and the run would record nothing.
running=$(pgrep -f '(^|/)(aria-fm|aria\.fm[^ ]*\.AppImage)( |$)' | tr '\n' ' ')
[ -z "$running" ] || die "aria.fm is already running (pid $running); quit it first"

[ -n "$OUT" ] || OUT="$HOME/aria-live-proof/$RIG-$(date +'%Y-%m-%d_%H-%M-%S')"
mkdir -p "$OUT" || die "cannot make $OUT"
OUT="$(cd "$OUT" && pwd)"
RIGLOG="$OUT/rig.jsonl"
: > "$RIGLOG"
STARTED="$(now)"
jq -n --arg rig "$RIG" --argjson t "$STARTED" --arg c "$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null)" \
  '{rig: $rig, started_at: $t, commit: $c, phases: []}' > "$OUT/run.json"

# run_set KEY JSON — set a field of run.json.
run_set() { local tmp; tmp="$(mktemp)"; jq --argjson v "$2" ".$1 = \$v" "$OUT/run.json" > "$tmp" && mv "$tmp" "$OUT/run.json"; }

# ------------------------------------------------------- the play shapes ---
# No window, no person: the driver opens the app itself and sends each shape.
if [ "$RIG" = playshape ]; then
  DRIVER="$ROOT/build/bin/play-shape"
  go build -o "$DRIVER" ./cmd/play-shape || { run_set error '"could not build cmd/play-shape"'; die "could not build $DRIVER"; }
  say "playshape — sending every play shape through the app"
  plan
  LOGOFF=0
  [ -f "$APPLOG" ] && LOGOFF=$(stat -c %s "$APPLOG")
  "$DRIVER" -out "$OUT" -within "${WITHIN}s" 2>&1 | tee "$OUT/driver.out"
  DRC=${PIPESTATUS[0]}
  [ -f "$APPLOG" ] && tail -c +"$((LOGOFF + 1))" "$APPLOG" > "$OUT/app.log" 2>/dev/null
  run_set ended_at "$(now)"
  [ "$DRC" = 0 ] || run_set error "$(jq -Rn --arg e "the driver exited $DRC (see driver.out)" '$e')"
  say "deciding"
  "$BIN" playshape "$OUT"
  RC=$?
  note "everything is in $OUT"
  exit "$RC"
fi
# phase NAME FROM TO — append a phase.
phase() { local tmp; tmp="$(mktemp)"; jq --arg n "$1" --argjson f "$2" --argjson t "$3" '.phases += [{name: $n, from: $f, to: $t}]' "$OUT/run.json" > "$tmp" && mv "$tmp" "$OUT/run.json"; }
fail_run() { run_set error "$(jq -Rn --arg e "$1" '$e')"; printf '\nlive-proof-run: %s\n' "$1" >&2; exit 3; }
# await COND [SINCE] [TIMEOUT] — the Unix ms of the first rig-log line that
# meets COND (live-proof await), or a failed run.
await() { "$BIN" await -in "$RIGLOG" -for "$1" -since "${2:-0}" -timeout "${3:-60s}"; }
ask() { printf '\n\033[1;33m>> %s\033[0m\n' "$*"; }
enter() { ask "$*"; printf '   (Enter when done) '; read -r _ < /dev/tty; }

# ------------------------------------------------------------ the app ------
APPPID=""
LOGOFF=0
[ -f "$APPLOG" ] && LOGOFF=$(stat -c %s "$APPLOG")
PROBE_MOD=""; SINK_INPUT=""; ORIG_SINK=""; WAVPID=""; RAWPID=""; RMSPID=""; FIFO=""
VOLUME_AT_START=""

restore_audio() {
  if [ -n "$SINK_INPUT" ] && [ -n "$ORIG_SINK" ]; then
    pactl move-sink-input "$SINK_INPUT" "$ORIG_SINK" >/dev/null 2>&1 || true
  fi
  [ -n "$PROBE_MOD" ] && pactl unload-module "$PROBE_MOD" >/dev/null 2>&1
  PROBE_MOD=""
}
cleanup() {
  set +e
  for p in "$WAVPID" "$RAWPID" "$RMSPID"; do [ -n "$p" ] && kill "$p" 2>/dev/null; done
  [ -n "$FIFO" ] && rm -f "$FIFO"
  restore_audio
  if [ -n "$APPPID" ] && kill -0 "$APPPID" 2>/dev/null; then
    kill -TERM "$APPPID" 2>/dev/null
    for _ in $(seq 50); do kill -0 "$APPPID" 2>/dev/null || break; sleep 0.2; done
    kill -KILL "$APPPID" 2>/dev/null
  fi
  # This run's slice of aria.log: the bytes the app appended.
  [ -f "$APPLOG" ] && tail -c +"$((LOGOFF + 1))" "$APPLOG" > "$OUT/app.log" 2>/dev/null
  run_set ended_at "$(now)"
}
trap cleanup EXIT INT TERM

MPRIS=""
mpris_name() {
  [ -n "$MPRIS" ] && { echo "$MPRIS"; return; }
  MPRIS="$(busctl --user list --no-legend 2>/dev/null | awk '{print $1}' | grep -m1 '^org\.mpris\.MediaPlayer2\.aria' || true)"
  echo "$MPRIS"
}
mpris_call() { busctl --user call "$(mpris_name)" /org/mpris/MediaPlayer2 org.mpris.MediaPlayer2.Player "$1" >/dev/null; }
# volume PERCENT — set the volume over MPRIS, through App.SetVolume, and wait
# for the app's own volume:local to say so.
volume() {
  local t; t="$(now)"
  busctl --user set-property "$(mpris_name)" /org/mpris/MediaPlayer2 org.mpris.MediaPlayer2.Player Volume d \
    "$(awk "BEGIN{printf \"%.2f\", $1/100}")" || fail_run "MPRIS refused the volume"
  await "volume:$1" "$t" 10s >/dev/null || fail_run "the app never reported volume $1"
}

say "$RIG — starting aria.fm with the rig log on"
plan
ARIA_RIG_LOG="$RIGLOG" "$APP" > "$OUT/app.out" 2>&1 &
APPPID=$!
note "pid $APPPID, rig log $RIGLOG"
if ! await connected 0 90s > /dev/null; then
  fail_run "no connected session within 90s: sign the app in first (it is a human step), then run again"
fi
note "session connected"
[ -n "$(mpris_name)" ] || fail_run "the app published no MPRIS service; the volume and play steps go over it"

# start_playback — over MPRIS, and if nothing plays, the person.
start_playback() {
  local t; t="$(now)"
  mpris_call Play 2>/dev/null
  if ! await playing "$t" 20s > /dev/null; then
    ask "Start something playing in aria.fm ($1)."
    await playing "$t" 180s > /dev/null || fail_run "nothing played within 3 minutes"
  fi
  note "playing"
}

# ------------------------------------------------------ the audio route ----
audio_route() {
  for t in pactl parec ffmpeg ffprobe python3; do command -v "$t" >/dev/null || fail_run "$t is required for the audio channel"; done
  say "audio probe self-test"
  bash "$ROOT/scripts/audio-probe-selftest.sh" > "$OUT/audio-selftest.log" 2>&1 \
    || fail_run "audio probe self-test failed — see $OUT/audio-selftest.log"
  local i
  for i in $(seq 60); do
    SINK_INPUT="$(pactl -f json list sink-inputs 2>/dev/null | python3 "$ROOT/scripts/aria-sink-input.py")"
    [ -n "$SINK_INPUT" ] && break
    sleep 1
  done
  [ -n "$SINK_INPUT" ] || fail_run "aria-fm has no audio stream; refusing to record a run with no audio channel"
  ORIG_SINK="$(pactl -f json list sink-inputs | python3 -c '
import json,sys
i=sys.argv[1]
for si in json.load(sys.stdin):
    if str(si["index"])==i: print(si["sink"]); break
' "$SINK_INPUT")"
  # A null sink for this run only, the app's stream moved onto it, two
  # independent recorders on its monitor — never `pw-record --target`, which
  # falls back to the microphone (audio-probe-selftest.sh).
  PROBE_MOD="$(pactl load-module module-null-sink sink_name=arialiveproof sink_properties=device.description=arialiveproof)"
  pactl move-sink-input "$SINK_INPUT" arialiveproof || fail_run "could not move the stream onto the probe sink"
  local t0; t0="$(now)"
  parec --device=arialiveproof.monitor --format=s16le --rate=48000 --channels=2 --file-format=wav "$OUT/audio.wav" > "$OUT/parec-wav.log" 2>&1 &
  WAVPID=$!
  FIFO="$OUT/raw.fifo"; rm -f "$FIFO"; mkfifo "$FIFO"
  "$BIN" rms -t0 "$t0" < "$FIFO" > "$OUT/rms-live.jsonl" &
  RMSPID=$!
  parec --device=arialiveproof.monitor --format=s16le --rate=48000 --channels=2 --raw --latency-msec=200 > "$FIFO" 2> "$OUT/parec-raw.log" &
  RAWPID=$!
  sleep 2
  for i in $(seq 20); do [ -s "$OUT/rms-live.jsonl" ] && break; sleep 1; done
  [ -s "$OUT/rms-live.jsonl" ] || fail_run "the live RMS stream produced nothing in 20s (see $OUT/parec-raw.log)"
  run_set audio_started_at "$t0"
  note "recording the app's PCM from arialiveproof.monitor"
}
audio_stop() {
  local still
  still="$(pactl -f json list sink-inputs | python3 -c '
import json,sys
i=sys.argv[1]
for si in json.load(sys.stdin):
    if str(si["index"])==i: print(si["sink"]); break
' "$SINK_INPUT")"
  printf '{"sink_input": "%s", "sink_at_end": "%s", "probe_sink": "arialiveproof"}\n' "$SINK_INPUT" "${still:-GONE}" > "$OUT/audio-end.json"
  for p in "$WAVPID" "$RAWPID" "$RMSPID"; do [ -n "$p" ] && { kill "$p" 2>/dev/null; wait "$p" 2>/dev/null; }; done
  WAVPID=""; RAWPID=""; RMSPID=""
  rm -f "$FIFO"; FIFO=""
  restore_audio
  # The authoritative per-100ms RMS, from the finished wav.
  ffmpeg -v error -i "$OUT/audio.wav" \
    -af "asetnsamples=n=4800:p=0,astats=metadata=1:reset=1,ametadata=print:key=lavfi.astats.Overall.RMS_level:file=$OUT/rms.txt" \
    -f null - 2>"$OUT/ffmpeg.log"
  note "rms windows: $(grep -c RMS_level "$OUT/rms.txt" 2>/dev/null || echo 0), live: $(wc -l < "$OUT/rms-live.jsonl")"
}
silence_control() {
  local from; from="$(now)"
  volume 0; sleep 8
  volume "${1:-100}"; sleep 6
  phase "$2" "$from" "$(now)"
}

# ------------------------------------------------------------- the rigs ----
case "$RIG" in
outage)
  command -v sudo >/dev/null && [ -x /usr/local/sbin/aria-netcut ] || fail_run "the outage needs /usr/local/sbin/aria-netcut (scripts/netcut.sudoers)"
  run_set secs "$SECS"; run_set mode "$(jq -Rn --arg m "$CUT_MODE" '$m')"
  start_playback "anything"
  sleep 5
  say "cutting ${CUT_MODE} for ${SECS}s"
  sudo -n /usr/local/sbin/aria-netcut "$SECS" "$CUT_MODE" > "$OUT/netcut.log" 2>&1 &
  CUT="$(now)"
  run_set cut_at "$CUT"
  END=$((CUT + SECS * 1000))
  if [ -n "$RESTORE_ON_DROP" ]; then
    # Restore N seconds after the session is first seen to drop: with audio
    # playing it drops only when the buffer runs dry, so a fixed window
    # rarely overlaps a failing reconnect (aria.fm-tebo). A fresh short cut
    # deletes the table on entry, which lifts the running one.
    if DROP="$(await down "$CUT" "${SECS}s")"; then
      sleep "$RESTORE_ON_DROP"
      sudo -n /usr/local/sbin/aria-netcut 1 "$CUT_MODE" >> "$OUT/netcut.log" 2>&1
      R="$(now)"; run_set restored_at "$R"; END="$R"
      note "dropped at +$(( (DROP - CUT) / 1000 ))s, restored ${RESTORE_ON_DROP}s later"
    fi
  fi
  while [ "$(now)" -lt $((END + TAIL * 1000)) ]; do sleep 5; done
  mpris_call Pause 2>/dev/null
  ;;
soak)
  if [ "$MINUTES" -ge 62 ]; then REQ=60; else REQ="$(awk "BEGIN{printf \"%.2f\", $MINUTES*0.85}")"; note "a ${MINUTES}-minute body requires ${REQ} minutes, not the 60 aria.fm-0fdd asks for"; fi
  run_set required_minutes "$REQ"
  FREE_MB="$(df -Pm "$OUT" | awk 'NR==2{print $4}')"
  [ "$FREE_MB" -ge 3000 ] || fail_run "an hour of s16le stereo is ~700 MB twice over; $OUT has ${FREE_MB} MB free"
  VOLUME_AT_START="$(jq -s '[.[] | select(.k=="ui" and .ui.volume != null) | .ui.volume] | last // 64' "$RIGLOG")"
  T="$(now)"; start_playback "a big playlist, or Liked Songs with shuffle on"; phase seed "$T" "$(now)"
  audio_route
  volume 100; sleep 4
  silence_control 100 control-open
  say "the soak: ${MINUTES} minutes, no commands — leave the app alone"
  FROM="$(now)"; BODY_END=$((FROM + MINUTES * 60000))
  while [ "$(now)" -lt "$BODY_END" ]; do
    sleep 60
    note "$(( ($(now) - FROM) / 60000 )) of ${MINUTES} min"
  done
  phase soak "$FROM" "$(now)"
  silence_control "$VOLUME_AT_START" control-close
  sleep 3
  audio_stop
  ;;
transport)
  VOLUME_AT_START="$(jq -s '[.[] | select(.k=="ui" and .ui.volume != null) | .ui.volume] | last // 64' "$RIGLOG")"
  start_playback "a track at least four minutes long"
  audio_route
  volume 100
  sleep $((DWELL + 4))
  FROM="$(now)"
  click() { local t; t="$(now)"; ask "$1"; await "cmd:$2" "$t" 180s > /dev/null || fail_run "no $2 reached the backend within 3 minutes"; }
  click "Click Pause in the now-playing bar." pause;            sleep "$DWELL"
  click "Click Play." resume;                                   sleep "$DWELL"
  click "Click Next." next;                                     sleep "$DWELL"
  click "Click Previous (a few seconds in, it restarts the track)." previous
  sleep 1
  click "Click Previous AGAIN, right now (this one goes back a track)." previous; sleep "$DWELL"
  click "Click once about 60% along the seek line." seek;       sleep "$DWELL"
  phase clicks "$FROM" "$(now)"
  say "the volume ladder, over MPRIS"
  FROM="$(now)"
  for v in 20 100 20 100; do volume "$v"; sleep 2.2; done
  phase ladder "$FROM" "$(now)"
  FROM="$(now)"
  volume 0; sleep 7; volume 100; sleep 4
  phase control "$FROM" "$(now)"
  volume "$VOLUME_AT_START"; sleep 2.5
  mpris_call Pause 2>/dev/null; sleep 6
  audio_stop
  ;;
cachecap)
  [ -f "$SETTINGS" ] || fail_run "no $SETTINGS to read"
  TARGET=$((TARGET_GIB * 1024 * 1024 * 1024))
  run_set target_bytes "$TARGET"
  cp "$SETTINGS" "$OUT/settings-before.json"
  [ "$(jq '.cache.audio_limit_bytes' "$SETTINGS")" != "$TARGET" ] || fail_run "the cap is already ${TARGET_GIB} GiB; pick another --target-gib"
  FROM="$(now)"
  enter "Open Preferences ▸ Cache, drag the cap to ${TARGET_GIB} GiB. Do NOT press Apply."
  sleep 5
  cp "$SETTINGS" "$OUT/settings-draft.json"
  phase draft "$FROM" "$(now)"
  APPLY_OFF=0; [ -f "$APPLOG" ] && APPLY_OFF=$(stat -c %s "$APPLOG")
  T="$(now)"
  ask "Now press Apply."
  A="$(await cmd:cache-limit "$T" 180s)" || fail_run "Apply never reached the backend"
  for _ in $(seq 150); do [ "$(jq '.cache.audio_limit_bytes' "$SETTINGS" 2>/dev/null)" = "$TARGET" ] && break; sleep 0.2; done
  await event:connect:ended "$A" 30s > /dev/null || note "no connect:ended within 30s (the verdict will say)"
  await connected "$A" 60s > /dev/null || note "no reconnect within 60s (the verdict will say)"
  sleep 3
  cp "$SETTINGS" "$OUT/settings-after.json"
  tail -c +"$((APPLY_OFF + 1))" "$APPLOG" > "$OUT/app-since-apply.log" 2>/dev/null
  phase apply "$T" "$(now)"
  note "put the cap back yourself in Preferences ▸ Cache if you want the old one"
  ;;
lyrics)
  run_set expect_title "$(jq -Rn --arg v "$TITLE" '$v')"; run_set expect_opening "$(jq -Rn --arg v "$OPENING" '$v')"
  T="$(now)"
  ask "Search for \"$TITLE\", play it, let it run ~12s, then click the lyrics button (the microphone) in the bar."
  await lyrics "$T" 300s > /dev/null || fail_run "the lyrics view never drew anything but loading within 5 minutes"
  sleep 6
  mpris_call Pause 2>/dev/null
  ;;
esac

# Stop the app before deciding, so app.log is whole.
cleanup
trap - EXIT INT TERM
say "deciding"
"$BIN" "$RIG" "$OUT"
RC=$?
note "everything is in $OUT"
exit "$RC"
