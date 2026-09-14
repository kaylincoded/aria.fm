#!/usr/bin/env bash
# proof-gate.test.sh — fixture table for the proof gate.
#
# A gate is only worth having if its denials and its allowances are both
# checked. The expensive failure here is not a missed deny; it is a false one,
# because every false deny costs a working session. So the allow cases
# outnumber the deny cases on purpose.

set -uo pipefail
cd "$(dirname "$0")/.."
GATE="scripts/proof-gate.sh"

pass=0; fail=0

# want: 0 = the command is allowed through, 2 = blocked
check() {
  local want="$1" desc="$2" cmd="$3" tool="${4:-Bash}"
  local payload got
  payload=$(jq -nc --arg t "$tool" --arg c "$cmd" \
    '{hook_event_name:"PreToolUse", tool_name:$t, tool_input:{command:$c}}')
  printf '%s' "$payload" | "$GATE" >/dev/null 2>&1
  got=$?
  if [ "$got" -eq "$want" ]; then
    printf 'ok    %-58s (exit %d)\n' "$desc" "$got"
    pass=$((pass + 1))
  else
    printf 'FAIL  %-58s want exit %d, got %d\n' "$desc" "$want" "$got"
    printf '        cmd: %s\n' "$cmd"
    fail=$((fail + 1))
  fi
}

echo "--- must be BLOCKED ---"
check 2 "bare close"                      'bd close aria.fm-abc1'
check 2 "close with a reason but no token" 'bd close aria.fm-abc1 -r "fixed the thing"'
check 2 "close with --reason, no token"    'bd close aria.fm-abc1 --reason "done"'
check 2 "close, token-ish but wrong word"  'bd close aria.fm-abc1 -r "proved it works"'
# The token is LITERAL. "Proof (retry half):" reads as proof to a human and is
# refused, because scripts/close-discipline.sh counts occurrences of "Proof:"
# and a decorated token would be evidence the metrics cannot see. Hit for real
# while closing aria.fm-j71.
check 2 "decorated token"                  'bd close aria.fm-abc1 -r "Proof (retry half): tests pass"'
check 2 "update --status closed"           'bd update aria.fm-abc1 --status closed'
check 2 "update -s closed"                 'bd update aria.fm-abc1 -s closed'
check 2 "update -s closed inside a pipeline" 'echo hi && bd update aria.fm-abc1 -s closed'
check 2 "raw SQL close"                    "bd sql \"UPDATE issues SET status='closed' WHERE id='aria.fm-abc1'\""
check 2 "batch from a file"                'bd batch -f ops.txt'
check 2 "batch from a heredoc"             'bd batch <<EOF'
check 2 "force without WAIVED"             'bd close aria.fm-abc1 --force -r "Proof: tests pass"'
check 2 "force short flag without WAIVED"  'bd close aria.fm-abc1 -f -r "Proof: tests pass"'
check 2 "inline batch close with no token" 'printf "close aria.fm-abc1 done\n" | bd batch'
# --force after the reason is still --force. The first fix for the false deny
# below stripped everything from --reason onward, which allowed this.
check 2 "force flag trailing the reason"   'bd close aria.fm-abc1 -r "Proof: tests pass" --force'
check 2 "force short flag trailing"        'bd close aria.fm-abc1 -r "Proof: tests pass" -f'

echo
echo "--- must be ALLOWED ---"
check 0 "close with Proof:"                'bd close aria.fm-abc1 -r "Proof: go test ./... all 15 packages ok"'
check 0 "close with Verified:"             'bd close aria.fm-abc1 -r "Verified: reviewed the recording against the event log"'
check 0 "close with WAIVED:"               'bd close aria.fm-abc1 -r "WAIVED: the session that wrote it is gone"'
check 0 "force WITH WAIVED:"               'bd close aria.fm-abc1 --force -r "WAIVED: hardware no longer exists"'
# The gate refused a legitimate close because its reason quoted a command:
# `visudo -c -f` matched the force pattern inside the author's own prose
# (aria.fm-n3vh). A false deny costs a working session, so both spellings and
# both quote styles are pinned.
check 0 "reason prose containing -f"       'bd close aria.fm-abc1 -r "Proof: ran sudo visudo -c -f /etc/sudoers.d/aria-netcut, parsed ok"'
check 0 "reason prose containing --force"  'bd close aria.fm-abc1 -r "Proof: documented that --force overrides a gate"'
check 0 "reason prose in single quotes"    "bd close aria.fm-abc1 -r 'Proof: ran install -m 0440 -f and it worked'"
# A MULTI-LINE reason whose prose mentions --force. sed is line-based, so the
# quote-stripping missed strings spanning lines and every such reason was
# refused as a forced close. Multi-line reasons are the normal shape here.
check 0 "multi-line reason mentioning --force" \
  "$(printf 'bd close aria.fm-abc1 -r "Proof: ran the suite.\n\nRe-cutting a tag needs git fetch --tags --force on every\nbuild machine, which is now in the runbook."')"
check 0 "reads are untouched"              'bd show aria.fm-abc1'
check 0 "list is untouched"                'bd list --status open'
check 0 "ready is untouched"               'bd ready'
check 0 "create is untouched"              'bd create "a new thing" -t task -p 2'
check 0 "claim is untouched"               'bd update aria.fm-abc1 --claim'
check 0 "other status changes untouched"   'bd update aria.fm-abc1 -s in_progress'
check 0 "dep add untouched"                'bd dep add aria.fm-abc1 aria.fm-abc2'
check 0 "note untouched"                   'bd note aria.fm-abc1 "a note"'
check 0 "read-only sql untouched"          'bd --readonly sql "SELECT id FROM issues WHERE status=closed"'
check 0 "batch with no close ops"          'printf "update aria.fm-abc1 priority=1\n" | bd batch'
check 0 "a command that merely says bd"    'echo "remember to bd close it properly"'
# The gate denied its own commit on this shape before heredoc bodies were
# stripped: a message that DESCRIBES a close is not a close.
check 0 "git commit whose message names bd update -s closed" \
  "$(printf 'git commit -F - <<MSG\nfeat: a thing\n\nDenies bd update -s closed and raw SQL.\nMSG')"
check 0 "git commit whose message names a bare bd close" \
  "$(printf 'git commit -F - <<MSG\nfix: a thing\n\nbd close aria.fm-abc1 with no token is refused.\nMSG')"
check 0 "a heredoc that is not a close at all" \
  "$(printf 'cat > f.txt <<EOF\nbd close aria.fm-abc1\nEOF')"
check 0 "an unrelated command"             'git commit -m "close the loop"'
check 0 "grep for the word close"          'grep -rn "bd close" docs/'
check 0 "a non-Bash tool is ignored"       'bd close aria.fm-abc1' 'Read'

echo
echo "--- the gate must fail OPEN on its own errors ---"
if printf 'not json at all' | "$GATE" >/dev/null 2>&1; then
  echo "ok    malformed payload allowed through"; pass=$((pass + 1))
else
  echo "FAIL  malformed payload was blocked; the gate must fail open"; fail=$((fail + 1))
fi
if printf '' | "$GATE" >/dev/null 2>&1; then
  echo "ok    empty payload allowed through"; pass=$((pass + 1))
else
  echo "FAIL  empty payload was blocked; the gate must fail open"; fail=$((fail + 1))
fi

echo
echo "$pass passed, $fail failed"
exit $(( fail > 0 ? 1 : 0 ))
