#!/usr/bin/env bash
# The theme token contract (aria.fm-mr9y).
#
# So far this enforces ONE of the three refusals aria.fm-pjhc specifies:
# globals.css and frontend/src/lib/theme/tokens.ts must name exactly the same
# set of --color-* tokens. The other two — refusing a colour utility that
# compiled to a literal, and refusing new hex outside the allowlist — need the
# built bundle and are still pjhc's to add.
#
# Why this one cannot be a unit test: reading globals.css from vitest needs
# either node:fs, and the frontend has no @types/node of its own (the copy in
# the tree is node-vibrant's), or a `?raw` import, which the Tailwind plugin
# consumes and hands back an empty string. Shell has the file.
#
# What drifting costs, in both directions:
#   - a token in CSS but not in tokens.ts can never be themed. It keeps
#     aria.fm's value under every theme and reads as one stubborn colour.
#   - a token in tokens.ts but not in CSS is a field the editor offers, the
#     validator checks and derive() computes, written into a custom property
#     no rule reads.
# Neither is visible on the default palette, which is where the work is done.

set -uo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
css="$root/frontend/src/globals.css"
ts="$root/frontend/src/lib/theme/tokens.ts"

for f in "$css" "$ts"; do
  [[ -f $f ]] || { echo "fail  missing $f" >&2; exit 1; }
done

# Tokens declared in the @theme block. Comments are stripped first: the
# commentary in that block names tokens in prose, and matching those was a real
# false positive while this was written.
in_css=$(
  awk '/^@theme static \{/{inblock=1} inblock{print} inblock && /^\}/{exit}' "$css" |
    perl -0777 -pe 's{/\*.*?\*/}{}gs' |
    grep -oE '^[[:space:]]*--color-[a-z-]+[[:space:]]*:' |
    sed -E 's/^[[:space:]]*--color-//; s/[[:space:]]*:$//' |
    sort -u
)

# Tokens tokens.ts claims, across both arrays. Their entries are bare quoted
# strings, one per line, inside THEME_TOKENS and BRAND_TOKENS.
in_ts=$(
  awk '/^export const (THEME|BRAND)_TOKENS = \[/{inarr=1; next} inarr && /^\] as const;/{inarr=0} inarr' "$ts" |
    grep -oE '"[a-z-]+"' |
    tr -d '"' |
    sort -u
)

if [[ -z $in_css ]]; then echo "fail  no --color-* tokens found in globals.css @theme block" >&2; exit 1; fi
if [[ -z $in_ts ]]; then echo "fail  no tokens found in tokens.ts" >&2; exit 1; fi

only_css=$(comm -23 <(echo "$in_css") <(echo "$in_ts"))
only_ts=$(comm -13 <(echo "$in_css") <(echo "$in_ts"))

rc=0
if [[ -n $only_css ]]; then
  rc=1
  echo "fail  declared in globals.css but missing from tokens.ts — unthemeable:" >&2
  echo "$only_css" | sed 's/^/        --color-/' >&2
fi
if [[ -n $only_ts ]]; then
  rc=1
  echo "fail  named in tokens.ts but not declared in globals.css — written into the void:" >&2
  echo "$only_ts" | sed 's/^/        --color-/' >&2
fi

if (( rc == 0 )); then
  echo "ok    globals.css and tokens.ts agree on all $(echo "$in_css" | wc -l | tr -d ' ') --color-* tokens"
fi

# The attribution refusal (aria.fm-yax9). docs/THEME-CREDITS.md is generated
# from CATALOG's sourcedFrom citations; three places in the tree described it
# as existing for a month while it did not, and ten MIT palettes shipped with
# their attribution in a source comment. A theme added to CATALOG without
# regenerating is now red here rather than silently unattributed.
if command -v bun >/dev/null 2>&1; then
  bun "${0%/*}/gen-theme-credits.ts" --check || rc=1
else
  # Not a soft pass: say which check did not run, so a missing bun reads as a
  # gap in the gate rather than as a green one.
  echo "warn  bun not on PATH — THEME-CREDITS.md freshness NOT checked" >&2
fi

exit $rc
