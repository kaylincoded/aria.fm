#!/usr/bin/env bash
# go-test-shards.sh — go test ./..., with internal/window's tests split over
# processes (aria.fm-l2vf).
#
# internal/window's tests (the window, cmd/aria.fm until aria.fm-supe.8.2)
# can't run in parallel within one process: they share
# one channel of finished background work (testUpdates) and one shell
# (testShell). Alone, the package keeps under two of a desktop's cores busy
# for about eight minutes. Its tests are independent across processes, so
# this compiles the package's test binary once and runs its top-level tests
# round-robin over SHARDS processes of it, beside go test for every other
# package.
#
#   scripts/go-test-shards.sh            # SHARDS=4
#   SHARDS=16 JOBS=4 scripts/go-test-shards.sh   # 16 processes, 4 at a time
#   scripts/go-test-shards.sh -cover     # and -race, -count=1: go test's own
#   scripts/go-test-shards.sh --plan N   # names on stdin: "shard name" lines
#
# With -cover every package prints go test's coverage line; internal/window's
# is its processes' coverage merged (-test.gocoverdir, go tool covdata), in
# the same words, for check-coverage.sh --from-log (aria.fm-2uga).
#
# Measured on a 16-core desktop: one process 472s, 4 processes 128s, 8
# processes 101s. Results are not cached as go test's are.
#
# A process's memory grows with the tests it has run (aria.fm-pq56), 2.6 GB
# at 8 shards, and 8 of those at once ran a desktop out of memory
# (aria.fm-s5bz). So JOBS, 4 unless said, is how many run at a time, and more
# SHARDS makes each of them smaller.

set -uo pipefail

# plan N: assigns the test names on stdin round-robin to N shards.
plan() {
  awk -v n="$1" 'NF { print (i++ % n), $0 }'
}

if [[ ${1:-} == --plan ]]; then
  [[ ${2:-} =~ ^[1-9][0-9]*$ ]] || { echo "usage: $0 --plan N < names" >&2; exit 2; }
  plan "$2"
  exit 0
fi

flags=()
cover=false
for a in "$@"; do
  case $a in
    -cover) flags+=(-cover); cover=true ;;
    -race | -count=1) flags+=("$a") ;;
    *) echo "usage: $0 [-cover] [-race] [-count=1]" >&2; exit 2 ;;
  esac
done

shards=${SHARDS:-4}
[[ $shards =~ ^[1-9][0-9]*$ ]] || { echo "go-test-shards: SHARDS must be a positive number, not '$shards'" >&2; exit 2; }
jobs=${JOBS:-4}
[[ $jobs =~ ^[1-9][0-9]*$ ]] || { echo "go-test-shards: JOBS must be a positive number, not '$jobs'" >&2; exit 2; }
timeout=${TEST_TIMEOUT:-40m}

cd "$(dirname "$0")/.." || exit 1
pkg=aria.fm/internal/window
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

mapfile -t others < <(go list ./... | grep -vxF "$pkg")
go test "${flags[@]}" -timeout "$timeout" "${others[@]}" > "$tmp/others.log" 2>&1 &
others_pid=$!

rc=0
if ! go test "${flags[@]}" -c -o "$tmp/aria.fm.test" ./internal/window > "$tmp/build.log" 2>&1; then
  cat "$tmp/build.log"
  rc=1
else
  # The binary runs from the package's directory, as go test runs it, for
  # testdata and the paths the tests read relative to it.
  cd internal/window || exit 1
  if ! "$tmp/aria.fm.test" -test.list '.*' > "$tmp/names" 2> "$tmp/list.err"; then
    cat "$tmp/list.err"
    rc=1
  elif [[ ! -s $tmp/names ]]; then
    echo "go-test-shards: $pkg lists no tests" >&2
    rc=1
  else
    plan "$shards" < "$tmp/names" > "$tmp/plan"
    run=()
    if $cover; then
      mkdir "$tmp/cover"
      run=(-test.gocoverdir="$tmp/cover")
    fi
    # Each of the jobs runs its own shards one after another, and leaves a
    # shard's exit status beside its log. A shard without one failed.
    pids=()
    for ((j = 0; j < jobs && j < shards; j++)); do
      for ((k = j; k < shards; k += jobs)); do
        names=$(awk -v k="$k" '$1 == k { print $2 }' "$tmp/plan" | paste -sd'|')
        if [[ -z $names ]]; then echo empty > "$tmp/shard-$k.rc"; continue; fi
        "$tmp/aria.fm.test" "${run[@]}" -test.run "^($names)\$" -test.timeout "$timeout" > "$tmp/shard-$k.log" 2>&1
        echo "$?" > "$tmp/shard-$k.rc"
      done &
      pids+=("$!")
    done
    wait "${pids[@]}"
    for ((k = 0; k < shards; k++)); do
      status=$(cat "$tmp/shard-$k.rc" 2>/dev/null || echo "none")
      case $status in
        empty) ;;
        0) echo "passed	$pkg	(shard $((k + 1)) of $shards)" ;;
        *)
          echo "--- shard $((k + 1)) of $shards failed (exit $status):"
          cat "$tmp/shard-$k.log"
          echo "FAIL	$pkg	(shard $((k + 1)) of $shards)"
          rc=1
          ;;
      esac
    done
    # The package's line, as go test prints it, once every process passed.
    if [[ $rc -eq 0 ]]; then
      if $cover; then
        pct=$(go tool covdata percent -i="$tmp/cover" | awk -v p="$pkg" '$1 == p { print $3 }')
        if [[ -z $pct ]]; then
          echo "FAIL	$pkg	merged coverage reported nothing for the package"
          rc=1
        else
          echo "ok  	$pkg	($shards processes)	coverage: $pct of statements"
        fi
      else
        echo "ok  	$pkg	($shards processes)"
      fi
    fi
  fi
  cd - > /dev/null || exit 1
fi

wait "$others_pid" || rc=1
cat "$tmp/others.log"
exit "$rc"
