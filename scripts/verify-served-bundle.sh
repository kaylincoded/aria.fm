#!/usr/bin/env bash
# verify-served-bundle.sh — is the bundle on disk the bundle being served?
#
# Production builds go:embed frontend/dist into the Go binary. So a green
# `bun run build` proves a bundle was produced, and proves nothing at all about
# what the running server hands a browser: an older binary serves an older
# embedded copy quite happily, and the build log looks identical either way.
# This is the project's own rule ("a build log is not evidence the new bundle
# is being served; the served hash is") turned into a command (aria.fm-bym7).
#
# Vite content-hashes asset filenames, so the name IS the identity. Comparing
# the asset names the served index references against the ones in
# frontend/dist/assets is stronger than hashing index.html itself, which a
# server is free to rewrite.
#
# Usage: scripts/verify-served-bundle.sh [origin]        default http://127.0.0.1:34115
#        scripts/verify-served-bundle.sh [origin] --quiet

set -uo pipefail
cd "$(dirname "$0")/.."

ORIGIN="${1:-http://127.0.0.1:34115}"
QUIET="${2:-}"
DIST="frontend/dist"

say() { [ "$QUIET" = "--quiet" ] || printf '%s\n' "$*"; }

command -v curl >/dev/null || { echo "missing curl" >&2; exit 2; }

if [ ! -d "$DIST/assets" ]; then
  echo "FAIL  $DIST/assets does not exist — nothing to compare against." >&2
  echo "      Run: (cd frontend && bun run build)" >&2
  exit 2
fi

index=$(curl -fsS --max-time 10 "$ORIGIN/" 2>/dev/null)
if [ -z "$index" ]; then
  echo "FAIL  no index.html served at $ORIGIN/ — is the server running?" >&2
  exit 2
fi

# Every /assets/<name> the served document references.
mapfile -t served < <(printf '%s' "$index" |
  grep -oE '/assets/[A-Za-z0-9._-]+' | sed 's|/assets/||' | sort -u)

if [ "${#served[@]}" -eq 0 ]; then
  echo "FAIL  the served index references no /assets/ files at all." >&2
  echo "      Either the server is not serving the app, or the bundle shape changed" >&2
  echo "      and this check needs updating — do not treat this as a pass." >&2
  exit 1
fi

say "origin:  $ORIGIN"
say "on disk: $DIST/assets"
say

fail=0
for name in "${served[@]}"; do
  if [ -f "$DIST/assets/$name" ]; then
    say "ok    $name"
  else
    say "FAIL  $name  served, but not in $DIST/assets"
    fail=1
  fi
done

say
if [ "$fail" -eq 0 ]; then
  say "${#served[@]} served asset(s) all present on disk — the served bundle is this build."
else
  cat >&2 <<'MSG'

The running server is serving a bundle that is not the one on disk.

For a production binary that means the frontend was rebuilt but the Go binary
was not, so it is still serving its embedded copy. Rebuild in this order:

  (cd frontend && bun run build)
  rm -rf internal/webui/dist && cp -r frontend/dist internal/webui/dist
  go build -tags production -o build/bin/aria-server ./cmd/aria-server

then re-run this check. A passing `bun run build` on its own does not settle it.
MSG
fi
exit "$fail"
