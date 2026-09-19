#!/usr/bin/env bash
# check-librespot-events.sh — relate the FFI event table to its Go binding.
#
# The two lists live in different repositories: LRS_EVENT_* in
# librespot-ffi/src/events.rs, Event* in internal/librespot/bindings.go. A tag
# the Rust side emits and Go never declares is not a build error — it arrives
# at runtime, takes handleLibrespotEvent's unknown branch, and is dropped.
# That is not hypothetical: 0.1.7 added CREDENTIALS_STORED (16), nothing bound
# it, and every sign-in logged a reusable Spotify credential in the clear
# (aria.fm-d15g).
#
# The Go-side test (TestEveryLibrespotConstantIsMapped) walks constants ->
# topics and cannot see this: it only knows what Go declares. This script is
# the other half, and it is the only check that reads the pinned FFI source.
#
# Source of truth is the version in librespot-ffi.version, fetched from the
# public GitLab repo. For local FFI work, point LIBRESPOT_FFI_SRC at a
# checkout (the same escape hatch LIBRESPOT_FFI_LIB is for the cdylib) and
# that tree's src/events.rs is used instead.
#
# Exits non-zero on any mismatch, and on being unable to read the FFI table at
# all — a check that cannot see one side reports nothing, and reporting
# nothing is how this got shipped.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1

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
  if ! curl -fsSL --retry 2 --max-time 30 "$url" -o "$events_rs"; then
    bad "could not fetch librespot-ffi ${VERSION} src/events.rs from GitLab"
    printf '      Set LIBRESPOT_FFI_SRC=/path/to/librespot-ffi to check against a local checkout.\n'
    exit 1
  fi
fi

# Each table prints "<value> <normalized name>" per line, sorted the way
# comm needs (byte order, C locale) rather than numerically.
# Normalization is what catches a tag bound to the WRONG name: comparing
# values alone would pass two constants whose numbers were swapped.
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

# A scan that finds nothing passes vacuously, which is the failure mode this
# whole file exists to argue against.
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
