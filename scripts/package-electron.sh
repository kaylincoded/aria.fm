#!/usr/bin/env bash
# Build the Electron desktop release: a production aria-server sidecar (with
# the librespot cdylib and the built frontend embedded) packaged inside an
# Electron shell via electron-builder.
# See docs/research/electron-iris-migration-scope.md.
#
# Usage: scripts/package-electron.sh [VERSION] [PLATFORM]
#   VERSION  defaults to `git describe` (e.g. v0.2.5). Injected into the
#            sidecar via -ldflags so About + the self-updater report it.
#   PLATFORM one of linux|mac|win (default: linux). mac/win require building
#            on (or cross-compiling for) that OS — the Go sidecar is a native
#            binary, so it cannot be cross-built here without a toolchain.
#            win fetches the windows cdylib and stages librespot_ffi.dll
#            beside the sidecar (no go:embed on windows — it is a runtime
#            file the loader finds next to aria-server.exe).
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo 0.0.0-dev)}"
PLATFORM="${2:-linux}"

case "$PLATFORM" in
  linux) SERVER_OUT="build/bin/aria-server"; EB_FLAG="--linux"; GOOS="linux" ;;
  mac)   SERVER_OUT="build/bin/aria-server"; EB_FLAG="--mac";   GOOS="darwin" ;;
  win)   SERVER_OUT="build/bin/aria-server.exe"; EB_FLAG="--win"; GOOS="windows" ;;
  *) echo "unknown platform: $PLATFORM (want linux|mac|win)" >&2; exit 2 ;;
esac

# Linux arch is the host's unless TARGET_ARCH overrides it for a cross-build.
# It reaches FOUR places; missing any one yields a mislabeled or
# half-cross-built artifact:
#   LINUX_ARCH    the cdylib to fetch, and the tarball/asset name
#   LINUX_GOARCH  the sidecar's GOARCH
#   EB_ARCH_FLAG  electron-builder's target arch (it defaults to the HOST arch,
#                 which silently disagrees with GOARCH on a cross-build)
#   EB_UNPACKED   electron-builder's output dir, which is `linux-unpacked` for
#                 x64 but `linux-arm64-unpacked` for arm64 — read by both the
#                 asar gate and the tarball staging below.
LINUX_ARCH=""; LINUX_GOARCH=""; EB_ARCH_FLAG=""; EB_UNPACKED="linux-unpacked"
if [ "$PLATFORM" = "linux" ]; then
  case "${TARGET_ARCH:-$(uname -m)}" in
    x86_64|amd64)
      LINUX_ARCH="x86_64";  LINUX_GOARCH="amd64"
      EB_ARCH_FLAG="--x64";   EB_UNPACKED="linux-unpacked" ;;
    aarch64|arm64)
      LINUX_ARCH="aarch64"; LINUX_GOARCH="arm64"
      EB_ARCH_FLAG="--arm64"; EB_UNPACKED="linux-arm64-unpacked" ;;
    *) echo "unsupported linux arch: ${TARGET_ARCH:-$(uname -m)} (want x86_64|aarch64)" >&2; exit 2 ;;
  esac
  echo "==> linux target arch: ${LINUX_ARCH} (GOARCH=${LINUX_GOARCH})"
fi

echo "==> packaging aria.fm ${VERSION} (${PLATFORM}) — Electron shell"

echo "==> frontend build"
( cd frontend && bun install --frozen-lockfile && bun run build )

echo "==> stage frontend into go:embed dir (internal/webui/dist)"
rm -rf internal/webui/dist
cp -r frontend/dist internal/webui/dist

# A release build must come from the commit the tag points at, and only the
# REMOTE is authoritative: a local tag can be stale after an upstream re-cut,
# and then `git describe --exact-match` confirms the wrong commit. Skipped when
# VERSION is not a release tag shape.
if printf '%s' "$VERSION" | grep -qE '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
  # `|| true`: under set -e a failed lookup (no remote, network, credentials)
  # would end the build silently (aria.fm-suq4). A reachable remote that
  # disagrees with HEAD still refuses; only "could not ask" becomes a warning.
  remote_sha="$(git ls-remote origin "refs/tags/${VERSION}^{}" 2>/dev/null | awk '{print $1}' || true)"
  # Same guard (aria.fm-suq4). An empty head_sha never matches a non-empty
  # remote_sha, so the refusal below still refuses.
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


# restage_host_cdylib puts this checkout's go:embed cdylib back to the HOST
# arch on the way out (aria.fm-erpd). The cdylib stages into one gitignored
# path per OS, so the last-staged arch sticks, and `go build`, `go test` and
# gopls never restage; a mac universal build would leave a dylib the host
# cannot dlopen. Run from a trap so a build that dies after a foreign-arch
# stage is covered too.
restage_host_cdylib() {
  local rc=$?
  local host_os host_arch
  host_os="$(uname -s)"
  host_arch="$(uname -m)"
  case "$host_os" in
    Darwin) echo "==> restaging the host-arch cdylib (darwin ${host_arch}) so this checkout stays usable"
            scripts/fetch-librespot-ffi.sh darwin "$host_arch" || restage_warn "darwin ${host_arch}" ;;
    Linux)  echo "==> restaging the host-arch cdylib (linux ${host_arch}) so this checkout stays usable"
            scripts/fetch-librespot-ffi.sh linux "$host_arch"  || restage_warn "linux ${host_arch}" ;;
  esac
  return $rc
}
# A failed restage warns but must not mask the build's own exit status.
restage_warn() {
  echo "WARNING  could not restage the host cdylib. This checkout's embedded" >&2
  echo "         cdylib may be for another architecture; local builds and tests" >&2
  echo "         here will fail at dlopen until you run:" >&2
  echo "           scripts/fetch-librespot-ffi.sh $1" >&2
}

# macOS ships an arm64 dmg and a Universal one (aria.fm-tkl). Both carry the
# same lipo'd universal sidecar, so @electron/universal keeps one copy instead
# of failing on a per-arch binary mismatch.
if [ "$PLATFORM" = "mac" ]; then
  LDFLAGS="-s -w -X aria.fm/app.version=${VERSION}"
  build_mac_sidecar() {  # <goarch> <darwin-arch> <out>
    echo "==> fetch darwin cdylib ($2) + go build sidecar ($1)"
    scripts/fetch-librespot-ffi.sh darwin "$2"
    # CGO_ENABLED=0: one half of the lipo is always a cross-build.
    GOOS=darwin GOARCH="$1" CGO_ENABLED=0 go build -tags production -ldflags="${LDFLAGS}" -o "$3" ./cmd/aria-server
  }
  mkdir -p build/bin
  # Armed BEFORE the first stage: from here until the script exits, the tree's
  # dylib is whichever arch was staged most recently, not the host's.
  trap restage_host_cdylib EXIT
  build_mac_sidecar arm64 arm64  build/bin/aria-server-arm64
  build_mac_sidecar amd64 x86_64 build/bin/aria-server-amd64
  echo "==> lipo → universal aria-server"
  lipo -create build/bin/aria-server-arm64 build/bin/aria-server-amd64 -output build/bin/aria-server
  lipo -info build/bin/aria-server

  # Unlock here rather than trusting the caller: a locked keychain fails
  # electron-builder partway through with an errSecInternalComponent that
  # never mentions keychains (aria.fm-amj2).
  if [ -x scripts/mac-signing-keychain.sh ]; then
    scripts/mac-signing-keychain.sh unlock || {
      echo "WARNING  could not unlock the signing keychain — electron-builder will"
      echo "         fall back to ad-hoc signing and the verification gate will refuse it."
    }
  fi

  echo "==> electron-builder (mac: arm64 + universal, dmg AND zip)"
  ( cd electron && npm install && npx electron-builder --mac --config.extraMetadata.version="${VERSION#v}" )

  # asar completeness gate on BOTH produced app bundles (aria.fm-14z/-tkl).
  scripts/check-asar.sh "dist/electron/mac-arm64/aria.fm.app/Contents/Resources/app.asar"
  scripts/check-asar.sh "dist/electron/mac-universal/aria.fm.app/Contents/Resources/app.asar"

  # electron-builder signed the .app above but does not reach extraResources
  # reliably, so the sidecar is listed under "binaries" in
  # electron/package.json (aria.fm-amj2). It neither signs the dmg nor
  # notarizes. Skipping notarization is fine locally, but the verification
  # gate below then refuses the result.
  if [ "${ARIA_SKIP_NOTARIZE:-0}" = "1" ]; then
    echo "==> ARIA_SKIP_NOTARIZE=1 — not notarizing; the verification below will refuse these"
  elif [ -x scripts/mac-notarize.sh ]; then
    scripts/mac-notarize.sh "$VERSION" || {
      echo "REFUSED — notarization failed. Do not publish." >&2
      exit 1
    }
  fi

  # Must not be skipped: a signing step can fail while the build continues and
  # `codesign --verify` still passes (aria.fm-9fwz). Scoped to THIS version so
  # stale artifacts from earlier builds cannot fail the run.
  echo "==> verifying the mac artifacts"
  if [ -x scripts/verify-mac-signature.sh ]; then
    if ! scripts/verify-mac-signature.sh dist/electron/*"$VERSION"*.dmg dist/electron/*"$VERSION"*.zip; then
      echo >&2
      echo "REFUSED — these artifacts are not properly signed, so Gatekeeper will" >&2
      echo "quarantine them. Do not publish. If this is a local build without a" >&2
      echo "signing identity, that is expected: see docs/RELEASING.md." >&2
      exit 1
    fi
  else
    echo "WARNING  scripts/verify-mac-signature.sh is missing — artifacts UNVERIFIED"
  fi

  echo "==> done — dmgs and zips under dist/electron/"
  ls -la dist/electron/*.dmg dist/electron/*.zip 2>/dev/null || true
  exit 0
fi

echo "==> fetch librespot-ffi cdylib (pinned in librespot-ffi.version)"
case "$PLATFORM" in
  win) FETCH_TARGET="windows"; FETCH_ARCH="" ;;
  mac) FETCH_TARGET="darwin";  FETCH_ARCH="" ;;
  # Explicit arch: a cross-build mismatch would only fail at dlopen on the
  # user's machine.
  *)   FETCH_TARGET="linux";   FETCH_ARCH="$LINUX_ARCH" ;;
esac
# Same leftover hazard as the mac path, when TARGET_ARCH is not the host's.
# The win .dll is not a go:embed input, so it leaves nothing to undo.
if [ "$PLATFORM" = "linux" ] && [ "$(uname -s)" = "Linux" ]; then
  trap restage_host_cdylib EXIT
fi
scripts/fetch-librespot-ffi.sh "$FETCH_TARGET" ${FETCH_ARCH:+"$FETCH_ARCH"}

echo "==> go build sidecar (-tags production, embedded cdylib+frontend, version=${VERSION})"
mkdir -p "$(dirname "$SERVER_OUT")"
LDFLAGS="-s -w -X aria.fm/app.version=${VERSION}"
# On Windows, build the sidecar as a GUI-subsystem binary. Go defaults to the
# console subsystem, so spawning it from the (GUI) Electron shell makes Windows
# allocate a console window that pops up on launch. -H windowsgui suppresses it.
if [ "$PLATFORM" = "win" ]; then LDFLAGS="${LDFLAGS} -H windowsgui"; fi
# GOARCH is pinned only for linux; win builds for the host arch.
# CGO_ENABLED=0 is enforced so any new cgo dependency fails here instead of
# quietly requiring a C cross-toolchain (linux audio is purego ALSA, see
# internal/audio/backend_alsa_linux.go).
GO_ENV=(GOOS="$GOOS" CGO_ENABLED=0)
if [ -n "$LINUX_GOARCH" ]; then GO_ENV+=(GOARCH="$LINUX_GOARCH"); fi

env "${GO_ENV[@]}" go build -tags production \
  -ldflags="${LDFLAGS}" \
  -o "$SERVER_OUT" ./cmd/aria-server

# Windows loads the cdylib at runtime (no go:embed there): stage the dll next
# to the sidecar so electron-builder ships it as an extraResource.
if [ "$PLATFORM" = "win" ]; then
  cp internal/librespot/embedded/librespot_ffi.dll "$(dirname "$SERVER_OUT")/librespot_ffi.dll"
fi

echo "==> electron-builder (${PLATFORM})"
# Artifact names must match what the CI release job links to, not
# electron/package.json's static version.
EB_VERSION="${VERSION#v}"
EB_ARGS=("$EB_FLAG")
if [ -n "$EB_ARCH_FLAG" ]; then EB_ARGS+=("$EB_ARCH_FLAG"); fi
( cd electron && npm install && npx electron-builder "${EB_ARGS[@]}" --config.extraMetadata.version="$EB_VERSION" )

# Refuse to publish an asar that is missing runtime modules (aria.fm-14z).
# The mac arm is unreachable today (the mac path exits above).
case "$PLATFORM" in
  mac)
    MAC_OUT="mac"
    if [ "$(uname -m)" = "arm64" ]; then MAC_OUT="mac-arm64"; fi
    ASAR="dist/electron/${MAC_OUT}/aria.fm.app/Contents/Resources/app.asar" ;;
  win) ASAR="dist/electron/win-unpacked/resources/app.asar" ;;
  # EB_UNPACKED, not a literal, or arm64 would check a stale x64 bundle.
  *)   ASAR="dist/electron/${EB_UNPACKED}/resources/app.asar" ;;
esac
scripts/check-asar.sh "$ASAR"

# Linux also stages the AUR/self-host tarball. scripts/bump-aur.sh and the
# PKGBUILD source URL depend on the aria-fm-<ver>-linux-<arch>.tar.gz name.
if [ "$PLATFORM" = "linux" ]; then
  ARCH="$LINUX_ARCH"
  NAME="aria-fm-${VERSION}-linux-${ARCH}"
  STAGE="dist/${NAME}"
  echo "==> staging Linux tarball ${NAME}"
  rm -rf "$STAGE"
  mkdir -p "$STAGE"
  cp -r "dist/electron/${EB_UNPACKED}/." "$STAGE/"
  install -m644 LICENSE "$STAGE/LICENSE"
  # Ship the app icon so installers (PKGBUILD, self-hosters) can register it
  # under the name the desktop file references (Icon=aria).
  install -m644 electron/build/icon.png "$STAGE/aria.png"
  cat > "$STAGE/aria.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=aria.fm
Comment=Native Spotify desktop client
Exec=aria
Icon=aria
Categories=AudioVideo;Audio;Player;
Terminal=false
DESKTOP
  # AppStream metadata so the RPM and AUR packages show up as an application
  # in software centers. Not installed by them yet: see "AppStream metadata"
  # in packaging/README.md. Derived from the flatpak's metainfo so there is one
  # source of truth; only the launchable differs, and the component <id> stays
  # the same so Flathub and COPR show as one app with two sources. The grep
  # catches a sed that silently matched nothing.
  sed 's|<launchable type="desktop-id">fm\.aria\.Client\.desktop</launchable>|<launchable type="desktop-id">aria.desktop</launchable>|' \
    packaging/flatpak/fm.aria.Client.metainfo.xml > "$STAGE/fm.aria.Client.metainfo.xml"
  grep -q '<launchable type="desktop-id">aria.desktop</launchable>' \
    "$STAGE/fm.aria.Client.metainfo.xml" || {
      echo "package-electron: metainfo launchable rewrite matched nothing —" \
           "did packaging/flatpak/fm.aria.Client.metainfo.xml change shape?" >&2
      exit 1
    }
  tar -C dist -czf "dist/${NAME}.tar.gz" "$NAME"
  echo "==> Linux tarball: dist/${NAME}.tar.gz ($(du -h "dist/${NAME}.tar.gz" | cut -f1))"
fi

echo "==> done — artifacts under dist/ and dist/electron/"
ls -la dist/electron/ 2>/dev/null || true
