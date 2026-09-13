#!/usr/bin/env bash
# check-frontend-contract.sh — relate the two sides of the frontend↔Go seam
# that nothing else relates, and refuse a test suite that carries unexecuted
# specs.
#
# The RPC-name half of this check lives in Go, as
# TestFrontendRPCNamesAreRegistered in cmd/aria-server — it needs reflection
# over *app.App to know what registerAPI would mount. This script covers the
# two halves that reflection cannot see:
#
#   1. WebSocket topics. frontend subscribes with Events.On("topic"); Go emits
#      by assigning a name and broadcasting it. A topic the frontend listens
#      for that Go never names is a handler that can never fire.
#   2. Skipped specs. A suite that goes green while carrying test.skip is the
#      vm-mac-test.sh P0-5 pattern — a gate that reports without executing.
#
# aria.fm-m93d. Exits non-zero on any failure; prints every finding.

set -uo pipefail
cd "$(dirname "$0")/.."

fail=0
note() { printf '%s\n' "$*"; }
bad()  { printf 'FAIL  %s\n' "$*"; fail=1; }
ok()   { printf 'ok    %s\n' "$*"; }

# ---------------------------------------------------------------- ws topics

mapfile -t subscribed < <(
  grep -rhoE 'Events\.On\(\s*"[a-z:]+"' frontend/src 2>/dev/null |
    sed 's/.*"\(.*\)"/\1/' | sort -u
)

if [ "${#subscribed[@]}" -eq 0 ]; then
  bad "found no Events.On subscriptions at all — the scan is broken, and a broken scan passes vacuously"
else
  missing=()
  for topic in "${subscribed[@]}"; do
    # Go names a topic as a plain string literal, sometimes at the emit call
    # and sometimes by assigning it first, so match the literal anywhere in
    # non-test Go source rather than only at a call site.
    if ! grep -rqF "\"$topic\"" --include='*.go' app/ internal/ cmd/ \
         --exclude='*_test.go' 2>/dev/null; then
      missing+=("$topic")
    fi
  done
  if [ "${#missing[@]}" -gt 0 ]; then
    bad "frontend subscribes to ${#missing[@]} topic(s) no Go source names: ${missing[*]}"
    note "      Each is a handler that can never fire."
  else
    ok "all ${#subscribed[@]} subscribed WebSocket topics are named in Go"
  fi
fi

# Informational only: Go may legitimately emit something no view listens for.
mapfile -t emitted < <(
  grep -rhoE '(emitEvent|Emit)\(\s*"[a-z:]+"' app/ internal/ cmd/ --include='*.go' 2>/dev/null |
    sed 's/.*"\(.*\)"/\1/' | sort -u
)
for topic in "${emitted[@]:-}"; do
  [ -n "$topic" ] || continue
  if ! printf '%s\n' "${subscribed[@]}" | grep -qxF "$topic"; then
    note "note  Go emits \"$topic\" and no frontend view subscribes to it"
  fi
done

# ------------------------------------------------------------ skipped specs

# electron/ is in here too: its suite is node --test, which has its own
# test.skip and test.only, and a shell test that reports without executing is
# the same lie as a frontend one (aria.fm-8w2r).
mapfile -t specs < <(
  find frontend e2e electron -path '*/node_modules' -prune -o \
    \( -name '*.test.ts' -o -name '*.test.tsx' -o -name '*.spec.ts' -o -name '*.spec.tsx' \
       -o -name '*.test.js' -o -name '*.test.mjs' \) \
    -print 2>/dev/null
)

if [ "${#specs[@]}" -eq 0 ]; then
  note "note  no frontend spec files exist yet (w1-frontend-proof-03/-04 add them)"
else
  # .todo joins skip/only/fixme: it registers a name and runs nothing, which
  # is indistinguishable from coverage in a summary line.
  skipped=$(grep -nE '\b(test|it|describe)\.(skip|only|fixme|todo)\b|\bx(it|describe)\(' "${specs[@]}" 2>/dev/null || true)
  if [ -n "$skipped" ]; then
    bad "committed specs carry skipped or focused tests:"
    printf '%s\n' "$skipped" | sed 's/^/        /'
    note "      A suite that passes while carrying these reports without executing."
  else
    ok "no skipped or focused tests in ${#specs[@]} spec file(s)"
  fi

  # ------------------------------------------------- mobile claims ----
  # The harness runs desktop Chromium and nothing else. Chromium's mobile
  # emulation has already produced a false pass on this project — layout that
  # was broken on real iOS — and there is no WebKit on the machine this is
  # developed on. A device descriptor is a viewport and a user-agent string.
  #
  # The failure mode is quiet and one line long: Playwright makes
  # `test.use({ ...devices['iPhone 15'] })` trivial, and from then on a green
  # pipeline claims device coverage nobody can support. Catch it at the
  # commit rather than in a conversation about what CI "showed"
  # (aria.fm-s048).
  mobile=$(grep -nE "devices\[['\"](iPhone|iPad|Pixel|Galaxy|Nexus|Moto|Desktop Safari)" "${specs[@]}" 2>/dev/null || true)
  mobile+=$(grep -nE "isMobile: *true|hasTouch: *true" "${specs[@]}" 2>/dev/null || true)
  if [ -n "$mobile" ]; then
    bad "committed specs emulate a mobile device:"
    printf '%s\n' "$mobile" | sed 's/^/        /'
    note "      Chromium emulation is not a device and not a rendering engine."
    note "      Only a real phone settles a mobile question here — see frontend/e2e/README.md."
  else
    ok "no spec claims mobile coverage by emulation"
  fi
fi

# ---------------------------------------------------------------- hardcoded

# scripts/vm-mac-test.sh P0-5 used to be a checklist row that reported pass
# without running anything (aria.fm-c0s3 replaced it with a real run). Keep
# naming that shape if it ever comes back — in this row or any other.
todo_rows=$(grep -nE 'record +P[0-9]+-[0-9]+ +TODO' scripts/vm-mac-test.sh 2>/dev/null || true)
if [ -n "$todo_rows" ]; then
  bad "vm-mac-test.sh has rows that report without executing:"
  printf '%s\n' "$todo_rows" | sed 's/^/        /'
  note "      A TODO row contributes a green square to a release gate and runs nothing."
else
  ok "no vm-mac-test.sh rows report without executing"
fi

exit "$fail"
