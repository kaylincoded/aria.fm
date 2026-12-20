#!/usr/bin/env bash
# live-proof-run.test.sh — fixture table for the live proof rigs' run
# script (aria.fm-i24e.12).
#
# A real run needs a signed-in account, the shared device, an audio route
# and sometimes root's netcut, so what can go wrong without anyone noticing
# is checked here instead: the lock guard, the argument handling, and the
# replay of every rig's recorded runs, a passing one and a failing one,
# through the same verdicts a real run ends in. The --dry-run rehearsal
# runs too. Nothing here starts the app, cuts the network or moves audio.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
ROOT="$PWD"
SCRIPT="$ROOT/scripts/live-proof-run.sh"
DATA="$ROOT/scripts/testdata/live-proof"

pass=0; fail=0
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT INT TERM

ok()   { pass=$((pass + 1)); printf 'ok    %s\n' "$1"; }
bad()  { fail=$((fail + 1)); printf 'FAIL  %s\n      %s\n' "$1" "${2:-}"; }
check(){ if [ "$2" = "$3" ]; then ok "$1"; else bad "$1" "got '$2', want '$3'"; fi; }
has()  { case "$2" in *"$3"*) ok "$1" ;; *) bad "$1" "no '$3' in: $(printf '%s' "$2" | tail -5)" ;; esac; }

for tool in jq flock go; do
  command -v "$tool" >/dev/null || { echo "$tool is required by this test" >&2; exit 2; }
done
# A fresh build, so the table tests this tree's verdicts.
( cd "$ROOT" && go build -o build/bin/live-proof ./cmd/live-proof ) || { echo "could not build live-proof" >&2; exit 2; }

# ---------------------------------------------------------------- guards ---
out=$(bash "$SCRIPT" 2>&1); rc=$?
check "no rig named is a usage error" "$rc" "2"
out=$(bash "$SCRIPT" sing 2>&1); rc=$?
check "an unknown rig is a usage error" "$rc" "2"
out=$(bash "$SCRIPT" outage --frobnicate 2>&1); rc=$?
check "an unknown flag is a usage error" "$rc" "2"

# The lock guard is red-provable for free: the lock is free right now,
# which is the condition it refuses on.
for rig in outage soak transport cachecap lyrics playshape; do
  out=$(ARIA_LIVE_LOCK="$TMP/free.lock" bash "$SCRIPT" "$rig" --out "$TMP/never-$rig" 2>&1); rc=$?
  check "$rig: refuses when the live lock is not held" "$rc" "2"
  has "$rig: says which lock and how to take it" "$out" "live lock is NOT held"
  [ ! -e "$TMP/never-$rig/rig.jsonl" ] && ok "$rig: wrote nothing before refusing" || bad "$rig: wrote nothing before refusing" "rig.jsonl exists"
done

# ---------------------------------------------------------------- replay ---
for rig in outage soak transport cachecap lyrics playshape; do
  cp -r "$DATA/$rig-pass" "$TMP/$rig-pass"
  out=$(bash "$SCRIPT" "$rig" --replay "$TMP/$rig-pass" 2>&1); rc=$?
  check "$rig: a recorded passing run passes" "$rc" "0"
  has "$rig: says PASS" "$out" "VERDICT: PASS"
  [ -s "$TMP/$rig-pass/verdict.json" ] && ok "$rig: writes verdict.json beside the run" || bad "$rig: writes verdict.json beside the run" "none"

  cp -r "$DATA/$rig-fail" "$TMP/$rig-fail"
  out=$(bash "$SCRIPT" "$rig" --replay "$TMP/$rig-fail" 2>&1); rc=$?
  check "$rig: a recorded failing run fails with 1" "$rc" "1"
  has "$rig: says FAIL" "$out" "VERDICT: FAIL"
done
out=$(bash "$SCRIPT" playshape --replay "$TMP/playshape-fail" 2>&1)
has "playshape: a refused bare list names its status" "$out" "HTTP 403"
out=$(bash "$SCRIPT" soak --replay "$TMP/soak-fail" 2>&1)
has "soak: the swallow is named as such" "$out" "the swallow, observed"
out=$(bash "$SCRIPT" outage --replay "$TMP/nowhere" 2>&1); rc=$?
check "replay of a directory that isn't there is 2" "$rc" "2"
mkdir -p "$TMP/empty"
out=$(bash "$SCRIPT" outage --replay "$TMP/empty" 2>&1); rc=$?
check "replay of a run that never wrote run.json is 2, not a pass" "$rc" "2"
has "and says the run never described itself" "$out" "never got far enough"

# ------------------------------------------------- which stream is ours ---
# scripts/aria-sink-input.py over pactl's JSON. The native app's stream under
# PipeWire's ALSA plugin has no application.process.binary; matching only
# that refused a real transport run while the music played (2026-11-14).
SI="$ROOT/scripts/aria-sink-input.py"
pick() { printf '%s' "$1" | python3 "$SI"; }
check "the native stream under PipeWire's ALSA plugin is found" \
  "$(pick '[{"index":3,"properties":{"application.name":"Firefox"}},{"index":9770,"properties":{"application.name":"PipeWire ALSA [aria-fm]","node.name":"alsa_playback.aria-fm","media.name":"ALSA Playback"}}]')" "9770"
check "by its node name alone" \
  "$(pick '[{"index":5,"properties":{"node.name":"alsa_playback.aria-fm"}}]')" "5"
check "the Electron app's stream still is" \
  "$(pick '[{"index":7,"properties":{"application.process.binary":"aria-fm","application.name":"aria.fm"}}]')" "7"
check "pulseaudio's ALSA plugin's is" \
  "$(pick '[{"index":8,"properties":{"application.name":"ALSA plug-in [aria-fm]","application.process.binary":"aria-fm"}}]')" "8"
check "another program's ALSA stream is not" \
  "$(pick '[{"index":9,"properties":{"application.name":"PipeWire ALSA [aplay]","node.name":"alsa_playback.aplay"}}]')" ""
check "a name that only contains aria-fm is not" \
  "$(pick '[{"index":10,"properties":{"application.name":"PipeWire ALSA [aria-fm-old]","node.name":"alsa_playback.aria-fm-old"}}]')" ""
check "no streams prints nothing" "$(pick '[]')" ""
check "input that isn't JSON prints nothing" "$(pick 'not json')" ""

# The outage rig's default cut reaches the Web API: an ap-only cut leaves
# the polls answering, so the app rightly reports nothing and the verdict
# fails by construction (2026-11-14, a bare `outage` run).
out=$(bash "$SCRIPT" outage --dry-run 2>&1)
has "outage cuts the Web API too unless told otherwise" "$out" "mode all"

# --------------------------------------------------------------- dry run ---
for rig in outage soak transport cachecap lyrics playshape; do
  out=$(bash "$SCRIPT" "$rig" --dry-run 2>&1); rc=$?
  check "$rig: the dry run decides the bundled recording" "$rc" "0"
  has "$rig: and prints the steps first" "$out" "dry run: nothing is started"
done

printf '\n%d passed, %d failed\n' "$pass" "$fail"
[ "$fail" -eq 0 ]
