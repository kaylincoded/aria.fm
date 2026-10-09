#!/usr/bin/env bash
# memory-caveat-sweep.sh — find caveats parked in memory blobs instead of on a
# ticket (aria.fm-f7n4, w6-proof-enforcement-07).
#
# bd's memory store (kv.memory.*) sits outside any ticket's lifecycle, so a
# caveat parked there never resurfaces.
#
# The patterns are printed with the results so coverage can be judged, not
# just the count. A match is a reading task: is this caveat also on a ticket?
#
# Usage: scripts/memory-caveat-sweep.sh [--keys-only]
#   --keys-only  print only the matching memory keys, one per line, for piping

set -uo pipefail
cd "$(dirname "$0")/.."

keys_only=0
for arg in "$@"; do
  case "$arg" in
    --keys-only) keys_only=1 ;;
    *) echo "usage: $0 [--keys-only]" >&2; exit 2 ;;
  esac
done

command -v bd >/dev/null || { echo "bd not on PATH" >&2; exit 2; }

# SQL LIKE patterns, matched case-insensitively. Deliberately wide; false
# positives are accepted over missed caveats.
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

ANY_PATTERN=$(for pat in "${PATTERNS[@]}"; do printf "LOWER(value) LIKE '%%%s%%' OR " "$pat"; done | sed 's/ OR $//')

if [ "$keys_only" -eq 1 ]; then
  q "SELECT DISTINCT \`key\` FROM config WHERE \`key\` LIKE 'kv.memory.%' AND ($ANY_PATTERN) ORDER BY \`key\`" |
    awk -F'|' 'NR>2 { gsub(/^[ \t]+|[ \t]+$/,"",$1); if ($1 ~ /^kv\.memory\./) print substr($1, 11) }'
  exit 0
fi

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
  found=1
  printf '\n  [%s]\n' "$pat"
  while IFS=$'\t' read -r key ctx; do
    printf '    %-52s %s\n' "${key#kv.memory.}" "…${ctx}…"
  done <<< "$rows"
done
[ "$found" -eq 1 ] || echo "  (none)"

echo
matched=$(q "SELECT COUNT(DISTINCT \`key\`) FROM config WHERE \`key\` LIKE 'kv.memory.%' AND ($ANY_PATTERN)" | sed -n '3p' | tr -d ' ')
echo "${matched:-0} of ${total} blobs matched at least one pattern."
echo
echo "A match is a reading task, not a verdict. For each: is this caveat also"
echo "on a ticket? If it is, the blob should point at the ticket and stop"
echo "carrying the warning itself — two copies with two lifecycles is how one"
echo "goes stale (AGENTS.md, standing constraint 2)."
