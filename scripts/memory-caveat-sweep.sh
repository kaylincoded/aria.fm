#!/usr/bin/env bash
# memory-caveat-sweep.sh — find caveats parked in memory blobs instead of on a
# ticket (aria.fm-f7n4, w6-proof-enforcement-07).
#
# The delivery audit found five features closed while their implementation
# notes still named a test nobody had run. Those notes live in bd's memory
# store (kv.memory.*), outside the repo and outside any ticket's lifecycle, so
# nothing makes them surface again.
#
# THE SWEEP REPORTS ITS OWN PATTERNS, on purpose. The original audit regex
# matched six blobs, and it was written by someone who already knew what the
# five looked like — a search shaped around its expected answer. The
# kv.memory.aria-fm-g5sw-* blob literally contains "OPEN SPIKE" and did not
# match it. So the patterns are printed with the results: judge the coverage,
# do not trust the count.
#
# A match is not a finding. Plenty of these are honest descriptions of work
# that is genuinely done. The output is a reading list, and the question for
# each line is: is this caveat also on a ticket?
#
# Usage: scripts/memory-caveat-sweep.sh [--keys-only]

set -uo pipefail
cd "$(dirname "$0")/.."

command -v bd >/dev/null || { echo "bd not on PATH" >&2; exit 2; }

# Each entry is a SQL LIKE pattern, matched case-insensitively against the blob
# body. Deliberately wider than the audit's regex, and deliberately including
# phrases that produce false positives — a sweep tuned to avoid noise is tuned
# to avoid findings.
PATTERNS=(
  'not yet verified'
  'not verified'
  'unverified'
  'needs testing'
  'needs retest'
  'retest'
  'needs interactive'
  'todo'
  'open spike'
  'assumed'
  'should work'
  'if it still'
  'untested'
  'could not verify'
  'never tested'
  'not confirmed'
  'needs a real'
  'needs manual'
)

q() { bd --readonly sql "$1" 2>/dev/null; }

total=$(q "SELECT COUNT(*) FROM config WHERE \`key\` LIKE 'kv.memory.%'" | sed -n '3p' | tr -d ' ')

echo "memory caveat sweep — $(date -u +%Y-%m-%d)"
echo "corpus: ${total} kv.memory.* blobs"
echo
echo "patterns searched (case-insensitive, substring):"
printf '  %s\n' "${PATTERNS[@]}"
echo
echo "matches:"

found=0
for pat in "${PATTERNS[@]}"; do
  # LOCATE gives the offset so a little surrounding text can come back with
  # the key; bd truncates wide columns, so the window is deliberately small.
  rows=$(q "SELECT \`key\`, SUBSTRING(value, GREATEST(1, LOCATE('$pat', LOWER(value)) - 15), 42)
            FROM config
            WHERE \`key\` LIKE 'kv.memory.%' AND LOWER(value) LIKE '%$pat%'
            ORDER BY \`key\`" |
          awk -F'|' 'NR>2 { for (i=1;i<=NF;i++) gsub(/^[ \t]+|[ \t]+$/,"",$i)
                            if ($1 ~ /^kv\.memory\./) print $1 "\t" $2 }')
  [ -z "$rows" ] && continue
  printf '\n  [%s]\n' "$pat"
  printf '%s\n' "$rows" | while IFS=$'\t' read -r key ctx; do
    printf '    %-52s %s\n' "${key#kv.memory.}" "…${ctx}…"
    found=1
  done
done

echo
matched=$(q "SELECT COUNT(DISTINCT \`key\`) FROM config WHERE \`key\` LIKE 'kv.memory.%' AND ($(
  for pat in "${PATTERNS[@]}"; do printf "LOWER(value) LIKE '%%%s%%' OR " "$pat"; done | sed 's/ OR $//'
))" | sed -n '3p' | tr -d ' ')
echo "${matched:-0} of ${total} blobs matched at least one pattern."
echo
echo "A match is a reading task, not a verdict. For each: is this caveat also"
echo "on a ticket? If it is, the blob should point at the ticket and stop"
echo "carrying the warning itself — two copies with two lifecycles is how one"
echo "goes stale (AGENTS.md, standing constraint 2)."
