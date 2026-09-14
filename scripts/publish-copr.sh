#!/usr/bin/env bash
# Publish aria-fm to COPR (https://copr.fedorainfracloud.org/coprs/cmdly/aria-fm).
# Idempotent end-to-end flow for a release:
#
#   1.  Bumps packaging/rpm/aria-fm.spec and the Flatpak metainfo to <version>,
#       commits them on a branch, opens an MR into main, and merges it. COPR
#       builds the SRPM from the repo (SCM source -> rpkg), and rpkg fetches the
#       Source0/Source1 tarballs via spectool using %{version} — so the spec
#       MUST point at a release whose tarballs are already published, and that
#       bump MUST be on main before the build is triggered. The step is skipped
#       (no MR) when the spec is already at <version>.
#   2.  Ensures the cmdly/aria-fm COPR project exists with the Fedora chroots.
#   3.  Ensures the aria-fm package is configured as an SCM source pointing at
#       the repo's packaging/rpm/aria-fm.spec.
#   4.  Triggers a build of the default branch and waits for it to finish.
#
# Needs:
#   - `copr-cli` authenticated (credentials in ~/.config/copr)
#   - `glab` authenticated as the repo owner (cmdly) in ~/.config/glab-cli.
#     This script deliberately strips GITLAB_TOKEN before calling glab: an
#     exported token for a different account silently overrides the config
#     token and MR creation 403s with "you are not a member of the project".
#   - the repo to be pushable over SSH (origin uses git@gitlab.com)
#
# The GitLab webhook (tag push -> rebuild) is a one-time manual step after the
# project exists; this script only turns on --webhook-rebuild so the package
# honors it. See packaging/README.md.
#
# Usage: scripts/publish-copr.sh <version>   # e.g. 0.6.6 or v0.6.6
set -euo pipefail
cd "$(dirname "$0")/.."

RAW="${1:?usage: publish-copr.sh <version>   (e.g. 0.6.6)}"
PKGVER="${RAW#v}"
PROJECT="cmdly/aria-fm"
GLAB_REPO="cmdly/aria.fm"
SPEC=packaging/rpm/aria-fm.spec
META=packaging/flatpak/fm.aria.Client.metainfo.xml
BASE="https://gitlab.com/api/v4/projects/cmdly%2Faria.fm/packages/generic/aria-fm/v${PKGVER}"
# Order matters: fedora-rawhide first is fine, but keep the arch pairings so a
# single SRPM (both arch tarballs) is built in every chroot.
CHROOTS=(
  fedora-43-x86_64   fedora-43-aarch64
  fedora-44-x86_64   fedora-44-aarch64
  fedora-rawhide-x86_64 fedora-rawhide-aarch64
)

# glab() -> use the configured cmdly token, never GITLAB_TOKEN (see header).
# `env` execs a real binary, so it cannot run the `command` builtin — the old
# form died with "env: 'command': No such file or directory" (exit 127, empty
# stdout), which the callers' 2>/dev/null turned into a bare JSON parse error.
# Resolve the binary path once instead; that also keeps the wrapper from
# recursing into itself.
GLAB_BIN="$(command -v glab)" || { echo "glab not found in PATH" >&2; exit 1; }
glab() { env -u GITLAB_TOKEN "$GLAB_BIN" --repo "$GLAB_REPO" "$@"; }

# -- step 1: the release's tarballs must exist before we can even build a
# spec that references them; abort early with the tree untouched otherwise.
for a in x86_64 aarch64; do
  url="${BASE}/aria-fm-v${PKGVER}-linux-${a}.tar.gz"
  echo "==> checking ${url}"
  curl -fsSI "$url" >/dev/null || {
    echo "error: ${a} tarball for v${PKGVER} not published yet." >&2
    echo "       wait for the release pipeline, then rerun." >&2
    exit 1
  }
done

# -- step 1b: NOTHING IS ANNOUNCED UNTIL EVERY PUBLISHED ASSET VERIFIES.
#
# A COPR build is an announcement: once it lands, people install
# from it. The check above only asks whether the artifacts are THERE, which is
# a different question from whether they are signed — v0.7.2 shipped with four
# unsigned artifacts and nothing downstream noticed.
#
# The full sweep, not --list: --list only asks whether a .minisig was
# published, so a signature that does not verify against the key compiled into
# the updater still reads as "signed". The sweep also re-derives the asset list
# from the registry rather than sharing one with sign-release.sh, which is the
# whole reason it can catch what signing skipped (aria.fm-wljb).
#
# Yes, this re-downloads artifacts sign-release.sh already swept. That is the
# point: the gate is worth having precisely because it does not take the
# earlier run's word for it, and releases are rare enough that the bandwidth is
# not the expensive part.
echo "==> verifying every published v${PKGVER} asset before publishing"
if ! scripts/verify-release-signatures.sh "v${PKGVER}"; then
  echo >&2
  echo "refusing to publish v${PKGVER}: the signature sweep failed." >&2
  echo "Run scripts/sign-release.sh v${PKGVER} and re-run this script once the" >&2
  echo "sweep is clean. Do not publish around this — an unsigned artifact that" >&2
  echo "reaches a package repo is one users install without any check at all." >&2
  exit 1
fi

# -- step 2: bump spec + metainfo on main via MR, if not already there.
# Check origin/main, not the working tree: the bump is applied to origin/main in
# a scratch worktree, so a local checkout on some other branch would say "needs
# bumping" forever (or, worse, skip a bump main actually needs).
needs_bump=0
git fetch -q origin main
git show "origin/main:${SPEC}" | grep -q "^Version:[[:space:]]*${PKGVER}\$" || needs_bump=1
git show "origin/main:${META}" | grep -q "<release version=\"${PKGVER}\" " || needs_bump=1

if [ "$needs_bump" -eq 1 ]; then
  scratch="$(mktemp -d)"
  cleanup() { git worktree remove --force "$scratch" 2>/dev/null || true; rm -rf "$scratch"; }
  trap cleanup EXIT

  echo "==> bumping ${SPEC} + ${META} to ${PKGVER}"
  git fetch -q origin main
  # -B, not --detach: the push below sends "$branch", so the worktree has to be
  # ON that branch. With a detached HEAD the commit lands on no ref and the push
  # fails with "src refspec ... does not match any". -B (not -b) so a re-run
  # after a failed attempt resets the existing branch instead of erroring.
  branch="chore/packaging-rpm-${PKGVER}"
  git worktree add --quiet -B "$branch" "$scratch" origin/main

  python3 - "$scratch/$SPEC" "$scratch/$META" "$PKGVER" <<'PY'
import re, sys
from datetime import date
spec, meta, ver = sys.argv[1:4]
long = date.today().strftime("%a %b %-d %Y")
short = date.today().strftime("%Y-%m-%d")

s = open(spec).read()
s = re.sub(r"^Version:\s+.*$", f"Version:        {ver}", s, count=1, flags=re.M)
entry = f"* {long} Kaylin Aurora <kaylin@cmdly.dev> - {ver}-1\n- Update to {ver}.\n\n"
s = re.sub(r"^%changelog\n", "%changelog\n" + entry, s, count=1, flags=re.M)
open(spec, "w").write(s)

m = open(meta).read()
m = re.sub(r"(<releases>\n)", f'<releases>\n    <release version="{ver}" date="{short}"/>\n', m, count=1)
open(meta, "w").write(m)
PY

  git -C "$scratch" add packaging/rpm/aria-fm.spec packaging/flatpak/fm.aria.Client.metainfo.xml
  git -C "$scratch" commit -q -m "chore(packaging): bump RPM spec and AppStream releases to ${PKGVER}"

  git -C "$scratch" push -q -u origin "$branch"

  mr_iid="$(glab mr list --source-branch "$branch" --target-branch main --output json 2>/dev/null \
    | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d[0]["iid"] if d else "")')"
  if [ -z "$mr_iid" ]; then
    url="$(glab mr create --source-branch "$branch" --target-branch main \
      --title "chore(packaging): bump RPM spec and AppStream releases to ${PKGVER}" \
      --description "Before COPR can build v${PKGVER}, the repo spec must say ${PKGVER}: \
COPR's SCM build clones the repo and rpkg fetches Source0/Source1 via spectool \
using %{version}. The tag ships the previous version's spec, so the build must \
target main after this lands. No source changes." | tail -1)"
    mr_iid="$(printf '%s\n' "$url" | grep -o '[0-9]\+$')"
  fi
  # MERGE WHEN THE PIPELINE SUCCEEDS, not now. The project sets
  # only_allow_merge_if_pipeline_succeeds, so an immediate merge is refused
  # with a bare "405 Method Not Allowed" while CI is still running — which
  # reads like a permissions failure and aborts the release step even though
  # nothing is wrong. --when-pipeline-succeeds asks GitLab to do it once the
  # pipeline is green, which is what was wanted in the first place.
  #
  # --yes because this runs unattended; without it glab prompts and the script
  # hangs where it used to fail.
  echo "==> merging MR !${mr_iid} (when the pipeline succeeds)"
  if ! glab mr merge "$mr_iid" --when-pipeline-succeeds --yes >/dev/null 2>&1; then
    # Older glab, or a pipeline that already finished: fall back to merging
    # directly rather than failing the release over the flag's availability.
    glab mr merge "$mr_iid" --yes >/dev/null || {
      echo "could not merge MR !${mr_iid} — merge it by hand once its pipeline is green" >&2
      echo "  https://gitlab.com/cmdly/aria.fm/-/merge_requests/${mr_iid}" >&2
      exit 1
    }
  fi

  # WAITING IS REQUIRED, NOT OPTIONAL. Step 4 points COPR at the repo and
  # step 5 builds the DEFAULT BRANCH, so the version bump has to be on main
  # before the build is triggered — otherwise COPR builds the previous
  # version and reports success.
  #
  # The old wait was 30 x 2s. That was right when the merge was immediate; with
  # merge-when-pipeline-succeeds it lands when CI does, which is minutes. A
  # 60-second timeout would fail every release while everything was working.
  bump="$(git -C "$scratch" rev-parse HEAD)"
  echo "==> waiting for the bump to land on main (merges when CI is green)"
  landed=0
  for i in $(seq 1 120); do          # 120 x 10s = 20 minutes
    git fetch -q origin main
    if git merge-base --is-ancestor "$bump" origin/main 2>/dev/null; then
      landed=1
      echo "    landed after $(((i - 1) * 10))s"
      break
    fi
    # A heartbeat every minute: a silent 20-minute wait is indistinguishable
    # from a hang, and someone will kill it.
    #
    # Written as an `if` rather than `[ ... ] && echo`, which under `set -e`
    # only survives because another command follows it in the loop body.
    if [ $((i % 6)) -eq 0 ]; then
      echo "    still waiting ($(((i - 1) * 10))s) — MR !${mr_iid}"
    fi
    sleep 10
  done
  if [ "$landed" -ne 1 ]; then
    echo >&2
    echo "the bump has not reached main after 20 minutes." >&2
    echo "  MR: https://gitlab.com/cmdly/aria.fm/-/merge_requests/${mr_iid}" >&2
    echo "It is set to merge when its pipeline succeeds, so this is usually a" >&2
    echo "slow or failed pipeline rather than a merge problem. COPR builds the" >&2
    echo "default branch, so re-run this script once the MR has landed." >&2
    exit 1
  fi
  cleanup
  trap - EXIT
else
  echo "==> ${SPEC} already at ${PKGVER}; skipping bump"
fi

# -- step 3: COPR project must exist. copr-cli exits non-zero on error, which
# under `set -euo pipefail` would mask a grep match in a pipeline — capture the
# output and test the message string instead.
project_out="$(copr-cli get "$PROJECT" 2>&1 || true)"
if [[ "$project_out" == *"does not exist"* ]]; then
  echo "==> creating COPR project ${PROJECT}"
  # --enable-net on: the SRPM build runs rpkg, which needs to fetch the two
  # arch tarballs from gitlab.com.
  chroot_args=()
  for c in "${CHROOTS[@]}"; do chroot_args+=(--chroot "$c"); done
  copr-cli create aria-fm \
    --description "Native Spotify desktop client for Linux (and Windows). Built from gitlab.com/cmdly/aria.fm; the SRPM ships both arch tarballs and %prep unpacks the one matching the build chroot." \
    --instructions "dnf copr enable cmdly/aria-fm && dnf install aria-fm" \
    --enable-net on \
    "${chroot_args[@]}"
else
  echo "==> COPR project ${PROJECT} already exists"
fi

# -- step 4: SCM package. rpkg clones the repo and spectool-fetches the sources
# from the spec, so the SRPM always matches the published tarballs.
if copr-cli list-package-names "$PROJECT" 2>&1 | grep -qx aria-fm; then
  echo "==> updating aria-fm SCM source"
  copr-cli edit-package-scm "$PROJECT" --name aria-fm \
    --clone-url "https://gitlab.com/${GLAB_REPO}.git" \
    --subdir packaging/rpm --spec aria-fm.spec \
    --webhook-rebuild on
else
  echo "==> adding aria-fm SCM source"
  copr-cli add-package-scm "$PROJECT" --name aria-fm \
    --clone-url "https://gitlab.com/${GLAB_REPO}.git" \
    --subdir packaging/rpm --spec aria-fm.spec \
    --webhook-rebuild on
fi

# -- step 5: trigger a build of the default branch and wait for it.
out="$(copr-cli build-package "$PROJECT" --name aria-fm --nowait 2>&1)"
echo "$out"
# Match both the "Build id: N" and "Created builds: N" spellings; || true so a
# no-match (exit 1 under pipefail) falls through to the list-builds fallback.
build_id="$(printf '%s\n' "$out" | grep -oE '(Build id|Created builds):? *[0-9]+' | grep -oE '[0-9]+' | tail -1 || true)"
if [ -z "$build_id" ]; then
  # Fall back to the newest build if build-package did not print an id.
  build_id="$(copr-cli list-builds "$PROJECT" --output-format json 2>/dev/null \
    | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d[0]["id"] if d else "")')"
fi
[ -n "$build_id" ] || { echo "error: could not determine the build id" >&2; exit 1; }

echo "==> build ${build_id} started; watching"
copr-cli watch-build "$build_id"
echo "==> build ${build_id} finished"
copr-cli monitor "$PROJECT"
