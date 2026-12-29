#!/usr/bin/env bash
# go-test-shards.test.sh — the split loses no test and runs none twice
# (aria.fm-l2vf). A test left out of every shard is a fast pass that never
# ran, so the cases check the plan covers the list exactly.

set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
SCRIPT="$PWD/scripts/go-test-shards.sh"

pass=0; fail=0
check() { # name, got, want
  if [[ $2 == "$3" ]]; then pass=$((pass + 1)); else
    fail=$((fail + 1)); printf 'FAIL %s\n  got:  %s\n  want: %s\n' "$1" "$2" "$3"
  fi
}

names=$(printf 'TestA\nTestB\nTestC\nTestD\nTestE\n')

for n in 1 2 3 4 5 8; do
  got=$(printf '%s\n' "$names" | "$SCRIPT" --plan "$n")
  check "$n shards: every name once" "$(cut -d' ' -f2 <<< "$got" | sort | paste -sd,)" "TestA,TestB,TestC,TestD,TestE"
  check "$n shards: shard numbers below $n" \
    "$(awk -v n="$n" '$1 < 0 || $1 >= n' <<< "$got")" ""
done

check "round-robin" "$(printf '%s\n' "$names" | "$SCRIPT" --plan 2 | paste -sd,)" \
  "0 TestA,1 TestB,0 TestC,1 TestD,0 TestE"
check "blank lines are no tests" "$(printf 'TestA\n\nTestB\n' | "$SCRIPT" --plan 2 | paste -sd,)" "0 TestA,1 TestB"

"$SCRIPT" --plan 0 < /dev/null > /dev/null 2>&1
check "0 shards refused" "$?" 2
SHARDS=x "$SCRIPT" > /dev/null 2>&1
check "SHARDS=x refused" "$?" 2
JOBS=0 "$SCRIPT" > /dev/null 2>&1
check "JOBS=0 refused" "$?" 2
"$SCRIPT" -v > /dev/null 2>&1
check "an unknown flag refused" "$?" 2

echo "go-test-shards: $pass passed, $fail failed"
[[ $fail -eq 0 ]]
