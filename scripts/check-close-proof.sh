#!/usr/bin/env bash
# check-close-proof.sh — fail when a newly-closed issue arrives without a
# proof token in its close reason (aria.fm-jj1k, w6-proof-enforcement-09).
#
# scripts/proof-gate.sh already refuses such a close at the moment it is made,
# as a PreToolUse hook. This is the backstop behind it, for the cases a local
# hook cannot cover: a hook that was not installed, an agent or person working
# without it, or a close made somewhere else and exported later.
#
# WHAT IT CAN AND CANNOT SEE. bd writes to Dolt independently of git, so a
# close only becomes visible here once .beads/issues.jsonl is exported, staged
# and pushed. This job therefore catches closes that were PUSHED, not closes
# that happened. That is a real limit, not a bug — say so rather than implying
# the pipeline sees everything.
#
# GATES ARE EXCLUDED. `bd gate resolve` closes the gate issue itself with an
# empty reason, so without this every gate resolution would fail the pipeline
# and the gate convention (AGENTS.md, standing constraint 2) would be
# unusable. A gate is infrastructure, not work: the evidence belongs on the
# issue it was gating, which this check still covers. Found the honest way —
# this check failed on a gate created while demonstrating that convention.
#
# ONLY NEW CLOSES. Enforcing retroactively over the whole history would fail
# every pipeline forever and be switched off within a day, which is how a gate
# becomes decoration. The comparison is against the merge target, so an issue
# closed long ago is never re-examined; the backfill of old bare closes is its
# own piece of work (aria.fm-eazm).
#
# Usage: scripts/check-close-proof.sh [base-ref]      default: origin/main

set -uo pipefail
cd "$(dirname "$0")/.."

BASE="${1:-${CI_MERGE_REQUEST_TARGET_BRANCH_NAME:+origin/$CI_MERGE_REQUEST_TARGET_BRANCH_NAME}}"
BASE="${BASE:-origin/main}"
EXPORT=".beads/issues.jsonl"

fail=0
note() { printf '%s\n' "$*"; }
bad() { printf 'FAIL  %s\n' "$*"; fail=1; }
ok() { printf 'ok    %s\n' "$*"; }

if [ ! -f "$EXPORT" ]; then
  note "note  $EXPORT does not exist — nothing to check"
  exit 0
fi

if ! git rev-parse --verify --quiet "$BASE" >/dev/null; then
  # Without the base there is nothing to diff against, so every close looks
  # pre-existing and the check passes over anything. Locally that is a note;
  # in CI it is a failure, because a gate that quietly stops examining
  # anything is indistinguishable from a gate that passes — and this whole
  # workstream exists because that had already happened elsewhere.
  if [ -n "${CI:-}" ]; then
    bad "base ref '$BASE' is not available in this checkout"
    note "      Nothing could be compared, so nothing was checked. Fetch the target"
    note "      branch before this step, e.g.:"
    note "        git fetch --depth=50 origin \"\${CI_MERGE_REQUEST_TARGET_BRANCH_NAME:-main}\""
    exit 1
  fi
  note "note  base ref '$BASE' is not available; skipping (fetch it to enable this check)"
  exit 0
fi

before=$(mktemp)
after=$(mktemp)
trap 'rm -f "$before" "$after"' EXIT

git show "$BASE:$EXPORT" > "$before" 2>/dev/null || : > "$before"
cp "$EXPORT" "$after"

# One line per issue that is closed in HEAD and was NOT closed in the base,
# with the token verdict computed in python because close reasons are free
# text and contain newlines, quotes and the odd em dash.
findings=$(python3 - "$before" "$after" <<'PY'
import json, sys

def closed(path):
    out = {}
    try:
        with open(path) as fh:
            for line in fh:
                line = line.strip()
                if not line:
                    continue
                try:
                    d = json.loads(line)
                except json.JSONDecodeError:
                    continue
                if d.get("status") == "closed" and d.get("issue_type") != "gate":
                    out[d.get("id")] = d.get("close_reason") or ""
    except FileNotFoundError:
        pass
    return out

before, after = closed(sys.argv[1]), closed(sys.argv[2])
TOKENS = ("Proof:", "Verified:", "WAIVED:")

for issue_id, reason in sorted(after.items()):
    if issue_id in before:
        continue  # already closed on the base — not this branch's doing
    if not any(t in reason for t in TOKENS):
        first = (reason.strip().splitlines() or ["(empty close reason)"])[0]
        print(f"{issue_id}\t{first[:100]}")
PY
)

newly=$(python3 - "$before" "$after" <<'PY'
import json, sys

def closed(path):
    out = set()
    try:
        with open(path) as fh:
            for line in fh:
                line = line.strip()
                if not line:
                    continue
                try:
                    d = json.loads(line)
                except json.JSONDecodeError:
                    continue
                if d.get("status") == "closed" and d.get("issue_type") != "gate":
                    out.add(d.get("id"))
    except FileNotFoundError:
        pass
    return out

print(len(closed(sys.argv[2]) - closed(sys.argv[1])))
PY
)

if [ -n "$findings" ]; then
  bad "issues closed on this branch with no proof token in the reason:"
  printf '%s\n' "$findings" | while IFS=$'\t' read -r id reason; do
    printf '        %-16s %s\n' "$id" "$reason"
  done
  note ""
  note "      A close reason must carry one of:"
  note "        Proof:    what was run, and what it showed"
  note "        Verified: who or what checked it, from outside the system that produced it"
  note "        WAIVED:   why no proof is possible here"
  note ""
  note "      Reopen, then close again with the evidence:"
  note "        bd update <id> --status open"
  note "        bd close <id> --reason 'Proof: ...'"
  note "      then re-export and amend the commit that carried $EXPORT."
else
  ok "all ${newly:-0} issue(s) closed on this branch carry a proof token"
fi

exit "$fail"
