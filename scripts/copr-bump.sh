# shellcheck shell=bash
# copr-bump.sh — source me. The version-bump half of publish-copr.sh: one
# commit on top of origin/main, pushed straight to main without CI
# (aria.fm-rac3).
#
# COPR is published after the release's own commit has passed CI, and the bump
# changes two packaging files. It used to go through an MR, which main only
# takes with a passing pipeline: up to 15 minutes to test nothing new. What
# does read those files is internal/repocheck, so that runs here first.

COPR_SPEC=packaging/rpm/aria-fm.spec
COPR_META=packaging/flatpak/fm.aria.Client.metainfo.xml

# copr_bumped REF VERSION — whether both files at REF already say VERSION.
copr_bumped() {
  local v="${2//./\\.}"
  git show "$1:${COPR_SPEC}" | grep "^Version:[[:space:]]*${v}\$" >/dev/null &&
    git show "$1:${COPR_META}" | grep "<release version=\"${v}\" " >/dev/null
}

# copr_bump_check DIR — the tests that read the two files. The skipped one
# wants the staged cdylib, which a fresh worktree does not have; it reads
# only documentation.
copr_bump_check() {
  (cd "$1" && go test -count=1 -skip '^TestLivingDocsNameFilesThatExist$' ./internal/repocheck)
}

# copr_bump VERSION — put the bump on origin's main. Nothing is pushed unless
# the edit took and the check passes. If main moves meanwhile the push is
# refused, and a re-run starts from the new main.
copr_bump() {
  local ver="$1" dir rc=0
  dir="$(mktemp -d)" || return 1
  _copr_bump_in "$dir" "$ver" || rc=1
  git worktree remove --force "$dir" 2>/dev/null
  rm -rf "$dir"
  return "$rc"
}

_copr_bump_in() {
  local dir="$1" ver="$2"
  git fetch -q origin main || return 1
  git worktree add --quiet --detach "$dir" origin/main || return 1
  python3 - "$dir/$COPR_SPEC" "$dir/$COPR_META" "$ver" <<'PY' || return 1
import re, sys
from datetime import date
spec, meta, ver = sys.argv[1:4]
long = date.today().strftime("%a %b %-d %Y")
short = date.today().strftime("%Y-%m-%d")

s = open(spec).read()
s = re.sub(r"^Version:\s+.*$", f"Version:        {ver}", s, count=1, flags=re.M)
entry = f"* {long} Cmdly - {ver}-1\n- Update to {ver}.\n\n"
s = re.sub(r"^%changelog\n", "%changelog\n" + entry, s, count=1, flags=re.M)
open(spec, "w").write(s)

m = open(meta).read()
m = re.sub(r"(<releases>\n)", f'<releases>\n    <release version="{ver}" date="{short}"/>\n', m, count=1)
open(meta, "w").write(m)
PY
  git -C "$dir" commit -q -m "chore(packaging): bump RPM spec and AppStream releases to ${ver}" \
    -- "$COPR_SPEC" "$COPR_META" || return 1
  if ! copr_bumped "$(git -C "$dir" rev-parse HEAD)" "$ver"; then
    echo "the bump to ${ver} did not take in ${COPR_SPEC} or ${COPR_META}; did one change shape?" >&2
    return 1
  fi
  if ! copr_bump_check "$dir"; then
    echo "the bump to ${ver} fails the packaging tests (above); nothing was pushed." >&2
    return 1
  fi
  if ! git -C "$dir" push -q -o ci.skip origin HEAD:refs/heads/main; then
    echo "origin refused the bump (above). If main moved meanwhile, re-run this script." >&2
    return 1
  fi
  git fetch -q origin main
}
