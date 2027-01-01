#!/usr/bin/env bash
# Publish aria-fm to COPR (https://copr.fedorainfracloud.org/coprs/cmdly/aria-fm).
# Idempotent end-to-end flow for a release:
#
#   1.  Checks the release tarballs are published and their signatures verify.
#   2.  Bumps packaging/rpm/aria-fm.spec and the Flatpak metainfo to <version>
#       in one commit pushed to main, skipping CI (skipped when main is already
#       there). COPR's SCM build has rpkg fetch Source0/Source1 using
#       %{version}, so the bump must be on main before the build is triggered.
#   3.  Ensures the cmdly/aria-fm COPR project exists with the Fedora chroots.
#   4.  Ensures the aria-fm package is an SCM source for that spec.
#   5.  Builds the default branch and waits for it to finish.
#
# Needs:
#   - `copr-cli` authenticated (credentials in ~/.config/copr)
#   - `go`, for the tests that read the bumped files
#   - push access to main over SSH (origin uses git@gitlab.com)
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

# No beta channel for COPR yet (aria.fm-pekr.10): a candidate published to the
# stable project would reach every Fedora user who updates.
case "$PKGVER" in *-*)
  echo "publish-copr: v$PKGVER is a pre-release; COPR has no beta channel (aria.fm-pekr.10)." >&2
  exit 2 ;;
esac
PROJECT="cmdly/aria-fm"
GLAB_REPO="cmdly/aria.fm"
BASE="https://gitlab.com/api/v4/projects/cmdly%2Faria.fm/packages/generic/aria-fm/v${PKGVER}"
# Keep the arch pairings: the single SRPM carries both arch tarballs and is
# built in every chroot.
CHROOTS=(
  fedora-43-x86_64   fedora-43-aarch64
  fedora-44-x86_64   fedora-44-aarch64
  fedora-rawhide-x86_64 fedora-rawhide-aarch64
)

. scripts/gitlab-curl.sh
. scripts/copr-bump.sh

# -- step 1: the release's tarballs must exist before we can even build a
# spec that references them; abort early with the tree untouched otherwise.
for a in x86_64 aarch64; do
  url="${BASE}/aria-fm-v${PKGVER}-linux-${a}.tar.gz"
  echo "==> checking ${url}"
  gitlab_curl -fsSI "$url" >/dev/null || {
    echo "error: ${a} tarball for v${PKGVER} not published yet." >&2
    echo "       wait for the release pipeline, then rerun." >&2
    exit 1
  }
done

# -- step 1b: a COPR build is an announcement, so every published asset must
# verify first (aria.fm-wljb). The full sweep, not --list: --list only checks
# that a .minisig exists, not that it verifies against the updater's key. It
# re-derives the asset list from the registry, independent of sign-release.sh,
# so it catches what signing skipped.
echo "==> verifying every published v${PKGVER} asset before publishing"
if ! scripts/verify-release-signatures.sh "v${PKGVER}"; then
  echo >&2
  echo "refusing to publish v${PKGVER}: the signature sweep failed." >&2
  echo "Run scripts/sign-release.sh v${PKGVER} and re-run this script once the" >&2
  echo "sweep is clean. Do not publish around this — an unsigned artifact that" >&2
  echo "reaches a package repo is one users install without any check at all." >&2
  exit 1
fi

# -- step 2: bump spec + metainfo on main, if not already there. Required:
# step 5 builds the default branch, so without the bump on main COPR builds
# the previous version and reports success. Check origin/main, not the working
# tree: the bump is made on origin/main in a scratch worktree, whatever branch
# is checked out locally.
git fetch -q origin main
if copr_bumped origin/main "$PKGVER"; then
  echo "==> main is already at ${PKGVER}; skipping bump"
else
  echo "==> bumping ${COPR_SPEC} + ${COPR_META} to ${PKGVER} on main (no CI)"
  copr_bump "$PKGVER" || exit 1
fi

# -- step 3: COPR project must exist. copr-cli exits non-zero here, which
# pipefail would turn into a failed grep, so test the captured message instead.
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
