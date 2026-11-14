#!/usr/bin/env bash
# signin-proof-run.test.sh — fixture table for the C-2 run script.
#
# The real run costs a keyring clear and an interactive re-sign-in
# (aria.fm-8bm), so its lock guard, parsing and verdict are checked here
# against fixtures. Nothing here touches a keyring, starts the app, or
# records a screen.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
ROOT="$PWD"
SCRIPT="$ROOT/scripts/signin-proof-run.sh"
BIN="$ROOT/build/bin/signin-proof"

pass=0; fail=0
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT INT TERM

ok()   { pass=$((pass + 1)); printf 'ok    %s\n' "$1"; }
bad()  { fail=$((fail + 1)); printf 'FAIL  %s\n      %s\n' "$1" "${2:-}"; }
check(){ if [ "$2" = "$3" ]; then ok "$1"; else bad "$1" "got '$2', want '$3'"; fi; }

# A missing tool would otherwise show up as a wrong exit code from the script
# under test.
for tool in jq flock; do
  command -v "$tool" >/dev/null || { echo "$tool is required by this test" >&2; exit 2; }
done

if [ ! -x "$BIN" ]; then
  echo "building $BIN..."
  ( cd "$ROOT" && go build -o build/bin/signin-proof ./cmd/signin-proof ) || {
    echo "could not build signin-proof" >&2; exit 2; }
fi

# --------------------------------------------------------------- guards ---
# The lock guard is red-provable for free: the lock is free right now, which
# is the condition it refuses on.
out=$(ARIA_LIVE_LOCK="$TMP/free.lock" bash "$SCRIPT" --no-record 2>&1); rc=$?
check "refuses when the live lock is not held" "$rc" "2"
case "$out" in
  *"live lock is NOT held"*) ok "says which lock and how to take it" ;;
  *) bad "says which lock and how to take it" "$out" ;;
esac

# And it must get PAST the guard when the lock is held (by a subshell owning
# the fd, as live-lock.sh does); the run then stops at the next precondition.
out=$( ( exec 9>"$TMP/held.lock"; flock 9; \
         ARIA_LIVE_LOCK="$TMP/held.lock" bash "$SCRIPT" --no-record --out "$TMP/nope" 2>&1 ) ); rc=$?
case "$out" in
  *"live lock is NOT held"*) bad "passes the lock guard when the lock is held" "$out" ;;
  *) ok "passes the lock guard when the lock is held" ;;
esac
check "still refuses for a different, named reason" "$rc" "2"

# ------------------------------------------------------------- helpers ----
# shellcheck source=scripts/signin-proof-run.sh
SIGNIN_PROOF_LIB=1 . "$SCRIPT"

# ports_json: the browser-round-trip signal. An empty or absent file must be
# an empty array and not a parse error, because "no consent port ever bound"
# is the PASSING reading of the restart phase and it must survive assembly.
: > "$TMP/none.ports"
check "no ports bound -> []" "$(ports_json "$TMP/none.ports")" "[]"
check "missing ports file -> []" "$(ports_json "$TMP/absent.ports")" "[]"
printf '5588\n5588\n8888\n' > "$TMP/both.ports"
check "ports are deduplicated and sorted" "$(ports_json "$TMP/both.ports" | tr -d ' \n')" "[5588,8888]"

# markers_json: the app's own sign-in announcements, matched literally,
# including the consent marker's U+2014.
cat > "$TMP/good.log" <<'LOG'
2026/09/18 14:02:20 aria.fm: SignIn: first consent done, opening the next
2026/09/18 14:02:31 aria.fm: SignIn succeeded
2026/09/18 14:02:33 aria.fm: startSession: get access token: context deadline exceeded
LOG
got=$(markers_json "$TMP/good.log" | jq -c 'length')
check "both grant markers are found" "$got" "2"
cat > "$TMP/partial.log" <<'LOG'
2026/09/18 14:02:20 aria.fm: SignIn: first consent done, opening the next
2026/09/18 14:09:02 aria.fm: startSession: no librespot grant yet — opening consent
LOG
got=$(markers_json "$TMP/partial.log" | jq -r '.[1]')
check "the consent-on-restart marker is matched with its em dash" \
  "$got" "aria.fm: startSession: no librespot grant yet — opening consent"
check "a log with no markers -> []" "$(markers_json "$TMP/absent.log" | tr -d ' \n')" "[]"

# events_json: session:state frames are flattened to their lifecycle value.
cat > "$TMP/e.jsonl" <<'LOG'
{"at":"t","event":"session:state","state":"connecting"}
{"at":"t","event":"connect:connected"}
{"at":"t","event":"session:state","state":"connected"}
{"at":"t","event":"connect:playing"}
{"at":"t","event":"player:playing"}
{"at":"t","event":"playback:state","device":"aria.fm (nova)","is_playing":true}
LOG
check "events carry the lifecycle value" \
  "$(events_json "$TMP/e.jsonl" | jq -r '.[0]')" "session:state=connecting"
check "connect:connected survives assembly" \
  "$(events_json "$TMP/e.jsonl" | jq -r 'index("connect:connected") != null')" "true"

# active_device: the device that produced the sound, not merely the selected
# one. A paused frame names no playing device.
check "the playing device is reported" "$(active_device "$TMP/e.jsonl")" "aria.fm (nova)"
cat > "$TMP/paused.jsonl" <<'LOG'
{"at":"t","event":"playback:state","device":"aria.fm (nova)","is_playing":false}
LOG
check "a paused frame does not name a playing device" "$(active_device "$TMP/paused.jsonl")" ""
check "no events -> no device" "$(active_device "$TMP/absent.jsonl")" ""

# ------------------------------------------------- assembly -> verdict ----
# The whole pipeline minus the app, through the run script's OWN assemble_run
# (sourced above): a local reimplementation would hide a renamed field.
assemble() { assemble_run "$1" "$2" "$3" 0 0; }

snapshot() { printf '{"service":"aria.fm","entries":%s,"foreign":[],"total":%s}\n' "$1" "$2"; }

# The run as it is supposed to go.
GOOD="$TMP/good"; mkdir -p "$GOOD"
snapshot '{"spotify":1,"spotify-librespot":1}' 2 > "$GOOD/keyring-before.json"
snapshot '{}' 0                                 > "$GOOD/keyring-after-clear.json"
snapshot '{"spotify":1,"spotify-librespot":1}' 2 > "$GOOD/keyring-after-signin.json"
snapshot '{"spotify":1,"spotify-librespot":1}' 2 > "$GOOD/keyring-after-restart.json"
cp "$TMP/good.log" "$GOOD/signin.log"; : > "$GOOD/restart.log"
printf '8888\n5588\n' > "$GOOD/signin.ports"; : > "$GOOD/restart.ports"
cp "$TMP/e.jsonl" "$GOOD/signin.events.jsonl"
cat > "$GOOD/restart.events.jsonl" <<'LOG'
{"at":"t","event":"session:state","state":"connecting"}
{"at":"t","event":"connect:connected"}
{"at":"t","event":"playback:state","device":"aria.fm (nova)","is_playing":true}
LOG

# The playback events are librespot's own (app/librespot_events.go) and need
# the second grant; P2 requires them, not a playback:state frame alone.
assemble "$GOOD" "/home/k/Videos/c2.mp4" "aria.fm (nova)" > "$TMP/good.run.json"
"$BIN" verdict -in "$TMP/good.run.json" > "$TMP/good.verdict" 2>&1
check "the intended run passes every clause" "$?" "0"

# THE RUN THIS SCRIPT EXISTS TO CATCH: grant 1 only. The library loads and
# App.IsSignedIn() is true (it checks only the Web API grant), but the user
# closed the browser on the second consent.
BAD="$TMP/impostor"; mkdir -p "$BAD"
snapshot '{"spotify":1,"spotify-librespot":1}' 2 > "$BAD/keyring-before.json"
snapshot '{}' 0                                 > "$BAD/keyring-after-clear.json"
snapshot '{"spotify":1}' 1                      > "$BAD/keyring-after-signin.json"
snapshot '{"spotify":1}' 1                      > "$BAD/keyring-after-restart.json"
printf '2026/09/18 14:02:20 aria.fm: SignIn: first consent done, opening the next\n' > "$BAD/signin.log"
printf '2026/09/18 14:09:02 aria.fm: startSession: no librespot grant yet — opening consent\n' > "$BAD/restart.log"
printf '8888\n' > "$BAD/signin.ports"
printf '5588\n' > "$BAD/restart.ports"
printf '{"at":"t","event":"session:state","state":"connecting"}\n' > "$BAD/signin.events.jsonl"
printf '{"at":"t","event":"session:state","state":"connecting"}\n' > "$BAD/restart.events.jsonl"
assemble "$BAD" "/home/k/Videos/c2.mp4" "aria.fm (nova)" > "$TMP/bad.run.json"
"$BIN" verdict -in "$TMP/bad.run.json" > "$TMP/bad.verdict" 2>&1
check "a grant-1-only run is rejected" "$?" "1"
for clause in D1 D2 D3 C2 P2; do
  if grep -qE "^$clause +FAIL" "$TMP/bad.verdict"; then
    ok "clause $clause fails on a grant-1-only run"
  else
    bad "clause $clause fails on a grant-1-only run" "$(cat "$TMP/bad.verdict")"
  fi
done

# The subtler one: everything above, plus the user pressed play on their
# phone, so the recording shows and sounds like a finished run.
PHONE="$TMP/phone"; cp -r "$BAD" "$PHONE"
printf '{"at":"t","event":"playback:state","device":"Kaylin'"'"'s Phone","is_playing":true}\n' \
  >> "$PHONE/signin.events.jsonl"
assemble "$PHONE" "/home/k/Videos/c2.mp4" "aria.fm (nova)" > "$TMP/phone.run.json"
"$BIN" verdict -in "$TMP/phone.run.json" > "$TMP/phone.verdict" 2>&1
check "a track playing on another device is rejected" "$?" "1"
grep -q "Kaylin's Phone" "$TMP/phone.verdict" \
  && ok "the verdict names the device it rejected" \
  || bad "the verdict names the device it rejected" "$(cat "$TMP/phone.verdict")"

# The duplicate trap, assembled end to end: the clear left a shadow item, so
# the run did not start from nothing even though the app reports itself
# signed out.
SHADOW="$TMP/shadow"; cp -r "$GOOD" "$SHADOW"
printf '{"service":"aria.fm","entries":{"spotify":1},"foreign":["spotify"],"total":1}\n' \
  > "$SHADOW/keyring-after-clear.json"
assemble "$SHADOW" "/home/k/Videos/c2.mp4" "aria.fm (nova)" > "$TMP/shadow.run.json"
"$BIN" verdict -in "$TMP/shadow.run.json" > "$TMP/shadow.verdict" 2>&1
check "a clear that left a shadow entry is rejected" "$?" "1"
grep -qE "^P1 +FAIL" "$TMP/shadow.verdict" \
  && ok "P1 is the clause that fails on a shadowed clear" \
  || bad "P1 is the clause that fails on a shadowed clear" "$(cat "$TMP/shadow.verdict")"

# --no-record is for rehearsing the mechanics, and an artifact without a
# recording must never read as a satisfied contract.
NOREC="$TMP/norec"; cp -r "$GOOD" "$NOREC"
assemble "$NOREC" "" "aria.fm (nova)" > "$TMP/norec.run.json"
"$BIN" verdict -in "$TMP/norec.run.json" > "$TMP/norec.verdict" 2>&1
check "a run with no recording is rejected" "$?" "1"

echo
if [ "$fail" -eq 0 ]; then
  echo "$pass check(s) passed."
  exit 0
fi
echo "$fail of $((pass + fail)) check(s) failed."
exit 1
