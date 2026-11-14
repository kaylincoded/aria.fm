#!/usr/bin/env bash
# signin-proof-run.sh — contract C-2's proof run, start to finish.
#
# One command. It clears the keyring, records the screen, drives the native
# app through a sign-in and a cold restart, captures the app's own event
# stream ($ARIA_EVENTS, aria.fm-i24e.9) alongside the video, and decides the
# contract clause by clause.
#
# WHAT IT CANNOT DO, and does not pretend to. C-2 needs interactive consent in
# a desktop browser and live credentials, and its verification is a human
# reviewing the recording. The ticket (aria.fm-tdrn) says so and it is
# structural, not a preference. What this removes is the design session: the
# operator's job is two consent screens, one Play button, and a look at the
# video.
#
# USAGE (always under the lock; the app instance is shared):
#   scripts/live-lock.sh -- scripts/signin-proof-run.sh
#   scripts/live-lock.sh -- scripts/signin-proof-run.sh --out ~/aria-c2
#
#   --skip-clear     reuse an already-cleared keyring (a resumed run)
#   --no-record      no video; produces an artifact that CANNOT satisfy C-2,
#                    and says so in the output. For rehearsing the mechanics.
#   --restart-wait N seconds to watch the cold restart (default 45)
#
# THIS COSTS A RE-SIGN-IN. Clearing the keyring destroys both grants, and
# aria.fm-8bm records that getting the grant back is an interactive sign-in.
# That is the price of the contract's own wording — "a recording of a sign-in
# from a CLEARED KEYRING" — and it is why the clear is typed by hand.
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT" || exit 1

OUT="$HOME/aria-c2-proof/$(date +'%Y-%m-%d_%H-%M-%S')"
SKIP_CLEAR=0
RECORD=1
RESTART_WAIT=45
SERVICE="aria.fm"
# The two loopback ports the sign-in binds before it opens a browser (the
# auth/defaults.go of the provider module, aria.fm/provider/spotify). A bind signals a browser round trip; watching
# for a browser process wouldn't, since one is usually already running.
CONSENT_PORTS=(8888 5588)

while [ $# -gt 0 ]; do
  case "$1" in
    --out) OUT="$2"; shift 2 ;;
    --skip-clear) SKIP_CLEAR=1; shift ;;
    --no-record) RECORD=0; shift ;;
    --restart-wait) RESTART_WAIT="$2"; shift 2 ;;
    --help|-h) sed -n '2,32p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "signin-proof-run: unexpected argument '$1'" >&2; exit 2 ;;
  esac
done

say()  { printf '\n\033[1m== %s\033[0m\n' "$*"; }
note() { printf '   %s\n' "$*"; }
die()  { printf '\nsignin-proof-run: %s\n' "$*" >&2; exit 2; }

# ------------------------------------------------------------- utilities ---

# watch_ports FILE appends every consent port seen bound, one per line, until
# killed.
watch_ports() {
  local out="$1" p
  while :; do
    for p in "${CONSENT_PORTS[@]}"; do
      if ss -ltnH 2>/dev/null | grep -qE "127\.0\.0\.1:$p\b"; then
        grep -qx "$p" "$out" 2>/dev/null || echo "$p" >> "$out"
      fi
    done
    sleep 0.2
  done
}

# ports_json FILE — the ports file as a JSON array.
ports_json() {
  [ -s "$1" ] || { echo '[]'; return; }
  sort -un "$1" | jq -Rn '[inputs | select(length > 0) | tonumber]'
}

# markers_json LOG lists which sign-in markers appear in LOG. They must match
# the constants in internal/signinproof/verdict.go.
M_WEBAPI='aria.fm: SignIn: first consent done, opening the next'
M_SESSION='aria.fm: SignIn succeeded'
M_CONSENT='aria.fm: startSession: no librespot grant yet — opening consent'
markers_json() {
  local log="$1" m
  local found=()
  for m in "$M_WEBAPI" "$M_SESSION" "$M_CONSENT"; do
    grep -qF "$m" "$log" 2>/dev/null && found+=("$m")
  done
  printf '%s\n' "${found[@]+"${found[@]}"}" | jq -Rn '[inputs | select(length > 0)]'
}

# events_json FILE — event names from the capture, in order.
events_json() {
  [ -s "$1" ] || { echo '[]'; return; }
  jq -s '[.[] | if .state != null and .state != "" then "session:state=" + .state else .event end]' "$1"
}

# active_device FILE prints the last device name reported while playing; a
# paused frame names the selected device, not the one that made the sound.
active_device() {
  [ -s "$1" ] || { echo ''; return; }
  jq -rs '[.[] | select(.is_playing == true and .device != null and .device != "") | .device] | last // ""' "$1"
}

# assemble_run DIR RECORDING DEVICE SIGNIN_LEAKS RESTART_LEAKS -> the
# observation record on stdout.
#
# Above the sentinel so scripts/signin-proof-run.test.sh tests this function
# rather than a copy of it.
assemble_run() {
  local dir="$1" recording="$2" device="$3" signin_leaks="${4:-0}" restart_leaks="${5:-0}"
  jq -n \
    --arg recording "$recording" \
    --arg device "$device" \
    --slurpfile before "$dir/keyring-before.json" \
    --slurpfile afterclear "$dir/keyring-after-clear.json" \
    --slurpfile aftersignin "$dir/keyring-after-signin.json" \
    --slurpfile afterrestart "$dir/keyring-after-restart.json" \
    --argjson signin_markers "$(markers_json "$dir/signin.log")" \
    --argjson signin_events "$(events_json "$dir/signin.events.jsonl")" \
    --argjson signin_ports "$(ports_json "$dir/signin.ports")" \
    --arg signin_device "$(active_device "$dir/signin.events.jsonl")" \
    --argjson signin_leaks "${signin_leaks:-0}" \
    --argjson restart_markers "$(markers_json "$dir/restart.log")" \
    --argjson restart_events "$(events_json "$dir/restart.events.jsonl")" \
    --argjson restart_ports "$(ports_json "$dir/restart.ports")" \
    --arg restart_device "$(active_device "$dir/restart.events.jsonl")" \
    --argjson restart_leaks "${restart_leaks:-0}" \
    '{
       recording: $recording,
       expected_device_name: $device,
       keyring_before_clear:   $before[0],
       keyring_after_clear:    $afterclear[0],
       keyring_after_signin:   $aftersignin[0],
       keyring_after_restart:  $afterrestart[0],
       signin:  { markers: $signin_markers,  events: $signin_events,
                  consent_ports_bound: $signin_ports,  active_device: $signin_device,
                  leaks: $signin_leaks },
       restart: { markers: $restart_markers, events: $restart_events,
                  consent_ports_bound: $restart_ports, active_device: $restart_device,
                  leaks: $restart_leaks }
     }'
}

# Sourced by scripts/signin-proof-run.test.sh; nothing past this line runs in
# that mode.
if [ "${SIGNIN_PROOF_LIB:-0}" = 1 ]; then return 0; fi

# ---------------------------------------------------------------- guards ---
# The parent must hold the live lock (live-lock.sh); if flock can take it, nobody
# does. Concurrent runs share the keyring, and two runs refreshing the same
# grant rotate each other out (aria.fm-8bm).
LOCK="${ARIA_LIVE_LOCK:-/tmp/aria-fm-live-verify.lock}"
touch "$LOCK" 2>/dev/null
if flock -n "$LOCK" true 2>/dev/null; then
  die "the live lock is NOT held — run me under scripts/live-lock.sh --"
fi

BIN="$ROOT/build/bin/signin-proof"
APP="$ROOT/build/bin/aria-fm"
# Where the native app logs (MyGo's PathLogs on Linux). Started from here,
# not a terminal, it writes only there, so each phase's log is the bytes it
# appended.
APPLOG="${XDG_CONFIG_HOME:-$HOME/.config}/aria.fm/logs/aria.log"

[ -x "$BIN" ] || die "no $BIN (build it: go build -o build/bin/signin-proof ./cmd/signin-proof)"
[ -x "$APP" ] || die "no $APP (build it: scripts/fetch-librespot-ffi.sh linux && go build -o build/bin/aria-fm ./cmd/aria.fm)"
command -v jq >/dev/null || die "jq is required"
command -v ss >/dev/null || die "ss (iproute2) is required to watch the consent ports"

# A running copy holds the single-instance lock: the app this rig starts
# would hand over to it and exit, and the run would observe the wrong one.
running=$(pgrep -f '(^|/)(aria-fm|aria\.fm[^ ]*\.AppImage)( |$)' | tr '\n' ' ')
[ -z "$running" ] || die "aria.fm is already running (pid $running); quit it first"

RECORDER="${ARIA_RECORDER:-gpu-screen-recorder}"
if [ "$RECORD" = 1 ] && ! command -v "$RECORDER" >/dev/null; then
  die "no $RECORDER on PATH. C-2's proof IS the recording, so this refuses rather than
  producing an artifact that cannot satisfy it. Install it, or pass --no-record
  to rehearse the mechanics."
fi

mkdir -p "$OUT" || die "cannot create $OUT"
RECORDING="$OUT/signin.mp4"
RUN_JSON="$OUT/run.json"

PIDS=()
cleanup() {
  local pid
  for pid in ${PIDS[@]+"${PIDS[@]}"}; do kill "$pid" 2>/dev/null; done
  pkill -SIGINT -f "^$RECORDER" 2>/dev/null
  wait 2>/dev/null
}
trap cleanup EXIT INT TERM

# run_phase NAME WAIT_MODE starts the port watcher and the app with its
# event capture on; returns when the operator says so (sign-in) or after a
# timer (restart). The capture is the app's own, so it misses nothing from
# its first session transition on (aria.fm-tebo).
run_phase() {
  local name="$1" wait_mode="$2"
  local log="$OUT/$name.log" evs="$OUT/$name.events.jsonl" ports="$OUT/$name.ports"
  : > "$ports"; : > "$evs"

  local logfrom=0
  [ -f "$APPLOG" ] && logfrom=$(stat -c %s "$APPLOG")

  watch_ports "$ports" & local portpid=$!
  PIDS+=("$portpid")

  ARIA_EVENTS="$evs" "$APP" >/dev/null 2>&1 &
  local apppid=$!
  PIDS+=("$apppid")

  if [ "$wait_mode" = "operator" ]; then
    printf '\n   Press ENTER here once a track is PLAYING on this machine.\n'
    read -r _
  else
    note "watching the restart for ${RESTART_WAIT}s — do not touch anything..."
    sleep "$RESTART_WAIT"
  fi

  stop_app "$apppid"
  kill "$portpid" 2>/dev/null
  wait "$portpid" 2>/dev/null

  # This phase's share of aria.log, redacted on the way out. The app rotates
  # the file at open once it is past its cap; then the whole new file is
  # this phase's.
  local size=0
  [ -f "$APPLOG" ] && size=$(stat -c %s "$APPLOG")
  [ "$size" -lt "$logfrom" ] && logfrom=0
  tail -c +$((logfrom + 1)) "$APPLOG" 2>/dev/null | "$BIN" redact > "$log"
}

# stop_app PID quits the app the way the window's close does (MyGo quits on
# SIGTERM), and escalates only if it is still there after 10s. A surviving
# copy would hold the single-instance lock, and the next phase would hand
# over to it.
stop_app() {
  local pid="$1" waited=0
  kill -TERM "$pid" 2>/dev/null
  while [ "$waited" -lt 100 ] && kill -0 "$pid" 2>/dev/null; do
    sleep 0.1; waited=$((waited + 1))
  done
  if kill -0 "$pid" 2>/dev/null; then
    note "the app did not quit on SIGTERM; escalating"
    kill -KILL "$pid" 2>/dev/null
    sleep 2
  fi
  wait "$pid" 2>/dev/null
}

# ------------------------------------------------------------ the run ------

say "0. What is in the keyring now"
note "entry NAMES and item counts only; this rig has no way to read a value"
"$BIN" names -service "$SERVICE" || die "cannot read the keyring"
"$BIN" names -service "$SERVICE" -json > "$OUT/keyring-before.json" || exit 1

if [ "$SKIP_CLEAR" = 1 ]; then
  say "1. Clear — SKIPPED (--skip-clear)"
  note "the run's P1 clause is decided by what is under the service now"
  cp "$OUT/keyring-before.json" "$OUT/keyring-after-clear.json"
else
  say "1. Clear the keyring"
  cat <<'WARN'
   This deletes EVERY item under the service — not just the one the app reads.
   That is deliberate. go-keyring's Get and Delete both act on the first match
   of a subset search, so the app's own SignOut removes one item of however
   many there are, and `secret-tool clear` matches its own schema attribute
   and will not touch go-keyring's item at all. Either can leave a shadow
   behind, and a shadow makes the whole run lie: the sign-in looks like it
   started from nothing, and the entry the app reads back afterwards may be
   the stale one.

   COST: an interactive re-sign-in, in a browser, now. (aria.fm-8bm)
WARN
  printf '   Type CLEAR to proceed, anything else to abort: '
  read -r answer
  [ "$answer" = "CLEAR" ] || die "aborted at the clear step; nothing was changed"
  ARIA_SIGNIN_PROOF_CLEAR=yes "$BIN" clear -service "$SERVICE" -i-will-re-sign-in \
    || die "the clear did not complete; refusing to record a run that did not start clean"
  "$BIN" names -service "$SERVICE" -json > "$OUT/keyring-after-clear.json" || exit 1
fi

if [ "$RECORD" = 1 ]; then
  say "2. Start recording"
  MON="$(hyprctl monitors -j 2>/dev/null | jq -r '.[] | select(.focused == true) | .name' 2>/dev/null)"
  [ -n "$MON" ] && [ "$MON" != "null" ] || MON="screen"
  "$RECORDER" -w "$MON" -k auto -f 30 -fm cfr -fallback-cpu-encoding yes \
    -a default_output -ac aac -o "$RECORDING" >"$OUT/recorder.log" 2>&1 &
  PIDS+=("$!")
  sleep 2
  [ -f "$RECORDING" ] || die "the recorder did not start; see $OUT/recorder.log"
  note "recording $MON -> $RECORDING"
else
  say "2. Recording SKIPPED (--no-record)"
  note "this run CANNOT satisfy C-2; its proof is the recording"
  RECORDING=""
fi

say "3. Sign in, then play a track"
cat <<'STEPS'
   The app is starting. In it:

     1. Click Sign in. Approve the FIRST Spotify consent screen.
     2. A SECOND consent screen follows, for the librespot grant. Approve it
        too. If it does not appear, that is the failure this contract exists
        to catch — let the run finish and read the verdict.
     3. Play a track, and make sure it is playing ON THIS MACHINE: pick the
        aria.fm device in the device list, not your phone. Grant 1 alone can
        start playback on your phone perfectly well, which is why the rig
        checks the device name and not just "is something playing".
     4. Say the entry names out loud or show them on screen if you like — the
        terminal above is in the recording and prints names, never values.

   Then come back here and press ENTER.
STEPS
run_phase signin operator
"$BIN" names -service "$SERVICE" -json > "$OUT/keyring-after-signin.json" || exit 1

say "4. Cold restart — no browser may appear"
note "the app is starting again from the keyring alone. Do not touch anything."
note "if a consent window opens, grant 2 was never obtained; the run will say so."
run_phase restart timer
"$BIN" names -service "$SERVICE" -json > "$OUT/keyring-after-restart.json" || exit 1

if [ "$RECORD" = 1 ]; then
  say "5. Stop recording"
  pkill -SIGINT -f "^$RECORDER" 2>/dev/null
  for _ in $(seq 50); do pgrep -f "^$RECORDER" >/dev/null || break; sleep 0.2; done
fi

# ---------------------------------------------------- assemble and decide ---
say "6. Assemble the observation record"

DEVICE_NAME="${ARIA_DEVICE_NAME:-aria.fm ($(hostname))}"
SIGNIN_LEAKS="$("$BIN" scan -in "$OUT/signin.log" 2>>"$OUT/scan.stderr")"
RESTART_LEAKS="$("$BIN" scan -in "$OUT/restart.log" 2>>"$OUT/scan.stderr")"

assemble_run "$OUT" "$RECORDING" "$DEVICE_NAME" "${SIGNIN_LEAKS:-0}" "${RESTART_LEAKS:-0}" \
  > "$RUN_JSON" || die "could not assemble $RUN_JSON"

say "7. The contract, clause by clause"
"$BIN" verdict -in "$RUN_JSON"
verdict_status=$?

say "Artifacts"
note "$OUT"
if [ -n "$RECORDING" ] && [ -f "$RECORDING" ]; then
  note "recording  $RECORDING"
  note "sha256     $(sha256sum "$RECORDING" | cut -d' ' -f1)"
fi
cat <<'NEXT'

   The recording is CREDENTIAL-BEARING and stays out of git. The address bar
   holds ?code=... for the moment of each redirect. That code is single-use,
   was spent seconds later by the exchange, and is bound by PKCE to a verifier
   that never left this machine — so a captured one is dead on arrival. No
   long-lived material (access token, refresh token) renders on screen at all.
   Reference the file by path and sha256; do not attach it to a ticket.

   Next: watch it, then fill in docs/verification/aria.fm-tdrn.md. The verdict
   above is an instrument, not the verification — C-2's verification is your
   review of the video.
NEXT
exit "$verdict_status"
