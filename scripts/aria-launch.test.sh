#!/usr/bin/env bash
# aria-launch.test.sh — does Ctrl+C reach only the main process?
#
# A terminal's Ctrl+C is SIGINT to its whole foreground process group. Run
# bare, aria-shell's Chromium helpers get it too and die mid-shutdown, and the
# main process dumps core on a failed CHECK (aria.fm-noqj). The launcher must
# keep the helpers out of that group and forward the signal to the main
# process alone.
#
# The fake aria-shell is a node process that spawns a helper the way Chromium
# does (fork/exec, inheriting the group) and records which of them saw SIGINT.
# The control case runs it bare, so the test shows the helper DOES get hit
# without the launcher; a test that only ever passes proves nothing.

set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
LAUNCHER="$PWD/packaging/linux/aria-launch"

pass=0; fail=0
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

APP="$TMP/app"
mkdir -p "$APP"
cp "$LAUNCHER" "$APP/aria-launch"
cat > "$APP/aria-shell" <<'FAKE'
#!/usr/bin/env node
const fs = require('fs');
const { spawn } = require('child_process');
const log = (m) => fs.appendFileSync(process.env.LOG, m + '\n');
const helper = spawn(process.execPath, ['-e', `
  const fs = require('fs');
  process.on('SIGINT', () => { fs.appendFileSync(process.env.LOG, 'helper-int\\n'); process.exit(1); });
  process.on('SIGTERM', () => process.exit(0));
  fs.appendFileSync(process.env.LOG, 'helper-ready\\n');
  setInterval(() => {}, 1000);
`], { stdio: 'ignore' });
process.on('SIGINT', () => {
  log('main-int');
  helper.kill('SIGTERM');
  helper.on('exit', () => process.exit(7));
});
log('main-ready');
if (process.env.FAKE_EXIT) process.exit(Number(process.env.FAKE_EXIT));
setInterval(() => {}, 1000);
FAKE
chmod +x "$APP/aria-launch" "$APP/aria-shell"

check() {
  if [ "$2" = "$3" ]; then pass=$((pass + 1)); echo "ok   $1"
  else fail=$((fail + 1)); echo "FAIL $1: want '$3', got '$2'"; fi
}

has() { grep -qx "$1" "$LOG" && echo yes || echo no; }

# Start $1 as its own process group (standing in for a terminal's foreground
# group), wait until main and helper are up, then Ctrl+C the whole group.
ctrl_c() {
  LOG="$TMP/$2.log"; : > "$LOG"; export LOG
  set -m
  "$1" &
  local pgid=$!
  set +m
  for _ in $(seq 50); do
    grep -q helper-ready "$LOG" 2>/dev/null && grep -q main-ready "$LOG" && break
    sleep 0.1
  done
  kill -INT -- "-$pgid"
  wait "$pgid"
  status=$?
}

ctrl_c "$APP/aria-shell" bare
check "control: bare, the helper gets Ctrl+C" "$(has helper-int)" yes

ctrl_c "$APP/aria-launch" launched
check "launched: main gets SIGINT" "$(has main-int)" yes
check "launched: helper does not" "$(has helper-int)" no
check "launched: exit status is the app's" "$status" 7

LOG="$TMP/exit.log"; : > "$LOG"; export LOG
FAKE_EXIT=3 "$APP/aria-launch"
check "an app exit status passes through" "$?" 3

echo "--- $pass passed, $fail failed"
[ "$fail" -eq 0 ]
