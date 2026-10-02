#!/usr/bin/env bash
# signin-proof-run.sh — contract C-2's proof run, start to finish.
#
# One command. It clears the keyring, records the screen, drives the app
# through a sign-in and a cold restart, captures the app's own event stream
# alongside the video, and decides the contract clause by clause.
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
# The two loopback ports auth.SignIn binds before it opens a browser
# (internal/auth/defaults.go). A bind is the browser-round-trip signal: it is
# browser-agnostic, and it beats watching for a browser process because the
# user's browser is usually already running.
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

# watch_ports FILE — append every consent port seen bound, one per line, until
# killed. Polled rather than evented because the bind is short-lived and the
# question is only "did it happen at all".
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

# markers_json LOG — which of the app's sign-in markers appear in LOG. Kept in
# one place with the verdict's own constants (internal/signinproof/verdict.go)
# so a rename on either side fails a test rather than a run.
M_WEBAPI='aria: SignIn succeeded (web api grant)'
M_LIBRESPOT='aria: SignIn succeeded (librespot grant)'
M_CONSENT='aria: startSession: no librespot grant yet — opening consent'
markers_json() {
  local log="$1" m
  local found=()
  for m in "$M_WEBAPI" "$M_LIBRESPOT" "$M_CONSENT"; do
    grep -qF "$m" "$log" 2>/dev/null && found+=("$m")
  done
  printf '%s\n' "${found[@]+"${found[@]}"}" | jq -Rn '[inputs | select(length > 0)]'
}

# events_json FILE — event names from the capture, in order.
events_json() {
  [ -s "$1" ] || { echo '[]'; return; }
  jq -s '[.[] | if .state != null and .state != "" then "session:state=" + .state else .event end]' "$1"
}

# active_device FILE — the last non-empty device name the app reported while
# it said it was playing. "While playing" matters: a device name from a
# paused frame says which device is selected, not which one produced the
# sound in the recording.
active_device() {
  [ -s "$1" ] || { echo ''; return; }
  jq -rs '[.[] | select(.is_playing == true and .device != null and .device != "") | .device] | last // ""' "$1"
}

# assemble_run DIR RECORDING DEVICE SIGNIN_LEAKS RESTART_LEAKS -> the
# observation record on stdout.
#
# It lives here, above the sentinel, so scripts/signin-proof-run.test.sh
# assembles fixtures through THIS function rather than through a copy of it.
# A test that reimplements the thing it tests agrees with itself and with
# nothing else, and the assembly is where a renamed field would quietly turn
# every clause into a default.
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

# Sourced by scripts/signin-proof-run.test.sh to exercise the helpers above
# against fixtures. Nothing past this line runs in that mode — a test that had
# to start the app to check how a port file is parsed would be a test nobody
# runs.
if [ "${SIGNIN_PROOF_LIB:-0}" = 1 ]; then return 0; fi

# ---------------------------------------------------------------- guards ---
# The lock must already be held by our parent, via live-lock.sh. If flock can
# take it right now then nobody holds it, and this run is not serialized
# against the other live verifications: a second instance shares :34115, the
# one ~/.config/aria.fm profile, the one Spotify account, and — the part that
# matters here — the one keyring. Two runs refreshing the same grant rotate
# each other out (aria.fm-8bm). Refuse rather than produce a reading that
# looks fine. Same guard, same reasoning, as scripts/outage-run.sh.
LOCK="${ARIA_LIVE_LOCK:-/tmp/aria-fm-live-verify.lock}"
touch "$LOCK" 2>/dev/null
if flock -n "$LOCK" true 2>/dev/null; then
  die "the live lock is NOT held — run me under scripts/live-lock.sh --"
fi

BIN="$ROOT/build/bin/signin-proof"
SERVER="$ROOT/build/bin/aria-server"

# One API credential for the whole run (aria.fm-hl3n.6): the event rig attaches
# before the app starts, so it can't learn a credential the app mints later.
# electron/main.js accepts a well-formed one from its parent's environment and
# hands it to the sidecar; the rig reads the same variable.
export ARIA_API_CREDENTIAL="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
[ -x "$BIN" ] || die "no $BIN (build it: go build -o build/bin/signin-proof ./cmd/signin-proof)"
[ -x "$SERVER" ] || die "no $SERVER (build it: cd frontend && bun run build; go build -tags production -o build/bin/aria-server ./cmd/aria-server)"
ELECTRON="$ROOT/electron/node_modules/.bin/electron"
[ -x "$ELECTRON" ] || die "no $ELECTRON (cd electron && npm ci)"
command -v jq >/dev/null || die "jq is required"
command -v ss >/dev/null || die "ss (iproute2) is required to watch the consent ports"

if ss -ltn 2>/dev/null | grep -q '127.0.0.1:34115'; then
  die "something is already listening on 127.0.0.1:34115"
fi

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

# run_phase NAME WAIT_MODE — start the capture, the port watcher and the app;
# return when the operator says so (sign-in) or after a timer (restart).
#
# The capture attaches BEFORE the app starts, on purpose. Attaching after
# would miss the first session transitions, and "the instrument was not
# watching yet" is indistinguishable in the artifact from "it did not happen"
# — the reading error that cost aria.fm-tebo three unusable runs.
run_phase() {
  local name="$1" wait_mode="$2"
  local log="$OUT/$name.log" evs="$OUT/$name.events.jsonl" ports="$OUT/$name.ports"
  local pidfile="$OUT/$name.electron.pid"
  : > "$ports"; : > "$pidfile"

  "$BIN" events -out "$evs" -connect-timeout 120s & local evpid=$!
  watch_ports "$ports" & local portpid=$!
  PIDS+=("$evpid" "$portpid")

  # The app's stdout carries the sidecar's, because electron/main.js tees the
  # piped sidecar streams to its own (sidecar-log.js). So ONE pipe through
  # redact captures both, and there is no second stream that could reach disk
  # unredacted.
  #
  # The pid is written from inside rather than taken from $!, which in a
  # pipeline is tee's. Killing tee would tear the app down by SIGPIPE, which
  # works and is not a clean quit — and a phase that ends by killing the app
  # mid-write is a phase whose keyring snapshot is a race.
  (
    cd "$ROOT/electron" || exit 1
    ARIA_SERVER_BIN="$SERVER" "$ELECTRON" . &
    echo $! > "$pidfile"
    wait $!
  ) 2>&1 | "$BIN" redact | tee "$log" &
  PIDS+=("$!")

  if [ "$wait_mode" = "operator" ]; then
    printf '\n   Press ENTER here once a track is PLAYING on this machine.\n'
    read -r _
  else
    note "watching the restart for ${RESTART_WAIT}s — do not touch anything..."
    sleep "$RESTART_WAIT"
  fi

  stop_app "$pidfile"
  kill "$evpid" "$portpid" 2>/dev/null
  wait "$evpid" 2>/dev/null
}

# stop_app PIDFILE — quit the shell the way closing the window does, then make
# sure the sidecar actually went with it.
#
# A clean quit matters twice over: electron/main.js stops the sidecar on
# shutdown, and a sidecar that survives keeps :34115 bound so the NEXT phase
# fails to start and reads as a restart that did not resume. That would be a
# false failure of the one clause the run is here to decide.
stop_app() {
  local pidfile="$1" pid
  pid="$(cat "$pidfile" 2>/dev/null)"
  [ -n "$pid" ] && kill -TERM "$pid" 2>/dev/null
  local waited=0
  while [ "$waited" -lt 100 ]; do
    ss -ltn 2>/dev/null | grep -q '127.0.0.1:34115' || break
    sleep 0.1; waited=$((waited + 1))
  done
  # Escalate only if something is still holding the port. Killing on a timer
  # regardless would sometimes hard-kill a shell that was quitting normally.
  if ss -ltn 2>/dev/null | grep -q '127.0.0.1:34115'; then
    note "the app did not release :34115 on SIGTERM; escalating"
    [ -n "$pid" ] && kill -KILL "$pid" 2>/dev/null
    pkill -x aria-server 2>/dev/null
    sleep 2
  fi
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
