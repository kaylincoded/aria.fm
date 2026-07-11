#!/usr/bin/env bash
# Build the Electron desktop release: a production aria-server sidecar (with
# the librespot cdylib and the built frontend embedded) packaged inside an
# Electron shell via electron-builder.
#
# This is the post-migration replacement for the Wails build path
# (scripts/package-linux.sh): the Linux webview moved off WebKitGTK to
# Chromium for >60fps. See docs/research/electron-iris-migration-scope.md.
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

echo "==> packaging aria.fm ${VERSION} (${PLATFORM}) — Electron shell"

echo "==> frontend build"
( cd frontend && bun install --frozen-lockfile && bun run build )

echo "==> stage frontend into go:embed dir (internal/webui/dist)"
rm -rf internal/webui/dist
cp -r frontend/dist internal/webui/dist

# macOS ships two dmgs — a native Apple-Silicon (arm64) build and a Universal
# build that runs on Intel too (aria.fm-tkl). The sidecar is a native binary, so
# "universal" means a lipo of an arm64 and an amd64 aria-server, each go:embed'ing
# its own-arch librespot cdylib. We ship that single universal sidecar in BOTH
# dmgs: it's identical across electron's x64/arm64 halves, so @electron/universal
# keeps one copy instead of failing on a per-arch binary mismatch. Requires the
# registry to publish liblibrespot_ffi-darwin-{arm64,x86_64}.dylib (or a local
# single-arch build via LIBRESPOT_FFI_LIB for a non-universal VM smoke build).
if [ "$PLATFORM" = "mac" ]; then
  LDFLAGS="-s -w -X aria.fm/app.version=${VERSION}"
  build_mac_sidecar() {  # <goarch> <darwin-arch> <out>
    echo "==> fetch darwin cdylib ($2) + go build sidecar ($1)"
    scripts/fetch-librespot-ffi.sh darwin "$2"
    GOOS=darwin GOARCH="$1" go build -tags production -ldflags="${LDFLAGS}" -o "$3" ./cmd/aria-server
  }
  mkdir -p build/bin
  build_mac_sidecar arm64 arm64  build/bin/aria-server-arm64
  build_mac_sidecar amd64 x86_64 build/bin/aria-server-amd64
  echo "==> lipo → universal aria-server"
  lipo -create build/bin/aria-server-arm64 build/bin/aria-server-amd64 -output build/bin/aria-server
  lipo -info build/bin/aria-server

  echo "==> electron-builder (mac: arm64 + universal dmg)"
  ( cd electron && npm install && npx electron-builder --mac --config.extraMetadata.version="${VERSION#v}" )

  # asar completeness gate on BOTH produced app bundles (aria.fm-14z/-tkl).
  scripts/check-asar.sh "dist/electron/mac-arm64/aria.fm.app/Contents/Resources/app.asar"
  scripts/check-asar.sh "dist/electron/mac-universal/aria.fm.app/Contents/Resources/app.asar"

  echo "==> done — dmgs under dist/electron/"
  ls -la dist/electron/*.dmg 2>/dev/null || true
  exit 0
fi

echo "==> fetch librespot-ffi cdylib (pinned in librespot-ffi.version)"
case "$PLATFORM" in
  win) FETCH_TARGET="windows" ;;
  mac) FETCH_TARGET="darwin" ;;
  *)   FETCH_TARGET="linux" ;;
esac
scripts/fetch-librespot-ffi.sh "$FETCH_TARGET"

echo "==> go build sidecar (-tags production, embedded cdylib+frontend, version=${VERSION})"
mkdir -p "$(dirname "$SERVER_OUT")"
LDFLAGS="-s -w -X aria.fm/app.version=${VERSION}"
# On Windows, build the sidecar as a GUI-subsystem binary. Go defaults to the
# console subsystem, so spawning it from the (GUI) Electron shell makes Windows
# allocate a console window that pops up on launch. -H windowsgui suppresses it.
if [ "$PLATFORM" = "win" ]; then LDFLAGS="${LDFLAGS} -H windowsgui"; fi
GOOS="$GOOS" go build -tags production \
  -ldflags="${LDFLAGS}" \
  -o "$SERVER_OUT" ./cmd/aria-server

# Windows loads the cdylib at runtime (no go:embed there): stage the dll next
# to the sidecar so electron-builder ships it as an extraResource.
if [ "$PLATFORM" = "win" ]; then
  cp internal/librespot/embedded/librespot_ffi.dll "$(dirname "$SERVER_OUT")/librespot_ffi.dll"
fi

echo "==> electron-builder (${PLATFORM})"
# Inject the release version (semver, no leading v) so the produced artifact
# names (e.g. aria.fm-<ver>.AppImage) match what the CI release job links to,
# rather than electron/package.json's static version.
EB_VERSION="${VERSION#v}"
( cd electron && npm install && npx electron-builder "$EB_FLAG" --config.extraMetadata.version="$EB_VERSION" )

# Refuse to publish an asar that is missing runtime modules (aria.fm-14z).
# electron-builder lays mac out as a .app bundle under dist/electron/mac/
# (asar under Contents/Resources), not a *-unpacked dir — same gate on every
# platform, no mac skip (aria.fm-tkl). No arch is pinned, so electron-builder
# targets the host arch and suffixes the output dir for anything non-x64
# (dist/electron/mac-arm64/ on Apple Silicon) — derive the dir from the host
# so the gate checks the bundle that was actually built.
case "$PLATFORM" in
  mac)
    MAC_OUT="mac"
    if [ "$(uname -m)" = "arm64" ]; then MAC_OUT="mac-arm64"; fi
    ASAR="dist/electron/${MAC_OUT}/aria.fm.app/Contents/Resources/app.asar" ;;
  win) ASAR="dist/electron/win-unpacked/resources/app.asar" ;;
  *)   ASAR="dist/electron/linux-unpacked/resources/app.asar" ;;
esac
scripts/check-asar.sh "$ASAR"

# For Linux, also stage the AUR/self-host tarball the release flow expects.
# Keep the asset name (aria-fm-<ver>-linux-x86_64.tar.gz) stable so scripts/
# bump-aur.sh and the PKGBUILD source URL keep working: the contents change
# from a single Wails binary to the Electron app dir, but the URL does not.
if [ "$PLATFORM" = "linux" ]; then
  ARCH="x86_64"
  NAME="aria-fm-${VERSION}-linux-${ARCH}"
  STAGE="dist/${NAME}"
  echo "==> staging Linux tarball ${NAME}"
  rm -rf "$STAGE"
  mkdir -p "$STAGE"
  cp -r dist/electron/linux-unpacked/. "$STAGE/"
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
  tar -C dist -czf "dist/${NAME}.tar.gz" "$NAME"
  echo "==> Linux tarball: dist/${NAME}.tar.gz ($(du -h "dist/${NAME}.tar.gz" | cut -f1))"
fi

echo "==> done — artifacts under dist/ and dist/electron/"
ls -la dist/electron/ 2>/dev/null || true
