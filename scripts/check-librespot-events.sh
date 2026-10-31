#!/usr/bin/env bash
# check-librespot-events.sh — relate the FFI event table to its Go binding.
#
# The two lists live in different repositories: LRS_EVENT_* in
# librespot-ffi/src/events.rs, Event* in internal/librespot/bindings.go. A tag
# the Rust side emits and Go never declares is not a build error — it arrives
# at runtime, takes handleLibrespotEvent's unknown branch, and is dropped; an
# unbound CREDENTIALS_STORED once logged a credential in the clear
# (aria.fm-d15g). TestEveryLibrespotConstantIsMapped only sees what Go declares.
#
# Reads the pinned version (librespot-ffi.version) from GitLab, or
# LIBRESPOT_FFI_SRC=/path/to/checkout for local FFI work.
#
# Exits non-zero on any mismatch, and when it cannot read the FFI table.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
# Reads from gitlab.com authenticate when they can (aria.fm-a4dg).
. scripts/gitlab-curl.sh

fail=0
bad() { printf 'FAIL  %s\n' "$*"; fail=1; }
ok()  { printf 'ok    %s\n' "$*"; }

VERSION="$(tr -d '[:space:]' < librespot-ffi.version)"
BINDINGS="internal/librespot/bindings.go"
events_rs="$(mktemp)"
trap 'rm -f "$events_rs"' EXIT

if [ -n "${LIBRESPOT_FFI_SRC:-}" ]; then
  src="${LIBRESPOT_FFI_SRC%/}/src/events.rs"
  if [ ! -f "$src" ]; then
    bad "LIBRESPOT_FFI_SRC=${LIBRESPOT_FFI_SRC} has no src/events.rs"
    exit 1
  fi
  cp "$src" "$events_rs"
  printf 'note  reading the event table from LIBRESPOT_FFI_SRC (%s), not the pinned %s\n' "$src" "$VERSION"
else
  url="https://gitlab.com/api/v4/projects/cmdly%2Flibrespot-ffi/repository/files/src%2Fevents.rs/raw?ref=${VERSION}"
  if ! gitlab_curl -fsSL --retry 2 --max-time 30 "$url" -o "$events_rs"; then
    bad "could not fetch librespot-ffi ${VERSION} src/events.rs from GitLab"
    printf '      Set LIBRESPOT_FFI_SRC=/path/to/librespot-ffi to check against a local checkout.\n'
    exit 1
  fi
fi

# Each table prints "<value> <normalized name>" per line, sorted for comm
# (C locale). Comparing names, not just values, catches swapped numbers.
rust_table() {
  grep -oE '^pub const LRS_EVENT_[A-Z_]+: c_int = [0-9]+;' "$events_rs" |
    sed -E 's/^pub const LRS_EVENT_([A-Z_]+): c_int = ([0-9]+);/\2 \1/' |
    tr 'A-Z' 'a-z' | tr -d '_' | LC_ALL=C sort
}
go_table() {
  grep -oE '^\s*Event[A-Za-z]+\s*=\s*[0-9]+' "$BINDINGS" |
    sed -E 's/^\s*Event([A-Za-z]+)\s*=\s*([0-9]+)/\2 \1/' |
    tr 'A-Z' 'a-z' | LC_ALL=C sort
}

rust="$(rust_table)"
go="$(go_table)"

rust_count=$(printf '%s\n' "$rust" | grep -c . || true)
go_count=$(printf '%s\n' "$go" | grep -c . || true)

# A scan that finds nothing would pass vacuously.
if [ "$rust_count" -lt 10 ]; then
  bad "parsed only ${rust_count} LRS_EVENT_* constants from librespot-ffi ${VERSION} — the scan is broken"
  exit 1
fi
if [ "$go_count" -lt 10 ]; then
  bad "parsed only ${go_count} Event* constants from ${BINDINGS} — the scan is broken"
  exit 1
fi

missing="$(comm -23 <(printf '%s\n' "$rust") <(printf '%s\n' "$go"))"
extra="$(comm -13 <(printf '%s\n' "$rust") <(printf '%s\n' "$go"))"

if [ -n "$missing" ]; then
  bad "librespot-ffi ${VERSION} defines $(printf '%s\n' "$missing" | wc -l) event(s) ${BINDINGS} does not bind:"
  printf '%s\n' "$missing" | sed 's/^/        /'
  printf '      Each arrives as "unknown librespot event" at runtime and is dropped.\n'
fi
if [ -n "$extra" ]; then
  bad "${BINDINGS} binds $(printf '%s\n' "$extra" | wc -l) event(s) librespot-ffi ${VERSION} does not define:"
  printf '%s\n' "$extra" | sed 's/^/        /'
  printf '      Either the pin moved under a binding, or a tag is bound to the wrong number.\n'
fi
if [ -z "$missing" ] && [ -z "$extra" ]; then
  ok "all ${rust_count} librespot-ffi ${VERSION} event tags are bound in Go, by the same name"
fi

exit "$fail"
