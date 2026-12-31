#!/usr/bin/env bash
# Build the native release (aria.fm-i24e.2): `mygo build` compiles cmd/aria.fm
# and packages it per platform (mygo.json at the root describes the app), and
# this script renames what it writes to the asset names the release job, the
# site's download links and the self-updaters of installs in the field already
# look for, and adds the two artifacts mygo does not make: the Linux tarball
# for AUR/RPM and the AppImage.
#
# Usage: scripts/package-native.sh [VERSION] [PLATFORM]
#   VERSION  defaults to `git describe` (e.g. v0.9.0). Linked in as
#            aria.fm/app.version, which About and the self-updater report.
#   PLATFORM linux|mac|win (default: linux).
#            linux  TARGET_ARCH=x86_64|aarch64 (default: the host's) — any
#                   host cross-builds it: the app is cgo-free.
#            win    any host; the installer needs makensis (apt install nsis).
#            mac    on a Mac only: signing, the dmg and notarization need it.
#
# Outputs, all under dist/:
#   linux  aria-fm-<tag>-linux-<arch>.tar.gz, aria.fm-<ver>[-arm64].AppImage,
#          aria-fm_<ver>_<amd64|arm64>.deb
#   win    aria-fm-setup-<tag>.exe
#   mac    mac/aria-fm-<tag>-mac-{arm64,universal}.{dmg,zip}
#
# Every one of them carries LICENSE and THIRD-PARTY-NOTICES.txt as files
# (aria.fm-i24e.19.52); the notices are also inside the executable, which is
# what Preferences > About opens.
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo 0.0.0-dev)}"
PLATFORM="${2:-linux}"
BARE="${VERSION#v}"
OUT="dist/native"
NOTICES=THIRD-PARTY-NOTICES.txt
NOTICES_NAME="$(basename "$NOTICES")"

case "$PLATFORM" in linux|mac|win) ;; *)
  echo "unknown platform: $PLATFORM (want linux|mac|win)" >&2; exit 2 ;;
esac

# A release ships without MyGo's inspector of native UI and the development
# handle checks that come with it. `mygo build` links them out with -tags
# mygo_noinspector, unless MYGO_INSPECTOR=1 is in the environment, which a
# release must not inherit; no_inspector then reads the tag back out of what
# was built, so a change in mygo can't drop it unseen (aria.fm-i24e.19.51).
[ "${MYGO_INSPECTOR:-}" != "1" ] || {
  echo "package-native: MYGO_INSPECTOR=1 keeps MyGo's inspector in the build; unset it for a release" >&2; exit 2; }
no_inspector() {  # <executable>
  go version -m "$1" | grep -qE 'build[[:space:]]+-tags=([^[:space:]]*,)?mygo_noinspector(,|$)' || {
    echo "package-native: $1 was not built with -tags mygo_noinspector; MyGo's inspector would ship" >&2; exit 1; }
}

# AppImage tooling, pinned by sha256 like the cdylib: appimagetool runs on the
# build host (x86_64 in CI), the runtime is the target arch's. The static
# type2 runtime needs no libfuse2 on the user's machine.
APPIMAGETOOL_URL="https://github.com/AppImage/appimagetool/releases/download/1.9.1/appimagetool-x86_64.AppImage"
APPIMAGETOOL_SHA="ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0"
RUNTIME_BASE="https://github.com/AppImage/type2-runtime/releases/download/20251108"
RUNTIME_SHA_x86_64="2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d"
RUNTIME_SHA_aarch64="00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444"

echo "==> packaging aria.fm ${VERSION} (${PLATFORM}) — native"

# A release build must come from the commit the tag points at, and only the
# REMOTE is authoritative: a local tag can be stale after an upstream re-cut.
# Skipped when VERSION is not a release or release-candidate tag shape.
if printf '%s' "$VERSION" | grep -qE '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$'; then
  # `|| true`: under set -e a failed lookup would end the build silently
  # (aria.fm-suq4). A reachable remote that disagrees with HEAD still refuses.
  remote_sha="$(git ls-remote origin "refs/tags/${VERSION}^{}" 2>/dev/null | awk '{print $1}' || true)"
  head_sha="$(git rev-parse HEAD 2>/dev/null || true)"
  if [ -z "$remote_sha" ]; then
    echo "WARNING  ${VERSION} is not on the remote — cannot confirm this build matches the tag" >&2
  elif [ "$remote_sha" != "$head_sha" ]; then
    echo "REFUSING to build ${VERSION} from the wrong commit." >&2
    echo "  HEAD is        ${head_sha}" >&2
    echo "  origin ${VERSION} is ${remote_sha}" >&2
    echo "  Fix with: git fetch --tags --force origin && git checkout --detach ${VERSION}" >&2
    exit 1
  else
    echo "==> building ${VERSION} from ${head_sha} — matches origin"
  fi
fi

# mygo.json carries the version mygo links in and names the packages after;
# it is stamped for this build and put back on the way out, as is the
# go:embed cdylib, whose last-staged arch would otherwise stick and break
# `go build` and `go test` here on a foreign-arch stage (aria.fm-erpd).
cp mygo.json mygo.json.orig
cleanup() {
  local rc=$?
  mv -f mygo.json.orig mygo.json
  rm -rf resources/windows-amd64
  rm -f resources/LICENSE "resources/$NOTICES_NAME"
  case "$(uname -s)" in
    Darwin) scripts/fetch-librespot-ffi.sh darwin "$(uname -m)" >/dev/null || restage_warn "darwin $(uname -m)" ;;
    Linux)  scripts/fetch-librespot-ffi.sh linux "$(uname -m)"  >/dev/null || restage_warn "linux $(uname -m)" ;;
  esac
  return $rc
}
restage_warn() {
  echo "WARNING  could not restage the host cdylib; local builds here will fail" >&2
  echo "         at dlopen until you run: scripts/fetch-librespot-ffi.sh $1" >&2
}
trap cleanup EXIT
jq --arg v "$BARE" '.version = $v' mygo.json.orig > mygo.json

# The app's license and the third-party notices, as files in every package.
# mygo ships what is in resources/ with the app on every platform: beside the
# executable in the deb (/opt/aria-fm) and the Windows install folder, in
# Contents/Resources of the macOS bundle. The tarball and the AppImage are
# assembled below and take them from the same two sources. The notices file
# is committed and held current by TestNoticesAreCurrent (notices_test.go).
[ -s "$NOTICES" ] || { echo "package-native: $NOTICES is missing or empty" >&2; exit 1; }
mkdir -p resources
install -m644 LICENSE resources/LICENSE
install -m644 "$NOTICES" "resources/$NOTICES_NAME"

# MYGO_LDFLAGS come after mygo's own -ldflags, so this -X lands.
export MYGO_LDFLAGS="-X aria.fm/app.version=${VERSION}"
# The integration ids are linked in when the release environment carries them
# (aria.fm-becq, aria.fm-o7x6). Without them the build says so in Preferences
# ▸ Connections rather than offering a button that cannot work.
[ -n "${ARIA_LASTFM_API_KEY:-}" ] && MYGO_LDFLAGS+=" -X aria.fm/internal/scrobble/lastfm.apiKey=${ARIA_LASTFM_API_KEY}"
[ -n "${ARIA_LASTFM_SECRET:-}" ] && MYGO_LDFLAGS+=" -X aria.fm/internal/scrobble/lastfm.apiSecret=${ARIA_LASTFM_SECRET}"
[ -n "${ARIA_DISCORD_CLIENT_ID:-}" ] && MYGO_LDFLAGS+=" -X aria.fm/internal/discord.clientID=${ARIA_DISCORD_CLIENT_ID}"
for v in ARIA_LASTFM_API_KEY ARIA_DISCORD_CLIENT_ID; do
  [ -n "${!v:-}" ] || echo "package-native: $v is unset; this build has no ${v#ARIA_} and says so in Preferences" >&2
done
mygo() { go run github.com/egoist/mygo/cmd/mygo "$@"; }

# fetch_pinned <url> <sha256> <dest>
fetch_pinned() {
  [ -f "$3" ] && echo "$2  $3" | sha256sum -c --status && return 0
  curl -fsSL "$1" -o "$3.part"
  echo "$2  $3.part" | sha256sum -c --status || {
    echo "package-native: $(basename "$1") does not match its pinned sha256" >&2; exit 1; }
  mv "$3.part" "$3"; chmod +x "$3"
}

if [ "$PLATFORM" = "linux" ]; then
  case "${TARGET_ARCH:-$(uname -m)}" in
    x86_64|amd64)  ARCH=x86_64;  GOARCH=amd64; APPIMAGE="aria.fm-${BARE}.AppImage" ;;
    aarch64|arm64) ARCH=aarch64; GOARCH=arm64; APPIMAGE="aria.fm-${BARE}-arm64.AppImage" ;;
    *) echo "unsupported linux arch: ${TARGET_ARCH:-$(uname -m)} (want x86_64|aarch64)" >&2; exit 2 ;;
  esac
  scripts/fetch-librespot-ffi.sh linux "$ARCH"
  rm -rf "$OUT/linux-$GOARCH"
  mygo build -platform "linux/$GOARCH"
  BUILT="$OUT/linux-$GOARCH"
  no_inspector "$BUILT/aria-fm"

  # mygo writes the desktop entry and has no setting for these two keys, so
  # they are added to the one the tarball (AUR, RPM) and the AppImage ship.
  # Keywords: a search for "Spotify" finds the app, as with the Electron
  # packages. StartupWMClass: the program name main sets (cmd/aria.fm
  # desktopID), so a shell that matches windows by class finds this entry
  # (aria.fm-i24e.19.51).
  desktop_key() { grep -q "^${2%%=*}=" "$1" || printf '%s\n' "$2" >> "$1"; }
  desktop_key "$BUILT/aria-fm.desktop" 'Keywords=Spotify;Music;Player;Streaming;'
  desktop_key "$BUILT/aria-fm.desktop" 'StartupWMClass=aria-fm'

  # The deb is built inside mygo, with its own copy of the desktop entry and
  # no maintainer scripts, and mygo has no setting for either. cmd/finish-deb
  # gives that entry every key the one above has and it lacks (its Exec stays
  # its own path), and adds packaging/deb/postinst, which clears the
  # /usr/bin/aria-shell alternative the 0.8.x packages left (aria.fm-i24e.25).
  # mygo also files every app under "Section: utils", writes no Homepage and
  # installs no copyright file: finish-deb sets the section the 0.8.x packages
  # were in and the homepage the metainfo gives, and makes
  # /usr/share/doc/aria-fm/copyright, in Debian's machine-readable format,
  # from LICENSE and the notices (aria.fm-i24e.33).
  # Debian names the arch amd64/arm64, as GOARCH does. The glob: mygo writes a
  # prerelease's version the Debian way (0.9.0~rc1), a tag's as it is.
  cp "$BUILT"/aria-fm_*_"${GOARCH}".deb "dist/aria-fm_${BARE}_${GOARCH}.deb"
  go run ./cmd/finish-deb -deb "dist/aria-fm_${BARE}_${GOARCH}.deb" \
    -script packaging/deb/postinst \
    -keys-from "$BUILT/aria-fm.desktop" \
    -field 'Section: sound' \
    -field 'Homepage: https://aria.fm' \
    -license LICENSE -notices "$NOTICES" \
    -upstream-name aria.fm \
    -upstream-contact https://aria.fm/support \
    -source https://gitlab.com/cmdly/aria.fm

  # The tarball AUR and RPM build from: the executable, its desktop entry and
  # icon, the AppStream metadata, the license and the third-party notices, in
  # one directory named after the archive.
  NAME="aria-fm-${VERSION}-linux-${ARCH}"
  STAGE="dist/${NAME}"
  rm -rf "$STAGE"; mkdir -p "$STAGE"
  install -m755 "$BUILT/aria-fm" "$STAGE/aria-fm"
  install -m644 "$BUILT/aria-fm.desktop" "$BUILT/aria-fm.png" LICENSE "$NOTICES" "$STAGE/"
  # One source of truth for the metadata: the flatpak's, with the desktop id
  # the packages install. The grep catches a sed that matched nothing.
  sed 's|<launchable type="desktop-id">fm\.aria\.Client\.desktop</launchable>|<launchable type="desktop-id">aria-fm.desktop</launchable>|' \
    packaging/flatpak/fm.aria.Client.metainfo.xml > "$STAGE/fm.aria.Client.metainfo.xml"
  grep -q '<launchable type="desktop-id">aria-fm.desktop</launchable>' "$STAGE/fm.aria.Client.metainfo.xml" || {
    echo "package-native: metainfo launchable rewrite matched nothing —" \
         "did packaging/flatpak/fm.aria.Client.metainfo.xml change shape?" >&2
    exit 1
  }
  tar -C dist -czf "dist/${NAME}.tar.gz" "$NAME"

  # The AppImage: the self-updating Linux install (internal/updater replaces
  # $APPIMAGE), so the name must stay what installs in the field look for.
  TOOLS="dist/.appimage-tools"; mkdir -p "$TOOLS"
  fetch_pinned "$APPIMAGETOOL_URL" "$APPIMAGETOOL_SHA" "$TOOLS/appimagetool"
  sha_var="RUNTIME_SHA_${ARCH}"
  fetch_pinned "$RUNTIME_BASE/runtime-$ARCH" "${!sha_var}" "$TOOLS/runtime-$ARCH"
  APPDIR="dist/aria-fm.AppDir"
  rm -rf "$APPDIR"; mkdir -p "$APPDIR"
  install -m755 "$BUILT/aria-fm" "$APPDIR/aria-fm"
  ln -s aria-fm "$APPDIR/AppRun"
  install -m644 "$BUILT/aria-fm.desktop" "$BUILT/aria-fm.png" LICENSE "$NOTICES" "$APPDIR/"
  ln -s aria-fm.png "$APPDIR/.DirIcon"
  # Extract-and-run: CI containers have no FUSE to mount appimagetool with.
  APPIMAGE_EXTRACT_AND_RUN=1 ARCH="$ARCH" "$TOOLS/appimagetool" --no-appstream \
    --runtime-file "$TOOLS/runtime-$ARCH" "$APPDIR" "dist/$APPIMAGE"
  rm -rf "$APPDIR"

  echo "==> done"
  ls -la "dist/${NAME}.tar.gz" "dist/$APPIMAGE" "dist/aria-fm_${BARE}_${GOARCH}.deb"
  exit 0
fi

if [ "$PLATFORM" = "win" ]; then
  # No go:embed on windows: the loader takes librespot_ffi.dll from beside
  # the executable, where mygo puts resources/windows-amd64.
  scripts/fetch-librespot-ffi.sh windows
  mkdir -p resources/windows-amd64
  cp internal/librespot/embedded/librespot_ffi.dll resources/windows-amd64/
  rm -rf "$OUT/windows-amd64"
  mygo build -platform windows/amd64
  # mygo skips the installer with a note when makensis is missing; a release
  # without it would link a 404.
  SETUP="$(ls "$OUT"/windows-amd64/aria-fm-setup-*-amd64.exe 2>/dev/null | head -1)"
  [ -n "$SETUP" ] || { echo "package-native: no installer in $OUT/windows-amd64 (is makensis installed?)" >&2; exit 1; }
  cp "$SETUP" "dist/aria-fm-setup-${VERSION}.exe"
  echo "==> done"
  ls -la "dist/aria-fm-setup-${VERSION}.exe"
  exit 0
fi

# mac: an arm64 app and a universal one, each a dmg and a zip; the zip is what
# an in-place update applies (aria.fm-qcdr). Signed here with the Developer
# ID, notarized by scripts/mac-notarize.sh, checked by
# scripts/verify-mac-signature.sh.
[ "$(uname -s)" = "Darwin" ] || { echo "package-native: mac builds run on a Mac" >&2; exit 2; }
# shellcheck source=scripts/mac-identity.sh
. scripts/mac-identity.sh
ID="$(mac_signing_identity "${ARIA_SIGNING_KEYCHAIN:-$HOME/Library/Keychains/aria-signing.keychain-db}")" || exit 1
MAC="dist/mac"
rm -rf "$MAC"; mkdir -p "$MAC"
# A locked keychain fails codesign with an errSecInternalComponent that never
# mentions keychains (aria.fm-amj2).
scripts/mac-signing-keychain.sh unlock

# The cdylib is go:embedded, one file for every compile of a build, and a
# universal build compiles both arches in one run: so the universal app
# embeds a universal dylib, and the arm64 app the arm64 one.
EMB="internal/librespot/embedded/librespot_ffi.dylib"
# One command per line: set -e ignores a failure left of &&, so `fetch &&
# cp` let a failed fetch through to die later at lipo (aria.fm-i24e.15).
scripts/fetch-librespot-ffi.sh darwin x86_64
cp "$EMB" "$MAC/.x86_64.dylib"
scripts/fetch-librespot-ffi.sh darwin arm64
cp "$EMB" "$MAC/.arm64.dylib"

build_mac() {  # <mygo platform> <asset arch>
  local dir="$OUT/darwin-${1#darwin/}"
  rm -rf "$dir"
  mygo build -platform "$1" -sign "$ID" -skip-notarize
  mkdir -p "$MAC/mac-$2"
  ditto "$dir/aria.fm.app" "$MAC/mac-$2/aria.fm.app"
  cp "$dir"/aria-fm-*.dmg "$MAC/aria-fm-${VERSION}-mac-$2.dmg"
  ditto -c -k --keepParent "$MAC/mac-$2/aria.fm.app" "$MAC/aria-fm-${VERSION}-mac-$2.zip"
}
build_mac darwin/arm64 arm64
lipo -create "$MAC/.arm64.dylib" "$MAC/.x86_64.dylib" -output "$EMB"
build_mac darwin/universal universal
rm -f "$MAC"/.*.dylib

if [ "${ARIA_SKIP_NOTARIZE:-0}" = "1" ]; then
  echo "==> ARIA_SKIP_NOTARIZE=1 — not notarizing; the verification below will refuse these"
else
  ARIA_MAC_OUT="$MAC" scripts/mac-notarize.sh "$VERSION" || {
    echo "REFUSED — notarization failed. Do not publish." >&2; exit 1; }
fi

# Must not be skipped: a signing step can fail while the build continues and
# `codesign --verify` still passes (aria.fm-9fwz).
if ! scripts/verify-mac-signature.sh "$MAC"/*"$VERSION"*.dmg "$MAC"/*"$VERSION"*.zip; then
  echo "REFUSED — these artifacts are not properly signed. Do not publish." >&2
  exit 1
fi
echo "==> done"
ls -la "$MAC"/*.dmg "$MAC"/*.zip
