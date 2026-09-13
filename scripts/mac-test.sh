#!/usr/bin/env bash
# Drive the Mac through the darwin P0 smoke set (aria.fm-tkl,
# macos-support-plan §4.2) from the linux host, over ssh. This is the
# release-gate half of the darwin test strategy (§4.5): merge-time
# protection is linux CI only (P0-1 cross-compile gates); everything that
# needs a real darwin kernel — go test, dlopen, CoreAudio, hdiutil — runs
# here.
#
# It used to target a disposable OSX-KVM VM. There is no VM: the Mac is the
# darwin host and always was, and it is where every dmg is cut.
#
# IT SYNCS INTO ITS OWN DIRECTORY, and that is not a detail. ~/Projects/aria.fm
# on that machine is a working dmg workspace — normally on a detached HEAD at
# the tag being cut, with local edits and a stash. This script rsyncs
# --delete, so pointing it there would destroy someone's work in progress. The
# scratch path below belongs to the harness alone (aria.fm-c0s3).
#
# Usage: scripts/mac-test.sh [path-to-dmg]
#   without a dmg — source-tree P0 set (P0-2/3/4/7)
#   with a dmg    — additionally scp it in and run the in-guest packaging
#                   subset of P0-6 (mount, sidecar executable). The host-side
#                   P0-6 pieces (mac check-asar, ISA gate) run in
#                   package-electron.sh / fetch-librespot-ffi.sh at build time.
#
# Host expectations: ssh key auth on :2222, Xcode CLT installed, toolchains
# under ~/toolchain/{go,node} or homebrew, and bun in the default location.
# No librespot-ffi checkout is needed — the pinned cdylib is downloaded.
# shellcheck disable=SC2016  # guest snippets are single-quoted on purpose:
# their $-expressions must expand on the VM, not on the host.
set -euo pipefail
cd "$(dirname "$0")/.."

DMG="${1:-}"
if [ -n "$DMG" ] && [ ! -f "$DMG" ]; then
  echo "error: dmg not found: ${DMG}" >&2
  exit 2
fi

# MAC_HOST/MAC_PORT override for a different darwin host; VM_HOST/VM_PORT are
# still honoured so an existing invocation does not silently change target.
MAC_HOST="${MAC_HOST:-${VM_HOST:-macbook.local}}"
MAC_PORT="${MAC_PORT:-${VM_PORT:-2222}}"

# The harness's own tree. Never ~/Projects/aria.fm — see the header.
REMOTE_DIR="${MAC_REMOTE_DIR:-src/aria.fm-p0gate}"

# Every guest command runs under bash -s (the guest login shell is zsh) with
# the pinned toolchain PATH and the same strict mode as this script.
# REMOTE_DIR is injected here rather than interpolated into each snippet:
# guest commands are single-quoted so their $-expressions expand on the Mac,
# which means a host-side variable has to arrive as part of the environment.
GUEST_PREAMBLE="export PATH=\"\$HOME/toolchain/go/bin:\$HOME/toolchain/node/bin:\$HOME/.bun/bin:\$HOME/.cargo/bin:/opt/homebrew/bin:\$PATH\"; REMOTE_DIR=${REMOTE_DIR}; set -euo pipefail"
run_guest() {
  printf '%s\n' "$GUEST_PREAMBLE" "$1" |
    ssh -o BatchMode=yes -p "$MAC_PORT" "$MAC_HOST" bash -s
}

# P0 result table. WARN/SKIP/TODO rows never fail the run; FAIL rows do.
ROWS=()
FAILED=0
record() { # id status description
  ROWS+=("$1|$2|$3")
  if [ "$2" = "FAIL" ]; then FAILED=1; fi
}

echo "==> preflight: ssh + Xcode CLT"
if ! ssh -o BatchMode=yes -o ConnectTimeout=5 -p "$MAC_PORT" "$MAC_HOST" true 2>/dev/null; then
  echo "error: cannot reach the Mac (${MAC_HOST}, port ${MAC_PORT}) — is it awake and on the network?" >&2
  exit 1
fi
if ! run_guest 'xcode-select -p >/dev/null 2>&1'; then
  echo "error: Xcode Command Line Tools missing in the guest (xcode-select -p failed)." >&2
  echo "       CLT is required (cargo link step, system headers): run xcode-select --install in the VM." >&2
  exit 1
fi

echo "==> rsync repo -> ${MAC_HOST}:~/${REMOTE_DIR}"
run_guest 'mkdir -p ~/"$REMOTE_DIR"'
rsync -az --delete -e "ssh -o BatchMode=yes -p ${MAC_PORT}" \
  --exclude node_modules --exclude dist --exclude build/bin \
  --exclude target --exclude .task \
  ./ "${MAC_HOST}:${REMOTE_DIR}/"

echo "==> stage librespot-ffi dylib (pinned published build for this host arch)"
# Downloads the pinned cdylib rather than compiling one. The VM-era version of
# this step required a librespot-ffi checkout and ran `cargo build --release`,
# because that VM had to produce its own artifact with the rustup-pinned
# toolchain. On a real Mac the published dylib IS the artifact releases embed,
# and fetch-librespot-ffi.sh defaults to the HOST arch on macOS — so this
# stages an arm64 dylib on Apple Silicon without a multi-minute Rust build on
# someone's laptop. It still goes through fetch-librespot-ffi.sh, so the
# Mach-O ISA gate (D3) stays structurally unskippable.
#
# To test a local FFI build instead, export LIBRESPOT_FFI_LIB=/path/to/dylib
# before running this; the fetch script stages that in place of the download.
if ! run_guest '
cd ~/"$REMOTE_DIR"
bash scripts/fetch-librespot-ffi.sh darwin
'; then
  echo "error: dylib staging failed — every P0 below depends on it, aborting" >&2
  exit 1
fi

echo "==> P0-2: go test ./..."
if run_guest 'cd ~/"$REMOTE_DIR" && go test ./...'; then
  record P0-2 PASS "go test ./... (incl. darwin-gated tests)"
else
  record P0-2 FAIL "go test ./..."
fi

echo "==> P0-3: ffi-smoke (dlopen, symbols, version pin)"
if run_guest 'cd ~/"$REMOTE_DIR" && go run ./cmd/ffi-smoke'; then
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
cd ~/"$REMOTE_DIR"
# The binaries are invoked directly rather than through `bun run build`.
# bun prepends node_modules/.bin for the script it runs, but this Mac resolves
# a nix bash that rebuilds PATH, and the injected entry does not survive it —
# the build died with "tsc: command not found" while tsc sat in node_modules.
( cd frontend && bun install --frozen-lockfile && ./node_modules/.bin/tsc && ./node_modules/.bin/vite build )
rm -rf internal/webui/dist && cp -r frontend/dist internal/webui/dist
if command -v task >/dev/null; then
  # task darwin:build re-runs librespot:stage, and each run_guest is a fresh
  # ssh session, so the restage happens again here. It now goes to the
  # registry like the first one did: darwin artifacts ARE published, which is
  # what the comment that used to sit here predated.
  #
  # What was here instead: an export of LIBRESPOT_FFI_LIB pointing at
  # ~/src/librespot-ffi/target/release — a path that exists on no machine any
  # more. fetch-librespot-ffi.sh honours that variable over the download, so
  # the restage announced "staging local cdylib", found nothing, and failed
  # the sidecar build. The whole gate reported P0-4 FAIL for a stale path in
  # its own harness rather than anything about darwin.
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
cd ~/"$REMOTE_DIR"
LOG=/tmp/aria-server-p04.log
if curl -fsS -o /dev/null http://127.0.0.1:34115/health 2>/dev/null; then
  echo "error: something already serves :34115/health — kill the orphan first" >&2
  exit 1
fi
./build/bin/aria-server >"$LOG" 2>&1 &
PID=$!
# 45s, not 15. Measured, not padded: audio.New() costs 15.1s in an ssh
# session on this Mac and 7.4ms on a desktop, because oto/CoreAudio waits out
# a timeout when there is no audio session to attach to. It sits ahead of the
# listener in cmd/aria-server, so a healthy server here answers at ~16s.
#
# The ceiling still means something — it catches a server that never binds at
# all, which is what this row is for. It is not licence to be slow: if this
# ever needs raising again, measure first and say what the number is.
ok=0
for _ in {1..45}; do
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
  echo "error: no /health 200 within 45s; log tail:" >&2
  tail -20 "$LOG" >&2
  exit 1
fi
'; then
    record P0-4 PASS "production aria-server boot -> /health 200 <= 45s, no panic"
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
# Two assumptions the original TODO carried, both wrong when finally measured
# on a real darwin host (macOS 26.5, Apple Silicon, 2026-09-13):
#
#   1. "It cannot run from an ssh-only session." It can. A plain ssh run
#      opened a window and passed, as long as the user is logged in
#      graphically. `launchctl asuser` is NOT the answer — it needs root and
#      fails with "Could not switch to audit session: Operation not
#      permitted" for an ordinary user.
#   2. That `npm ci` leaves a usable Electron. It does not: this npm blocks
#      postinstall, and running install.js by hand still produced a 236K stub
#      of an .app whose framework was missing — while the cached zip was
#      intact. Extracting that zip directly is what produced a working
#      binary, so the harness does it rather than trusting the installer.
# NOT `if !`. The first version of this row inherited a `!` from the branch it
# replaced and recorded PASS when the specs FAILED — a row reporting green over
# a red run, which is the exact thing this row was written to stop. Caught by
# reading the transcript against the table rather than trusting the table.
if run_guest "
cd ~/"$REMOTE_DIR"
( cd electron && npm ci >/dev/null 2>&1 || true )
ELECTRON_PKG=electron/node_modules/electron
node \$ELECTRON_PKG/install.js >/dev/null 2>&1 || true
# A complete .app carries its framework; a stub does not. If the installer
# produced one, extract the cached download over it.
if [ ! -d \"\$ELECTRON_PKG/dist/Electron.app/Contents/Frameworks/Electron Framework.framework\" ]; then
  ZIP=\$(ls -1 \"\$HOME/Library/Caches/electron/\"electron-v*-darwin-*.zip 2>/dev/null | head -1)
  if [ -z \"\$ZIP\" ]; then
    echo 'no electron binary and no cached download to extract' >&2
    exit 1
  fi
  rm -rf \"\$ELECTRON_PKG/dist\" && mkdir -p \"\$ELECTRON_PKG/dist\"
  unzip -q \"\$ZIP\" -d \"\$ELECTRON_PKG/dist\"
fi
cd frontend && bun run test:shell
"; then
  record P0-5 PASS "Electron shell E2E (window, preload bridge, port released)"
else
  record P0-5 FAIL "Electron shell E2E"
fi

# TODO(aria.fm-ev7): the P1 credentialed set (ffi-smoke -play, keyring
# roundtrip — R3) needs the dedicated test keychain unlocked here first;
# wire `security unlock-keychain` in when P1 lands in this harness.

echo "==> P0-7: audio-smoke (oto/AudioQueue API path)"
# A pass means "the oto/CoreAudio API path works", never "audio quality OK"
# (plan R4), so a non-zero exit is an API-path regression and the P0 table
# requires exit 0.
#
# The hang guard was tone duration + 2s, written for a VM with a virtual HDA
# device. Over ssh on a real Mac the constructor alone takes 15.1s — measured,
# and 7.4ms on a desktop — so a 1-second tone finished well past the guard and
# this row reported a hang that was really an init cost. Ceiling is now the
# tone plus 30s.
# And it cannot be validated over ssh at all, which is the honest state of
# this row rather than a timeout to tune. Measured: the tone starts ("Playing
# 1.00s of 440 Hz") and the process never finishes, because an ssh session has
# no audio session to play into — CoreAudio accepts the samples and never
# drains. Same shape as the sink-less virtual device the VM used to show.
#
# So this row SKIPs when the harness is driving over ssh, and says what is
# therefore unproven. It is not a pass: the oto/CoreAudio path is NOT covered
# by this gate.
#
# And running THIS SCRIPT on the Mac does not help either — run_guest always
# goes over ssh, so the guest command lands in an ssh session no matter where
# the script itself was started. The check has to be run directly, in a real
# terminal on that machine:
#
#     cd <checkout> && go run ./cmd/audio-smoke -seconds 1
#
# It plays a one-second tone and should exit promptly; sitting there after the
# tone is the failure this row is looking for. Reported as a gap rather than
# hidden, because a green table quietly containing an unrun audio check is the
# thing this gate exists to stop being.
if run_guest 'test -z "${SSH_CONNECTION:-}"'; then
  AUDIO_LOCAL=1
else
  AUDIO_LOCAL=0
fi
if [ "$AUDIO_LOCAL" != 1 ]; then
  record P0-7 SKIP "audio path UNPROVEN: no audio session over ssh (tone starts, never drains) — on the Mac run: go run ./cmd/audio-smoke -seconds 1"
elif run_guest '
cd ~/"$REMOTE_DIR"
go build -o /tmp/audio-smoke ./cmd/audio-smoke
/tmp/audio-smoke -seconds 1 &
PID=$!
for _ in {1..31}; do
  sleep 1
  kill -0 "$PID" 2>/dev/null || break
done
if kill -0 "$PID" 2>/dev/null; then
  kill -9 "$PID" 2>/dev/null || true
  echo "error: audio-smoke still running 30s past its tone" >&2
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
  scp -o BatchMode=yes -P "$MAC_PORT" "$DMG" "${MAC_HOST}:/tmp/aria-test.dmg"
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
