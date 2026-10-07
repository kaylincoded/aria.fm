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

# Linux ships per-arch artifacts (x86_64 and aarch64 — Asahi, arm64 servers,
# RPi), so the arch is derived rather than hardcoded: the same script yields
# x86_64 on the x86 CI runner and aarch64 on an arm64 box, with TARGET_ARCH as
# the explicit override for cross-builds.
#
# The arch reaches FOUR places, not just the tarball name — missing any one of
# them produces an artifact that is subtly mislabelled or half-cross-built:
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

# macOS ships two dmgs — a native Apple-Silicon (arm64) build and a Universal
# build that runs on Intel too (aria.fm-tkl). The sidecar is a native binary, so
# "universal" means a lipo of an arm64 and an amd64 aria-server, each go:embed'ing
# its own-arch librespot cdylib. We ship that single universal sidecar in BOTH
# dmgs: it's identical across electron's x64/arm64 halves, so @electron/universal
# keeps one copy instead of failing on a per-arch binary mismatch. Requires the
# registry to publish liblibrespot_ffi-darwin-{arm64,x86_64}.dylib (or a local
# single-arch build via LIBRESPOT_FFI_LIB for a non-universal VM smoke build).
# A RELEASE BUILD MUST COME FROM THE COMMIT THE TAG POINTS AT, and the only
# authority on that is the REMOTE. A local tag can be stale — deleted and
# re-created upstream, while the old object lingers here — and then
# `git describe --exact-match` happily confirms a HEAD that matches the wrong
# tag. That is not hypothetical: v0.7.5 was re-cut after a fix, this machine
# kept the old v0.7.5 pointing at the pre-fix commit, and a full set of
# artifacts was built, notarized, uploaded and SIGNED from stale source. Every
# signature was valid; the code was simply not the code.
#
# Skipped when VERSION is not a released tag shape (a git-describe string, a
# dev build), since there is nothing to compare against.
if printf '%s' "$VERSION" | grep -qE '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
  # `|| true` so a lookup that cannot run at all lands in the empty-value
  # branch below rather than killing the script. Under `set -euo pipefail` a
  # failing pipeline fails the assignment and set -e ends the build there —
  # so git exiting 128 (no remote, no network, no credentials) took out the
  # release build with no message, 2>/dev/null having swallowed git's and
  # set -e printing none of its own (aria.fm-suq4).
  #
  # This does NOT weaken the guard. A reachable remote that disagrees with
  # HEAD still refuses; only "could not ask" becomes a warning, which is what
  # the branch below already said it was.
  remote_sha="$(git ls-remote origin "refs/tags/${VERSION}^{}" 2>/dev/null | awk '{print $1}' || true)"
  # Same reasoning as the line above. git rev-parse fails wherever git cannot
  # read the repository at all — a linked worktree whose gitdir is not mounted,
  # an export with no .git — and an unguarded assignment turns that into the
  # same silent 128 (aria.fm-suq4). An empty head_sha cannot match a non-empty
  # remote_sha, so the refusal below still refuses; it just says what it saw.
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
# arch on the way out.
#
# The cdylib stages into ONE gitignored path per OS
# (internal/librespot/embedded/librespot_ffi.{so,dylib}), so whichever arch was
# staged LAST is what the checkout keeps. That is fine for the artifacts — each
# sidecar is built immediately after its own stage — but it leaves the tree
# behind for whoever works in it next, and `go build`, `go test` and gopls do
# NOT restage; only the Taskfile targets call librespot:stage. A mac universal
# build stages arm64 then x86_64, so on Apple silicon it leaves a checkout
# whose embedded dylib the host cannot dlopen: "incompatible architecture (have
# 'x86_64', need 'arm64')" at the first FFI call, and TestExtractEmbedded red.
# Not hypothetical — the v0.7.5 dmg build did exactly that to macbook.local,
# and the state survived for five days because nothing in that checkout
# restaged (aria.fm-erpd).
#
# The staging cache does not save us here, and was never meant to: the stamp
# records the artifact NAME, so a later host-arch stage is a cache MISS and
# re-fetches. That defends every caller that stages; it cannot defend the ones
# that don't. This is the other half of the same hazard the STAMP comment in
# fetch-librespot-ffi.sh describes.
#
# Run from a trap, because a build that dies anywhere after the foreign-arch
# stage — notarization, signing, a verification refusal — leaves the identical
# poisoned tree, and those are the runs a human is most likely to walk away
# from.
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
# A failed restage must not mask the build's own exit status — the artifacts
# may be perfectly good — but it must not be silent either, because the
# checkout is then still staged for the other arch.
restage_warn() {
  echo "WARNING  could not restage the host cdylib. This checkout's embedded" >&2
  echo "         cdylib may be for another architecture; local builds and tests" >&2
  echo "         here will fail at dlopen until you run:" >&2
  echo "           scripts/fetch-librespot-ffi.sh $1" >&2
}

if [ "$PLATFORM" = "mac" ]; then
  LDFLAGS="-s -w -X aria.fm/app.version=${VERSION}"
  build_mac_sidecar() {  # <goarch> <darwin-arch> <out>
    echo "==> fetch darwin cdylib ($2) + go build sidecar ($1)"
    scripts/fetch-librespot-ffi.sh darwin "$2"
    # CGO_ENABLED=0 for the same reason as the linux/win path below: a lipo of
    # two arches means one of the two is always a cross-build, and cgo would
    # silently require a matching C toolchain for it.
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

  # Unlock the signing keychain HERE rather than trusting the caller to have
  # done it. electron-builder signs during the build, and a locked keychain
  # does not fail cleanly at the start — it fails partway through, on whichever
  # file it happens to reach first (a locale.pak, in the run that prompted
  # this), with errSecInternalComponent and a stack trace that says nothing
  # about keychains. Cheap to do, and it removes an ordering rule nobody would
  # remember (aria.fm-amj2).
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

  # SIGNING. electron-builder signs the bundle itself when a Developer ID
  # identity is reachable and "hardenedRuntime" is set, and it knows Electron's
  # layout — helpers, frameworks, the lot. What it does NOT reliably reach is
  # an extraResource, and aria.fm ships one: the Go sidecar at
  # Contents/Resources/aria-server. Apple rejected a submission naming exactly
  # that file (aria.fm-amj2), so it is listed under "binaries" in
  # electron/package.json rather than left to inference.
  #
  # Over ssh the identity is only reachable once the signing keychain is
  # unlocked — see scripts/mac-signing-keychain.sh and docs/RELEASING.md.

  # VERIFICATION, which is the part that must not be skipped. A signing step
  # can fail (errSecInternalComponent) while the build continues, and
  # `codesign --verify` returns success on the result. This gate asserts the
  # Developer ID anchor, the hardened runtime, a timestamp, and every nested
  # mach-o individually (aria.fm-9fwz).
  # NOTARIZATION. electron-builder signs the .app; it does not sign the dmg and
  # does not notarize. Skippable for a quick local build — it costs a few
  # minutes per artifact and needs the network — but then the gate below
  # refuses the result, which is the intended relationship between the two.
  if [ "${ARIA_SKIP_NOTARIZE:-0}" = "1" ]; then
    echo "==> ARIA_SKIP_NOTARIZE=1 — not notarizing; the verification below will refuse these"
  elif [ -x scripts/mac-notarize.sh ]; then
    scripts/mac-notarize.sh "$VERSION" || {
      echo "REFUSED — notarization failed. Do not publish." >&2
      exit 1
    }
  fi

  # Scoped to THIS version's artifacts. Globbing the whole directory drags in
  # every previous build's output, and a stale unsigned dmg from months ago
  # would fail a run that produced perfectly good artifacts.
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
  # Pass the arch explicitly rather than letting the fetch script default to
  # the host: on a cross-build the host arch is the wrong answer, and the
  # cdylib is go:embed'd, so a mismatch produces a sidecar that only fails at
  # dlopen on the end user's machine.
  *)   FETCH_TARGET="linux";   FETCH_ARCH="$LINUX_ARCH" ;;
esac
# Same leftover hazard as the mac path above, reached whenever the packaged
# arch is not the host's (TARGET_ARCH=aarch64 on an x86 box). A native build
# restages what is already there, which the stamp turns into a no-op.
# PLATFORM=win stages a .dll — a different path, and not a go:embed input on
# any host — so it leaves nothing to undo.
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
# GOARCH is pinned only for linux; win/mac keep their existing host-arch
# behaviour so this change cannot alter what those lanes produce.
#
# CGO_ENABLED=0 is ENFORCED here rather than left to Go's default (which is 1
# for a native build). The sidecar is cgo-free on every platform — linux audio
# goes through a purego ALSA backend rather than oto's cgo unix driver, see
# internal/audio/backend_alsa_linux.go — and pinning it means any future cgo
# dependency fails the build loudly at the packaging step, instead of quietly
# reintroducing a C cross-toolchain + foreign-arch sysroot requirement for
# linux/arm64. Cross-compiling stays a matter of setting GOOS/GOARCH.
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
# Inject the release version (semver, no leading v) so the produced artifact
# names (e.g. aria.fm-<ver>.AppImage) match what the CI release job links to,
# rather than electron/package.json's static version.
EB_VERSION="${VERSION#v}"
# Pin the target arch on linux. Left unpinned, electron-builder targets the
# HOST arch — which silently disagrees with GOARCH on a cross-build and yields
# an app whose Electron half and sidecar half are different architectures.
EB_ARGS=("$EB_FLAG")
if [ -n "$EB_ARCH_FLAG" ]; then EB_ARGS+=("$EB_ARCH_FLAG"); fi
( cd electron && npm install && npx electron-builder "${EB_ARGS[@]}" --config.extraMetadata.version="$EB_VERSION" )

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
  # EB_UNPACKED, not a literal: arm64 lands in linux-arm64-unpacked, and a
  # hardcoded linux-unpacked would make the gate check a stale x64 bundle from
  # a previous run — or vanish silently if none exists.
  *)   ASAR="dist/electron/${EB_UNPACKED}/resources/app.asar" ;;
esac
scripts/check-asar.sh "$ASAR"

# For Linux, also stage the AUR/self-host tarball the release flow expects.
# The asset name keeps its shape (aria-fm-<ver>-linux-<arch>.tar.gz) so
# scripts/bump-aur.sh and the PKGBUILD source URL keep working — on x86_64 the
# derived name is byte-identical to the previously hardcoded one, so this
# change is a no-op for the existing release flow and only adds the arm64 name.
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
  # Keeps a terminal's Ctrl+C away from Chromium's helper processes, so it
  # quits the app the way closing the window does (aria.fm-noqj). Installers
  # exec this rather than aria-shell. Like the metainfo below, the AUR and RPM
  # packages switch to it only once a release that contains it exists.
  install -m755 packaging/linux/aria-launch "$STAGE/aria-launch"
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
  # AppStream metadata, so the RPM and AUR packages can surface as an
  # application in KDE Discover and GNOME Software rather than as a bare
  # package hit in search. Shipped in the tarball for the same reason
  # aria.desktop and aria.png are: both installers already unpack this, so
  # neither needs a new Source, an extra AUR source URL, or a second
  # checked-in copy.
  #
  # Neither of them installs it yet. They build from PUBLISHED tarballs, and
  # every tarball published before this line existed lacks the file — so a
  # package requiring it today would not gain a file, it would fail to build.
  # The consumers get wired up once a release produced by this script exists.
  # See "AppStream metadata" in packaging/README.md.
  #
  # Derived from the flatpak's metainfo rather than duplicated, because there
  # must be exactly one place the app's name, summary, description, categories
  # and release history are maintained. The ONE thing that legitimately differs
  # is the launchable: the flatpak installs fm.aria.Client.desktop, while the
  # tarball's consumers install aria.desktop. The component <id> is deliberately
  # the same in both, so a user with Flathub and the COPR both enabled sees one
  # application with two sources rather than two applications.
  #
  # Checked rather than trusted: a sed that matches nothing is not an error
  # under `set -e`, and the failure it would cause is silent and remote — a
  # metainfo whose launchable names a desktop file the package never installs,
  # which software centres answer by showing no launch button at all.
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
