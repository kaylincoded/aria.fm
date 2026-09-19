#!/usr/bin/env sh
# pushed-files.sh — every path a push would ADD to the remote, one per line.
#
# Split out of .githooks/pre-push so it can be tested against real
# repositories (scripts/pushed-files.test.sh). The hook decides whether the
# container run is worth its minutes; this decides what the hook is looking
# at, and this is the half that was wrong.
#
# THE BUG THIS EXISTS NOT TO REPEAT (aria.fm-72ck): the hook built
# range="$local_sha" for a new branch and passed it to `git diff --name-only`.
# With ONE argument git diffs the WORKING TREE against that commit, which on a
# clean tree is empty — so every FIRST push of a branch reported "nothing to
# check" and skipped the container entirely. The push that most needs checking
# was the only one guaranteed not to get it, and it looked like a fast pass.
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

  # Ask by EXCLUSION rather than by assembling a range by hand: "reachable
  # from what I am pushing, but not from what the remote already has". One
  # expression covers a new branch, an update to an existing one, and a remote
  # tip we have not fetched — and unlike `git diff <sha>` it cannot quietly
  # degrade into a working-tree comparison when it is handed something
  # unexpected.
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

# Nothing on stdin at all (a manual run, say) means nobody told us what is
# being pushed. Look at the last commit rather than reporting an empty push:
# a wrong "nothing to check" is the failure this file is named after.
if [ "$saw_ref" -eq 0 ]; then
  git diff --name-only HEAD~1 HEAD 2>/dev/null
fi
