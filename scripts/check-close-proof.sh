#!/usr/bin/env bash
# check-close-proof.sh — fail when an issue was closed without a proof token
# in its close reason (aria.fm-jj1k; reads the live database, aria.fm-7qpv).
#
# The backstop behind scripts/proof-gate.sh, for closes made without that
# hook (another client, a raw SQL update, the hook failing open). It reads
# the issue database itself: the beads are not tracked in git (06bc36e), so
# CI never sees them, and the version that read a tracked export passed on
# nothing in every pipeline. The pre-push hook runs this, on the machine
# that holds the database; CI runs its fixture table.
#
# Every close from the day the rule began (the close of aria.fm-jj1k,
# 2026-09-13) must carry Proof:, Verified: or WAIVED:. Earlier bare closes
# were triaged in writing by aria.fm-eazm and are not re-judged here. Gate
# issues are excluded: `bd gate resolve` closes them with an empty reason,
# and the evidence belongs on the issue being gated.
#
# Usage:
#   scripts/check-close-proof.sh                 # the live database, via bd
#   scripts/check-close-proof.sh --input FILE    # `bd list --json` output, for tests
#
# Exit: 0 every close since the cutoff carries a token; 1 one does not;
# 2 nothing could be read (no bd, no database, not JSON). Nothing read is
# never a pass.

set -uo pipefail
cd "$(dirname "$0")/.."

CUTOFF="2026-09-13T00:00:00Z"

input=""
case "${1:-}" in
  "") ;;
  --input) input="${2:?--input needs a file}" ;;
  *) echo "usage: scripts/check-close-proof.sh [--input FILE]" >&2; exit 2 ;;
esac

json=$(mktemp)
trap 'rm -f "$json"' EXIT

if [ -n "$input" ]; then
  if ! cp "$input" "$json" 2>/dev/null; then
    echo "FAIL  $input could not be read; nothing was checked"
    exit 2
  fi
else
  if ! command -v bd >/dev/null 2>&1; then
    echo "FAIL  bd is not installed, so no close could be checked"
    exit 2
  fi
  if ! bd list --status closed --json --limit 0 > "$json" 2>/dev/null; then
    echo "FAIL  bd could not list the closed issues (is the database reachable?)"
    echo "      Nothing was checked."
    exit 2
  fi
fi

python3 - "$json" "$CUTOFF" <<'PY'
import json, sys

path, cutoff = sys.argv[1], sys.argv[2]
try:
    with open(path) as fh:
        issues = json.load(fh)
except (OSError, ValueError) as e:
    print(f"FAIL  the closed issues could not be read as JSON: {e}")
    sys.exit(2)
if not isinstance(issues, list):
    print("FAIL  the closed issues are not a JSON list; nothing was checked")
    sys.exit(2)

TOKENS = ("Proof:", "Verified:", "WAIVED:")
checked, bad = 0, []
for d in issues:
    if d.get("status") != "closed" or d.get("issue_type") == "gate":
        continue
    # RFC 3339 in UTC sorts as text.
    if (d.get("closed_at") or "") < cutoff:
        continue
    checked += 1
    reason = d.get("close_reason") or ""
    if not any(t in reason for t in TOKENS):
        first = (reason.strip().splitlines() or ["(empty close reason)"])[0]
        bad.append((d.get("closed_at", ""), d.get("id", "?"), first[:90]))

if bad:
    print(f"FAIL  {len(bad)} issue(s) closed since {cutoff[:10]} with no proof token in the reason:")
    for at, issue_id, first in sorted(bad):
        print(f"        {issue_id:<18} {at[:10]}  {first}")
    print()
    print("      A close reason must carry one of:")
    print("        Proof:    what was run, and what it showed")
    print("        Verified: who or what checked it, from outside the system that produced it")
    print("        WAIVED:   why no proof is possible here")
    print()
    print("      Reopen, then close again with the evidence:")
    print("        bd update <id> --status open")
    print("        bd close <id> --reason 'Proof: ...'")
    sys.exit(1)

print(f"ok    all {checked} issue(s) closed since {cutoff[:10]} carry a proof token")
PY
