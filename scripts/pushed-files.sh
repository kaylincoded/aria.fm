#!/usr/bin/env sh
# pushed-files.sh — every path a push would ADD to the remote, one per line.
#
# Used by .githooks/pre-push; tested against real repositories by
# scripts/pushed-files.test.sh. Must never report an empty set for a first
# push of a branch (aria.fm-72ck).
#
# Reads git's pre-push stdin format:
#   <local ref> <local sha> <remote ref> <remote sha>
# one line per ref. Prints nothing when the push genuinely adds nothing.

set -u

# A sha of all zeros is git's "this does not exist": a deletion on the local
# side, a branch the remote has never seen on the remote side.
zero() { case "$1" in *[!0]*) return 1 ;; *) return 0 ;; esac; }

saw_ref=0
while read -r _local_ref local_sha _remote_ref remote_sha; do
  [ -z "${local_sha:-}" ] && continue
  saw_ref=1
  # A deletion adds nothing. saw_ref is already set, so a push that is ONLY
  # deletions does not fall through to the empty-stdin branch below.
  zero "$local_sha" && continue

  # Ask by EXCLUSION rather than building a range: one expression covers a new
  # branch, an update, and an unfetched remote tip, and unlike one-argument
  # `git diff <sha>` it cannot degrade into a working-tree comparison.
  excl="--remotes=origin"
  if ! zero "${remote_sha:-0}" && git cat-file -e "${remote_sha}^{commit}" 2>/dev/null; then
    excl="$remote_sha"
  fi

  # The oldest commit this push adds. Its parent is the newest thing the
  # remote already has, so parent..local_sha is exactly the new content.
  oldest=$(git rev-list "$local_sha" --not "$excl" 2>/dev/null | tail -n 1)
  [ -z "$oldest" ] && continue

  # A tree diff, not `git log --name-only`: a merge commit shows no files in a
  # log listing, so a conflict resolved inside one would read as touching
  # nothing.
  if base=$(git rev-parse --verify --quiet "${oldest}^"); then
    git diff --name-only "$base" "$local_sha" 2>/dev/null
  else
    # Pushing a root commit — there is no parent, so all of it is new.
    git ls-tree -r --name-only "$local_sha" 2>/dev/null
  fi
done

# Nothing on stdin (a manual run): look at the last commit rather than
# reporting an empty push.
if [ "$saw_ref" -eq 0 ]; then
  git diff --name-only HEAD~1 HEAD 2>/dev/null
fi
