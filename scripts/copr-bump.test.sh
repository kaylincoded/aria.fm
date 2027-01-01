#!/usr/bin/env bash
# copr-bump.test.sh — scripts/copr-bump.sh against a local bare repo standing
# in for GitLab (aria.fm-rac3). Offline; runs in CI.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 2
here="$PWD"
. scripts/copr-bump.sh
CHECK_RC=0; MOVE_MAIN=0
# The real check is a go test of this repo; here it is an answer, and the
# moment another push can reach main first.
copr_bump_check() {
  [ "$MOVE_MAIN" = 0 ] || git -C "$work/other" push -q origin HEAD:refs/heads/main
  return "$CHECK_RC"
}

work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
fails=0
ok() { if [ "$2" = "$3" ]; then echo "ok    $1"; else echo "FAIL  $1: got '$2', want '$3'"; fails=$((fails + 1)); fi; }

# fresh — an origin with the repo's own two files on main, a clone to run
# from, and a second clone with a commit that is not on main yet.
fresh() {
  cd "$work" && rm -rf origin.git clone other options
  git init -q --bare -b main origin.git
  git -C origin.git config receive.advertisePushOptions true
  printf '#!/bin/sh\necho "${GIT_PUSH_OPTION_0:-none}" >> "%s/options"\n' "$work" > origin.git/hooks/pre-receive
  chmod +x origin.git/hooks/pre-receive
  git clone -q origin.git clone 2>/dev/null
  cd clone && git checkout -q -B main
  mkdir -p "$(dirname "$COPR_SPEC")" "$(dirname "$COPR_META")"
  cp "$here/$COPR_SPEC" "$COPR_SPEC"; cp "$here/$COPR_META" "$COPR_META"
  git add -A && git commit -q -m base && git push -q origin main
  git clone -q "$work/origin.git" "$work/other"
  git -C "$work/other" commit -q --allow-empty -m "someone else"
  : > "$work/options"
}
commits() { git -C "$work/origin.git" rev-list --count main; }

fresh
copr_bumped origin/main 99.9.9; ok "not bumped yet" $? 1
copr_bump 99.9.9 >/dev/null 2>&1; ok "bump succeeds" $? 0
ok "one commit on main" "$(commits)" 2
ok "CI is skipped" "$(cat "$work/options")" ci.skip
ok "only the two files change" "$(git -C "$work/origin.git" diff --name-only main~1 main | sort | tr '\n' ' ')" "$COPR_META $COPR_SPEC "
copr_bumped origin/main 99.9.9; ok "main says the version" $? 0
copr_bumped origin/main 99.9; ok "and not part of it" $? 1
ok "no worktree left" "$(git worktree list | wc -l | tr -d ' ')" 1

fresh; CHECK_RC=1
copr_bump 99.9.9 >/dev/null 2>&1; ok "a failing check stops it" $? 1
ok "with nothing pushed" "$(commits)" 1
CHECK_RC=0

fresh
sed -i.bak 's/<releases>/<releases >/' "$COPR_META" && rm -f "$COPR_META.bak"
git commit -qam reshaped && git push -q origin main
copr_bump 99.9.9 >/dev/null 2>&1; ok "an edit that did not take stops it" $? 1
ok "with nothing pushed" "$(commits)" 2

fresh; MOVE_MAIN=1
copr_bump 99.9.9 >/dev/null 2>&1; ok "main moving first refuses the push" $? 1
MOVE_MAIN=0
copr_bump 99.9.9 >/dev/null 2>&1; ok "and a re-run lands on top" $? 0
ok "keeping the other commit" "$(commits)" 3

[ "$fails" -eq 0 ] || { echo "$fails case(s) failed"; exit 1; }
