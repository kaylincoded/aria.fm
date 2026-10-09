#!/usr/bin/env bash
# pushed-files.test.sh — fixture table for "what is this push actually adding?"
#
# The costly failure is a false "nothing to check", which reads as a fast pass
# (aria.fm-72ck). The cases lean on shapes that wrongly produce an empty
# answer, each against a real repository with a real remote.

set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
SCRIPT="$PWD/scripts/pushed-files.sh"
ZERO=0000000000000000000000000000000000000000

pass=0; fail=0
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT INT TERM

# Fixture repos ignore the developer's global hooks and identity: a global
# commit linter would leave them empty, which mimics the bug under test.
NOHOOKS="$TMP/nohooks"; mkdir -p "$NOHOOKS"
git_q() {
  git -c user.email=t@t -c user.name=t -c commit.gpgsign=false \
      -c core.hooksPath="$NOHOOKS" "$@" >/dev/null 2>&1
}

# A repo with a bare origin it has already pushed one commit to, on main.
new_repo() {
  local d="$TMP/$1"
  mkdir -p "$d"
  git init --bare -q "$d/origin.git"
  git -c init.defaultBranch=main init -q "$d/work"
  (
    cd "$d/work" || exit 1
    git_q remote add origin "$d/origin.git"
    mkdir -p docs frontend/src
    echo base > base.txt
    git_q add -A && git_q commit -m base
    git_q push -u origin main
  )
  echo "$d/work"
}

# check <desc> <repo dir> <stdin for the script> <expected paths, space sep>
check() {
  local desc="$1" dir="$2" input="$3" want="$4" got
  got=$( (cd "$dir" && printf '%s' "$input" | "$SCRIPT") | grep -v '^$' | sort -u | tr '\n' ' ')
  got="${got% }"
  want=$(printf '%s' "$want" | tr ' ' '\n' | grep -v '^$' | sort -u | tr '\n' ' ')
  want="${want% }"
  if [ "$got" = "$want" ]; then
    printf 'ok    %s\n' "$desc"
    pass=$((pass + 1))
  else
    printf 'FAIL  %s\n        want: [%s]\n        got:  [%s]\n' "$desc" "$want" "$got"
    fail=$((fail + 1))
  fi
}

# --- the regression --------------------------------------------------------
# A branch the remote has never seen, pushed from a clean tree: the answer is
# the branch's own commits, not the empty diff against the working tree.
r=$(new_repo newbranch)
(
  cd "$r" || exit 1
  git_q checkout -b feature
  echo a > frontend/src/a.ts && git_q add -A && git_q commit -m one
  echo b > docs/b.md && git_q add -A && git_q commit -m two
)
tip=$(git -C "$r" rev-parse feature)
# A dirty fixture would hide the bug.
if [ -n "$(git -C "$r" status --porcelain)" ]; then
  echo "FAIL  fixture repo is dirty — this case only means something on a clean tree"
  git -C "$r" status --porcelain | sed 's/^/        /'
  fail=$((fail + 1))
fi
check "a new branch reports the commits it adds" "$r" \
  "refs/heads/feature $tip refs/heads/feature $ZERO
" \
  "frontend/src/a.ts docs/b.md"

# Both commits must appear, not just the tip.
check "a new branch reports ALL of its commits, not just the tip" "$r" \
  "refs/heads/feature $tip refs/heads/feature $ZERO
" \
  "frontend/src/a.ts docs/b.md"

# --- ordinary updates ------------------------------------------------------
r=$(new_repo update)
(
  cd "$r" || exit 1
  echo one > frontend/src/one.ts && git_q add -A && git_q commit -m one
  git_q push origin main
  echo two > frontend/src/two.ts && git_q add -A && git_q commit -m two
)
remote=$(git -C "$r" rev-parse origin/main)
tip=$(git -C "$r" rev-parse main)
check "an update to a known branch reports only what is new" "$r" \
  "refs/heads/main $tip refs/heads/main $remote
" \
  "frontend/src/two.ts"

check "pushing what the remote already has reports nothing" "$r" \
  "refs/heads/main $remote refs/heads/main $remote
" \
  ""

# An unfetched remote tip must not read as an empty push. The tracking refs
# still know one.ts, so only two.ts is new.
check "an unfetched remote tip falls back to the tracking refs, not to nothing" "$r" \
  "refs/heads/main $tip refs/heads/main dead0beefdead0beefdead0beefdead0beefdead
" \
  "frontend/src/two.ts"

# --- deletions -------------------------------------------------------------
check "a branch deletion adds nothing" "$r" \
  "refs/heads/gone $ZERO refs/heads/gone $remote
" \
  ""

# --- several refs at once (git push --all) ---------------------------------
r=$(new_repo multi)
(
  cd "$r" || exit 1
  git_q checkout -b one
  mkdir -p frontend/src && echo x > frontend/src/x.ts
  git_q add -A && git_q commit -m x
  git_q checkout main
  git_q checkout -b two
  # git prunes a directory once its last tracked file leaves with the branch,
  # so frontend/src is gone again here.
  mkdir -p frontend/src && echo y > frontend/src/y.ts
  git_q add -A && git_q commit -m y
)
t1=$(git -C "$r" rev-parse one); t2=$(git -C "$r" rev-parse two)
check "several refs in one push are unioned" "$r" \
  "refs/heads/one $t1 refs/heads/one $ZERO
refs/heads/two $t2 refs/heads/two $ZERO
" \
  "frontend/src/x.ts frontend/src/y.ts"

# --- a root commit ---------------------------------------------------------
# No parent to diff against, and an origin with no refs at all. Everything in
# the tree is new; the script must not fall over trying to resolve <sha>^.
d="$TMP/root"; mkdir -p "$d"
git init --bare -q "$d/origin.git"
git -c init.defaultBranch=main init -q "$d/work"
(
  cd "$d/work" || exit 1
  git_q remote add origin "$d/origin.git"
  mkdir -p frontend
  echo r > frontend/root.ts && git_q add -A && git_q commit -m root
)
tip=$(git -C "$d/work" rev-parse main)
check "a root commit reports its whole tree" "$d/work" \
  "refs/heads/main $tip refs/heads/main $ZERO
" \
  "frontend/root.ts"

# --- filtering is the hook's job, not this script's -------------------------
# .githooks/pre-push does the filtering, so docs must still be reported here.
r=$(new_repo docsonly)
(
  cd "$r" || exit 1
  git_q checkout -b docs-only
  echo d > docs/thing.md && git_q add -A && git_q commit -m docs
)
tip=$(git -C "$r" rev-parse docs-only)
check "a docs-only branch still reports its docs" "$r" \
  "refs/heads/docs-only $tip refs/heads/docs-only $ZERO
" \
  "docs/thing.md"

echo
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
