#!/usr/bin/env bash
# close-discipline.sh — how issues are being closed, by month
# (aria.fm-r20g, w6-proof-enforcement-11).
#
# The waiver column keeps waivers visible: a climbing waiver rate is the same
# failure as a climbing bare-close rate.
#
# Usage: scripts/close-discipline.sh [--check]
#   --check  also re-derive the audit's historical rows and fail if they moved

set -uo pipefail
cd "$(dirname "$0")/.."

command -v bd >/dev/null || { echo "bd not on PATH" >&2; exit 2; }

# Bare, proof and waiver are defined once here and reused, so the monthly table
# and the totals cannot drift apart.
BARE="close_reason IS NULL OR TRIM(close_reason)='' OR LOWER(TRIM(close_reason))='closed'"
PROOF="close_reason LIKE '%Proof:%' OR close_reason LIKE '%Verified:%'"
WAIVED="close_reason LIKE '%WAIVED:%'"

# bd prints a pipe-delimited table with a header and a trailing "(N rows)";
# parse it only through these helpers.
q() { bd --readonly sql "$1" 2>/dev/null; }

# First data row, field $2 (1-based), whitespace trimmed.
qfield() {
  q "$1" | awk -F'|' -v col="$2" 'NR==3 { gsub(/^[ \t]+|[ \t]+$/, "", $col); print $col; exit }'
}

echo "close discipline — $(date -u +%Y-%m-%d)"
echo

total=$(qfield "SELECT COUNT(*) FROM issues WHERE status='closed'" 1)
bare=$(qfield "SELECT COUNT(*) FROM issues WHERE status='closed' AND ($BARE)" 1)
proof=$(qfield "SELECT COUNT(*) FROM issues WHERE status='closed' AND ($PROOF)" 1)
waived=$(qfield "SELECT COUNT(*) FROM issues WHERE status='closed' AND ($WAIVED)" 1)

pct() { # $1 part $2 whole
  [ "${2:-0}" -gt 0 ] 2>/dev/null || { echo "n/a"; return; }
  awk -v p="$1" -v w="$2" 'BEGIN{printf "%d%%", (p/w)*100}'
}

printf 'closed issues      %s\n' "$total"
printf 'bare close         %s (%s)\n' "$bare" "$(pct "$bare" "$total")"
printf 'carries proof      %s (%s)\n' "$proof" "$(pct "$proof" "$total")"
printf 'waived             %s (%s)\n' "$waived" "$(pct "$waived" "$total")"
echo

echo "by month closed"
echo "month     closed  bare  proof  waived  bare rate"
q "SELECT DATE_FORMAT(closed_at,'%Y-%m') AS m,
          COUNT(*) AS closed,
          SUM(CASE WHEN $BARE THEN 1 ELSE 0 END) AS bare,
          SUM(CASE WHEN $PROOF THEN 1 ELSE 0 END) AS proof,
          SUM(CASE WHEN $WAIVED THEN 1 ELSE 0 END) AS waived
   FROM issues
   WHERE status='closed' AND closed_at IS NOT NULL
   GROUP BY m ORDER BY m" |
  awk -F'|' 'NR>2 {
        for (i = 1; i <= NF; i++) gsub(/^[ \t]+|[ \t]+$/, "", $i)
        if ($1 !~ /^[0-9]{4}-[0-9]{2}$/) next
        rate = $2 > 0 ? sprintf("%d%%", ($3/$2)*100) : "n/a"
        printf "%-9s %6s %5s %6s %7s  %s\n", $1, $2, $3, $4, $5, rate
      }'

echo
echo "A bare close is a reason that is empty or literally \"Closed\". A proof"
echo "close carries Proof: or Verified:. Both are counted by scripts/proof-gate.sh"
echo "at close time and by scripts/check-close-proof.sh before each push."

if [ "${1:-}" = "--check" ]; then
  echo
  echo "re-deriving the audit's historical rows (w6-proof-enforcement.md)"
  # Settled history: a moved number means the query drifted or the database
  # was rewritten.
  fail=0
  check_month() { # month expected_closed expected_bare
    local sql="SELECT COUNT(*), SUM(CASE WHEN $BARE THEN 1 ELSE 0 END)
               FROM issues WHERE status='closed'
               AND DATE_FORMAT(closed_at,'%Y-%m')='$1'"
    c=$(qfield "$sql" 1); b=$(qfield "$sql" 2)
    if [ "$c" = "$2" ] && [ "$b" = "$3" ]; then
      printf '  ok    %s  closed=%s bare=%s\n' "$1" "$c" "$b"
    else
      printf '  FAIL  %s  closed=%s bare=%s (audit recorded closed=%s bare=%s)\n' "$1" "$c" "$b" "$2" "$3"
      fail=1
    fi
  }
  # 2026-05 was 124/55 at audit time; aria.fm-80l, -a8t, -b1h and -ota were
  # reopened since. Any other baseline move needs an explanation here.
  check_month 2026-05 120 51
  check_month 2026-07 66 22
  check_month 2026-08 7 4
  exit "$fail"
fi
