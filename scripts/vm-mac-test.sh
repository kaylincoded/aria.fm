#!/usr/bin/env bash
# Drive the macOS test VM through the darwin P0 smoke set (aria.fm-tkl,
# macos-support-plan §4.2) from the linux host, over ssh. This is the
# release-gate half of the darwin test strategy (§4.5): merge-time
# protection is linux CI only (P0-1 cross-compile gates); everything that
# needs a real darwin kernel — go test, dlopen, CoreAudio, hdiutil — runs
# here against the VM.
#
# Usage: scripts/vm-mac-test.sh [path-to-dmg]
#   without a dmg — source-tree P0 set (P0-2/3/4/7)
#   with a dmg    — additionally scp it in and run the in-guest packaging
#                   subset of P0-6 (mount, sidecar executable). The host-side
#                   P0-6 pieces (mac check-asar, ISA gate) run in
#                   package-electron.sh / fetch-librespot-ffi.sh at build time.
#
# Guest expectations: ssh key auth on :2222, Xcode CLT installed, toolchains
# under ~/toolchain/{go,node}, bun and rustup in the default locations, and a
# librespot-ffi checkout at ~/src/librespot-ffi (built on demand).
# shellcheck disable=SC2016  # guest snippets are single-quoted on purpose:
# their $-expressions must expand on the VM, not on the host.
set -euo pipefail
cd "$(dirname "$0")/.."

DMG="${1:-}"
if [ -n "$DMG" ] && [ ! -f "$DMG" ]; then
  echo "error: dmg not found: ${DMG}" >&2
  exit 2
fi

VM_HOST="${VM_HOST:-kaylin@localhost}"
VM_PORT="${VM_PORT:-2222}"

# Every guest command runs under bash -s (the guest login shell is zsh) with
# the pinned toolchain PATH and the same strict mode as this script.
GUEST_PREAMBLE='export PATH="$HOME/toolchain/go/bin:$HOME/toolchain/node/bin:$HOME/.bun/bin:$HOME/.cargo/bin:$PATH"; set -euo pipefail'
run_guest() {
  printf '%s\n' "$GUEST_PREAMBLE" "$1" |
    ssh -o BatchMode=yes -p "$VM_PORT" "$VM_HOST" bash -s
}

# P0 result table. WARN/SKIP/TODO rows never fail the run; FAIL rows do.
ROWS=()
FAILED=0
record() { # id status description
  ROWS+=("$1|$2|$3")
  if [ "$2" = "FAIL" ]; then FAILED=1; fi
}

echo "==> preflight: ssh + Xcode CLT"
if ! ssh -o BatchMode=yes -o ConnectTimeout=5 -p "$VM_PORT" "$VM_HOST" true 2>/dev/null; then
  echo "error: cannot reach the macOS VM (${VM_HOST}, port ${VM_PORT}) — is it running?" >&2
  exit 1
fi
if ! run_guest 'xcode-select -p >/dev/null 2>&1'; then
  echo "error: Xcode Command Line Tools missing in the guest (xcode-select -p failed)." >&2
  echo "       CLT is required (cargo link step, system headers): run xcode-select --install in the VM." >&2
  exit 1
fi

echo "==> rsync repo -> guest ~/src/aria.fm"
run_guest 'mkdir -p ~/src'
rsync -az --delete -e "ssh -o BatchMode=yes -p ${VM_PORT}" \
  --exclude node_modules --exclude dist --exclude build/bin \
  --exclude target --exclude .task \
  ./ "${VM_HOST}:src/aria.fm/"

echo "==> stage librespot-ffi dylib (D2: VM-built with the rustup-pinned toolchain)"
# rust-toolchain.toml in the ffi checkout pins the toolchain, so a plain
# cargo build cannot pick up a distro std (aria.fm-783 class). The staged
# dylib goes through fetch-librespot-ffi.sh so the Mach-O ISA gate (D3)
# stays structurally unskippable.
if ! run_guest '
FFI_DIR="$HOME/src/librespot-ffi"
DYLIB="$FFI_DIR/target/release/liblibrespot_ffi.dylib"
if [ ! -f "$DYLIB" ]; then
  if [ ! -d "$FFI_DIR" ]; then
    echo "error: $FFI_DIR missing — clone or rsync the librespot-ffi repo into the guest first" >&2
    exit 1
  fi
  echo "==> dylib absent, building (cargo build --release)"
  ( cd "$FFI_DIR" && cargo build --release )
fi
export LIBRESPOT_FFI_LIB="$DYLIB"
cd ~/src/aria.fm && bash scripts/fetch-librespot-ffi.sh darwin
'; then
  echo "error: dylib staging failed — every P0 below depends on it, aborting" >&2
  exit 1
fi

echo "==> P0-2: go test ./..."
if run_guest 'cd ~/src/aria.fm && go test ./...'; then
  record P0-2 PASS "go test ./... (incl. darwin-gated tests)"
else
  record P0-2 FAIL "go test ./..."
fi

echo "==> P0-3: ffi-smoke (dlopen, symbols, version pin)"
if run_guest 'cd ~/src/aria.fm && go run ./cmd/ffi-smoke'; then
  record P0-3 PASS "ffi-smoke: locate -> dlopen -> symbols -> version"
else
  record P0-3 FAIL "ffi-smoke"
fi

echo "==> build production sidecar"
# rsync excludes dist, so the frontend go:embed dir (internal/webui/dist)
# must be restaged in the guest before a -tags production build — same copy
# package-electron.sh does host-side.
BUILD_OK=1
if ! run_guest '
cd ~/src/aria.fm
( cd frontend && bun install --frozen-lockfile && bun run build )
rm -rf internal/webui/dist && cp -r frontend/dist internal/webui/dist
if command -v task >/dev/null; then
  # task darwin:build re-runs librespot:stage, and each run_guest is a fresh
  # ssh session — without LIBRESPOT_FFI_LIB here the restage would hit the
  # registry, which publishes no darwin artifact yet, and fail a build whose
  # dylib is already staged (aria.fm-tkl).
  export LIBRESPOT_FFI_LIB="$HOME/src/librespot-ffi/target/release/liblibrespot_ffi.dylib"
  task darwin:build
else
  GOOS=darwin go build -tags production -ldflags="-s -w" -o build/bin/aria-server ./cmd/aria-server
fi
'; then
  BUILD_OK=0
  record P0-4 FAIL "sidecar build failed — boot not attempted"
fi

if [ "$BUILD_OK" = 1 ]; then
  echo "==> P0-4: boot aria-server, poll /health"
  if run_guest '
cd ~/src/aria.fm
LOG=/tmp/aria-server-p04.log
if curl -fsS -o /dev/null http://127.0.0.1:34115/health 2>/dev/null; then
  echo "error: something already serves :34115/health — kill the orphan first" >&2
  exit 1
fi
./build/bin/aria-server >"$LOG" 2>&1 &
PID=$!
ok=0
for _ in {1..15}; do
  if curl -fsS -o /dev/null http://127.0.0.1:34115/health 2>/dev/null; then ok=1; break; fi
  sleep 1
done
# SIGTERM with a bounded grace period: shutdown can hang in audioPlayer.Close
# when CoreAudio is wedged (aria.fm-pak) — never let a hang block the gate.
kill "$PID" 2>/dev/null || true
term_ok=0
for _ in {1..10}; do
  if ! kill -0 "$PID" 2>/dev/null; then term_ok=1; break; fi
  sleep 1
done
if [ "$term_ok" != 1 ]; then
  echo "warn: SIGTERM shutdown hung >10s, SIGKILLed (aria.fm-pak)" >&2
  kill -9 "$PID" 2>/dev/null || true
fi
wait "$PID" 2>/dev/null || true
if grep -q panic "$LOG"; then
  echo "error: panic in server log:" >&2
  grep -n panic "$LOG" >&2
  exit 1
fi
if [ "$ok" != 1 ]; then
  echo "error: no /health 200 within 15s; log tail:" >&2
  tail -20 "$LOG" >&2
  exit 1
fi
'; then
    record P0-4 PASS "production aria-server boot -> /health 200 <= 15s, no panic"
  else
    record P0-4 FAIL "production aria-server boot/health"
  fi
fi

echo "==> P0-5: Electron shell E2E (frontend/e2e-shell)"
# The SAME specs the linux runner executes (aria.fm-6uaj), run against a
# darwin Electron build. Not a second mac-only harness: two harnesses drift,
# and the point of this row is that mac gets the same assertions rather than
# its own weaker ones.
#
# This row was a hardcoded TODO that reported without executing — the exact
# pattern the delivery audit exists to remove, and one the frontend contract
# check has been naming out loud in every run (aria.fm-c0s3).
#
# Electron needs a WindowServer session and ssh does not have one. `launchctl
# asuser` re-enters the logged-in GUI session's bootstrap namespace, which is
# what makes a window possible from here at all — the VM auto-logs in to the
# desktop, so that session exists. Without it Electron dies on a display it
# cannot open, which would look like a shell bug rather than a harness one.
GUEST_UID=$(run_guest 'id -u' | tr -d '[:space:]')
if ! run_guest "launchctl print gui/${GUEST_UID} >/dev/null 2>&1"; then
  # SKIP, not FAIL: no graphical session is an environment fact, and the row
  # says which one rather than pretending the test passed.
  record P0-5 SKIP "no GUI session in the guest (launchctl gui/${GUEST_UID} absent) — is it logged in to the desktop?"
elif run_guest "
cd ~/src/aria.fm
# electron's postinstall is what fetches the darwin binary; npm ci alone has
# been observed to skip it, leaving no path.txt and a failure that names a
# missing file rather than the shell.
( cd electron && npm ci && node node_modules/electron/install.js )
test -f electron/node_modules/electron/path.txt
launchctl asuser ${GUEST_UID} /bin/bash -lc '
  export PATH=\"\$HOME/toolchain/go/bin:\$HOME/toolchain/node/bin:\$HOME/.bun/bin:\$PATH\"
  cd ~/src/aria.fm/frontend && bun run test:shell
'"; then
  record P0-5 PASS "Electron shell E2E (window, preload bridge, port released)"
else
  record P0-5 FAIL "Electron shell E2E"
fi

# TODO(aria.fm-ev7): the P1 credentialed set (ffi-smoke -play, keyring
# roundtrip — R3) needs the dedicated test keychain unlocked here first;
# wire `security unlock-keychain` in when P1 lands in this harness.

echo "==> P0-7: audio-smoke (oto/AudioQueue API path)"
# VM pass means "the oto/AudioQueue API path works", never "audio quality
# OK" (plan R4). The VM is provisioned with virtual HDA (plan env spec), so
# a non-zero exit is an API-path regression, not a missing device — the P0
# table requires exit 0. Hang guard is tone duration + 2s (P0-7).
if run_guest '
cd ~/src/aria.fm
go build -o /tmp/audio-smoke ./cmd/audio-smoke
/tmp/audio-smoke -seconds 1 &
PID=$!
for _ in {1..3}; do
  sleep 1
  kill -0 "$PID" 2>/dev/null || break
done
if kill -0 "$PID" 2>/dev/null; then
  kill -9 "$PID" 2>/dev/null || true
  echo "error: audio-smoke hung past duration+2s" >&2
  exit 1
fi
wait "$PID"
'; then
  record P0-7 PASS "audio-smoke: oto/CoreAudio path, hang guard"
else
  record P0-7 FAIL "audio-smoke: oto/CoreAudio API path (virtual HDA is provisioned — R4)"
fi

if [ -n "$DMG" ]; then
  echo "==> P0-6 (guest subset): mount dmg, assert sidecar"
  scp -o BatchMode=yes -P "$VM_PORT" "$DMG" "${VM_HOST}:/tmp/aria-test.dmg"
  if run_guest '
MNT="$(mktemp -d /tmp/aria-dmg.XXXXXX)"
hdiutil attach -nobrowse -readonly -mountpoint "$MNT" /tmp/aria-test.dmg >/dev/null
trap "hdiutil detach \"$MNT\" >/dev/null" EXIT
APP="$(echo "$MNT"/*.app)"
if [ ! -d "$APP" ]; then
  echo "error: no .app at dmg root" >&2
  exit 1
fi
BIN="$APP/Contents/Resources/aria-server"
if [ ! -x "$BIN" ]; then
  echo "error: sidecar missing or not executable: $BIN" >&2
  exit 1
fi
echo "==> ok: $BIN"
'; then
    record P0-6 PASS "dmg mounts; Contents/Resources/aria-server executable"
  else
    record P0-6 FAIL "dmg packaging checks"
  fi
else
  record P0-6 SKIP "no dmg argument — packaging checks not run"
fi

echo
echo "==> results"
printf '%-6s %-6s %s\n' "ID" "STATUS" "CASE"
for row in "${ROWS[@]}"; do
  IFS='|' read -r id status desc <<<"$row"
  printf '%-6s %-6s %s\n' "$id" "$status" "$desc"
done
if [ "$FAILED" = 1 ]; then
  echo "==> FAIL: at least one P0 failed" >&2
  exit 1
fi
echo "==> PASS"
