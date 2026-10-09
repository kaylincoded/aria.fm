#!/usr/bin/env bash
# The theme token contract (aria.fm-mr9y).
#
# globals.css and frontend/src/lib/theme/tokens.ts must name exactly the same
# set of --color-* tokens: one only in CSS can never be themed, one only in
# tokens.ts is written to a property no rule reads. The other two refusals in
# aria.fm-pjhc need the built bundle and are not here yet.
#
# Not a unit test: vitest cannot read globals.css (no @types/node for
# node:fs, and the Tailwind plugin empties a `?raw` import).

set -uo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
css="$root/frontend/src/globals.css"
ts="$root/frontend/src/lib/theme/tokens.ts"

for f in "$css" "$ts"; do
  [[ -f $f ]] || { echo "fail  missing $f" >&2; exit 1; }
done

# Tokens declared in the @theme block. Comments are stripped first because
# they name tokens in prose.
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

# The attribution refusal (aria.fm-yax9): docs/THEME-CREDITS.md is generated
# from CATALOG's sourcedFrom citations, so a theme added without regenerating
# fails here rather than shipping unattributed.
if command -v bun >/dev/null 2>&1; then
  bun "${0%/*}/gen-theme-credits.ts" --check || rc=1
else
  # Not a soft pass: name the check that did not run.
  echo "warn  bun not on PATH — THEME-CREDITS.md freshness NOT checked" >&2
fi

exit $rc
