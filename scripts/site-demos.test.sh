#!/usr/bin/env bash
# site-demos.test.sh — site-demos.sh refuses what it can't draw from before
# it draws anything (aria.fm-0gzu.4). The drawing itself is TestSiteDemos.

set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
SCRIPT="$PWD/scripts/site-demos.sh"

pass=0; fail=0
check() { # name, got, want
  if [[ $2 == "$3" ]]; then pass=$((pass + 1)); else
    fail=$((fail + 1)); printf 'FAIL %s\n  got:  %s\n  want: %s\n' "$1" "$2" "$3"
  fi
}

"$SCRIPT" > /dev/null 2>&1
check "no site refused" "$?" 2
"$SCRIPT" a b c > /dev/null 2>&1
check "too many arguments refused" "$?" 2
empty=$(mktemp -d)
"$SCRIPT" "$empty" > /dev/null 2>&1
check "a directory with no snapshot refused" "$?" 2
check "nothing written for a refused site" "$(ls -A "$empty")" ""
rm -rf "$empty"

echo "site-demos: $pass passed, $fail failed"
[[ $fail -eq 0 ]]
