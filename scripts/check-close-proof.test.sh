#!/usr/bin/env bash
# check-close-proof.test.sh — the close-proof check's fixture table
# (aria.fm-7qpv). Each case is `bd list --json` output fed through --input;
# the live run reads the database and needs bd, which CI does not have.

set -uo pipefail
cd "$(dirname "$0")/.."

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
pass=0 fail=0

# case NAME WANT_EXIT JSON
case_() {
  local name="$1" want="$2" body="$3" got
  printf '%s' "$body" > "$tmp/in.json"
  scripts/check-close-proof.sh --input "$tmp/in.json" > "$tmp/out" 2>&1
  got=$?
  if [ "$got" = "$want" ]; then
    printf 'ok    %-56s (exit %s)\n' "$name" "$got"; pass=$((pass + 1))
  else
    printf 'FAIL  %-56s (exit %s, want %s)\n' "$name" "$got" "$want"; sed 's/^/      /' "$tmp/out"
    fail=$((fail + 1))
  fi
}

closed() { # id closed_at reason [type]
  printf '{"id":"%s","status":"closed","issue_type":"%s","closed_at":"%s","close_reason":"%s"}' \
    "$1" "${4:-task}" "$2" "$3"
}

echo "--- passes ---"
case_ "no closed issues at all" 0 '[]'
case_ "a close with Proof:" 0 "[$(closed a-1 2026-11-14T09:00:00Z 'Proof: go test ok')]"
case_ "a close with Verified:" 0 "[$(closed a-2 2026-11-14T09:00:00Z 'Verified: by the owner')]"
case_ "a close with WAIVED:" 0 "[$(closed a-3 2026-11-14T09:00:00Z 'WAIVED: no device')]"
case_ "a bare close before the rule began is not re-judged" 0 "[$(closed a-4 2026-09-12T03:03:36Z 'Closed')]"
case_ "a resolved gate with an empty reason" 0 "[$(closed g-1 2026-11-14T09:00:00Z '' gate)]"
case_ "an open issue is not a close" 0 '[{"id":"o-1","status":"open","issue_type":"task","close_reason":""}]'

echo "--- refusals ---"
case_ "a bare close after the rule began" 1 "[$(closed b-1 2026-11-14T09:00:00Z 'Closed')]"
case_ "an empty reason" 1 "[$(closed b-2 2026-11-14T09:00:00Z '')]"
case_ "a token-ish word that is not a token" 1 "[$(closed b-3 2026-11-14T09:00:00Z 'proof: lower case')]"
case_ "one bad close among good ones" 1 \
  "[$(closed c-1 2026-11-14T09:00:00Z 'Proof: x'),$(closed c-2 2026-11-14T09:00:00Z 'fixed it')]"
case_ "a close on the cutoff day itself" 1 "[$(closed b-4 2026-09-13T00:00:00Z 'done')]"

echo "--- nothing read is not a pass ---"
case_ "not JSON" 2 'this is not json'
case_ "JSON but not a list" 2 '{"id":"x"}'

out=$(scripts/check-close-proof.sh --input "$tmp/none.json" 2>&1); rc=$?
if [ "$rc" = 2 ]; then printf 'ok    %-56s (exit 2)\n' "a missing input file"; pass=$((pass + 1))
else printf 'FAIL  %-56s (exit %s, want 2)\n%s\n' "a missing input file" "$rc" "$out"; fail=$((fail + 1)); fi

echo
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
