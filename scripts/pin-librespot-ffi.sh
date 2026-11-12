#!/usr/bin/env bash
# Regenerate librespot-ffi.sha256 for the version in librespot-ffi.version
# (aria.fm-kpfi). Run it in the commit that bumps the version: it downloads
# every artifact the fetch script can ask for and records its sha256.
#
# This trusts the registry once, at bump time, so the bump's diff is where the
# hashes get looked at. Every fetch after that has to match them.
set -euo pipefail
cd "$(dirname "$0")/.."

# gitlab_curl: curl, authenticated to gitlab.com when a credential is at hand.
# Six anonymous downloads in a row count against GitLab's per-address limit
# for anonymous traffic, which has locked this machine out before
# (aria.fm-a4dg); the fetch script has used the helper since, and this one
# does now (aria.fm-i24e.33). A refused credential is retried without.
# shellcheck source=scripts/gitlab-curl.sh
. scripts/gitlab-curl.sh

VER="$(tr -d '[:space:]' < librespot-ffi.version)"
# LIBRESPOT_FFI_BASE_URL points the downloads elsewhere, as it does for the
# fetch script (the test uses a file:// registry).
BASE="${LIBRESPOT_FFI_BASE_URL:-https://gitlab.com/api/v4/projects/cmdly%2Flibrespot-ffi/packages/generic/librespot-ffi/${VER}}"
ARTIFACTS=(
  liblibrespot_ffi-darwin-arm64.dylib
  liblibrespot_ffi-darwin-x86_64.dylib
  liblibrespot_ffi-linux-aarch64.so
  liblibrespot_ffi-linux-x86_64.so
  librespot_ffi.dll
)
# The license texts of the Rust crates linked into the cdylib, which the app's
# notices carry (aria.fm-i24e.25; notices_test.go generates them from the
# tracked copy below). A librespot-ffi version that publishes them has this
# artifact beside its libraries: it is pinned like them and its text replaces
# the tracked copy, the published one being the one to ship. For a version
# that publishes none, the copy is made here from that tag's Cargo.lock by
# scripts/gen-crate-notices.sh. Its first line names the version it was made
# for, so a copy made for the version being pinned is kept, and one left
# from another version is removed: it would be shipped as this one's.
NOTICES_ARTIFACT="librespot-ffi-THIRD-PARTY-NOTICES.txt"
NOTICES_DEST="packaging/licenses/librespot-ffi-crates.txt"

hash_file() {
  if command -v sha256sum >/dev/null; then
    sha256sum "$1" | cut -d' ' -f1
  else
    shasum -a 256 "$1" | cut -d' ' -f1
  fi
}

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT INT TERM
{
  sed -n '/^# version:/q;p' librespot-ffi.sha256
  echo "# version: ${VER}"
  for a in "${ARTIFACTS[@]}"; do
    echo "==> ${a}" >&2
    gitlab_curl --fail -sSL "${BASE}/${a}" -o "$TMP/$a"
    if command -v sha256sum >/dev/null; then
      sha256sum "$TMP/$a" | cut -d' ' -f1 | tr -d '\n'
    else
      shasum -a 256 "$TMP/$a" | cut -d' ' -f1 | tr -d '\n'
    fi
    echo "  ${a}"
  done
  # Optional, and only "not published" may pass for absent: any other
  # failure would drop the crates' notices from the app without a word.
  echo "==> ${NOTICES_ARTIFACT}" >&2
  # --fail, so that gitlab_curl retries a refused credential without it; a
  # status then comes back as curl's exit 22. With a retry there are two
  # statuses on stdout, and the last is the answer.
  rc=0
  code="$(gitlab_curl --fail -sSL -o "$TMP/notices" -w '%{http_code}\n' "${BASE}/${NOTICES_ARTIFACT}" | tail -n 1)" || rc=$?
  case "${rc}:${code}" in
    0:200|0:000) [ -s "$TMP/notices" ] || { echo "error: ${NOTICES_ARTIFACT} is published empty" >&2; exit 1; }
                 echo "$(hash_file "$TMP/notices")  ${NOTICES_ARTIFACT}" ;;
    # 404 from the registry; 37 is curl's "no such file" for file://.
    22:404|37:*) rm -f "$TMP/notices" ;;
    *) echo "error: fetching ${NOTICES_ARTIFACT}: curl exit ${rc}, HTTP ${code}" >&2; exit 1 ;;
  esac
} > "$TMP/pins"
mv "$TMP/pins" librespot-ffi.sha256
echo "==> wrote librespot-ffi.sha256 for ${VER}" >&2
if [ -f "$TMP/notices" ]; then
  mkdir -p "$(dirname "$NOTICES_DEST")"
  mv "$TMP/notices" "$NOTICES_DEST"
  echo "==> wrote ${NOTICES_DEST}: the crates' notices ${VER} publishes" >&2
elif [ "$(head -n 1 "$NOTICES_DEST" 2>/dev/null)" = "librespot-ffi ${VER}: third-party Rust crates" ]; then
  echo "==> ${VER} publishes no ${NOTICES_ARTIFACT}; kept ${NOTICES_DEST}, which was made for ${VER}" >&2
else
  rm -f "$NOTICES_DEST"
  echo "==> ${VER} publishes no ${NOTICES_ARTIFACT}, and ${NOTICES_DEST} was not made for ${VER}: removed." >&2
  echo "    Make it now, or go test fails: scripts/gen-crate-notices.sh" >&2
fi
echo "==> then regenerate the app's notices for ${VER}: go test . -run TestNoticesAreCurrent -update" >&2
