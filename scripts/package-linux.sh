#!/usr/bin/env bash
# DEPRECATED — Wails Linux packaging. The Linux build moved off WebKitGTK to
# an Electron (Chromium) shell for >60fps; use scripts/package-electron.sh
# instead. Kept for reference / emergency Wails fallback only; CI no longer
# calls it. See docs/research/electron-iris-migration-scope.md.
#
# Build a self-contained Linux release: a tarball (binary + .desktop +
# docs) plus the bare binary the self-updater downloads. The cdylib is
# embedded into the binary, so a release is one file to ship + one to
# self-update from.
#
# Usage: scripts/package-linux.sh [VERSION]
#   VERSION defaults to `git describe` (e.g. v0.1.0). Injected into the
#   binary via -ldflags so About + the self-updater report it.
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo 0.0.0-dev)}"
ARCH="x86_64"
NAME="aria-${VERSION}-linux-${ARCH}"
DIST="dist"
STAGE="${DIST}/${NAME}"

echo "==> packaging ${NAME}"
rm -rf "${STAGE}"
mkdir -p "${STAGE}"

echo "==> fetch librespot-ffi cdylib (pinned in librespot-ffi.version)"
scripts/fetch-librespot-ffi.sh

echo "==> frontend build"
( cd frontend && bun install --frozen-lockfile && bun run build )

echo "==> go build (embedded cdylib, version=${VERSION})"
go build -tags production \
  -ldflags="-s -w -X aria.fm/app.version=${VERSION}" \
  -o "${STAGE}/aria" .

echo "==> supporting files"
install -m644 README.md "${STAGE}/README.md"
install -m644 LICENSE "${STAGE}/LICENSE"
cat > "${STAGE}/aria.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=aria.fm
Comment=Native Spotify desktop client
Exec=aria
Icon=aria
Categories=AudioVideo;Audio;Player;
Terminal=false
DESKTOP

echo "==> tarball"
tar -C "${DIST}" -czf "${DIST}/${NAME}.tar.gz" "${NAME}"

# Bare binary for the self-updater. Name carries "linux" + no archive
# extension so updater.pickAsset selects it over the tarball.
cp "${STAGE}/aria" "${DIST}/aria-linux-${ARCH}"

echo "==> done"
ls -la "${DIST}/${NAME}.tar.gz" "${DIST}/aria-linux-${ARCH}"
