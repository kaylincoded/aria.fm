# aria.fm — RPM repack of the published Linux release tarball.
#
# This deliberately mirrors packaging/aur/PKGBUILD: same /opt layout, same
# launcher, same runtime dependency set, same refusal to strip. Read the two
# together — where they disagree, one of them is wrong.
#
# This is NOT a from-source build. The tarball ships prebuilt Electron/Chromium
# binaries, which Fedora proper would reject as bundled libraries; the target
# here is COPR / self-hosted repos, the same audience as the AUR package.

%global appname aria.fm
%global instdir /opt/%{appname}

# Do not strip. The app dir ships prebuilt Electron/Chromium binaries and the
# Go sidecar; stripping Electron produces a binary that fails to start. This is
# the RPM spelling of the AUR package's options=('!strip').
#
# Both globals are required, and for different reasons: debug_package %%{nil}
# stops rpm generating a -debuginfo subpackage, and __os_install_post %%{nil}
# disables the whole brp-* pipeline, of which brp-strip is the member that
# breaks us. Setting only debug_package still leaves brp-strip running.
%global debug_package %{nil}
%global __os_install_post %{nil}

# Keep rpm's ELF scanner out of %%{instdir}, in BOTH directions:
#
#   provides — the bundle ships libEGL.so, libGLESv2.so, libffmpeg.so,
#     libvulkan.so.1 and libvk_swiftshader.so. Auto-provides would advertise
#     those as if they were the system libraries of the same name and let them
#     satisfy unrelated packages' dependencies.
#
#   requires — aria-shell carries a NEEDED on libffmpeg.so, resolved out of its
#     own directory. Suppressing provides while leaving requires enabled turns
#     that into an unsatisfiable dependency on a library nothing declares, and
#     the package becomes uninstallable.
#
# Consequence: the Requires list below is hand-maintained, not generated. To
# re-derive it after an Electron bump, run over an unpacked tarball:
#
#   find . -type f -exec sh -c 'file -b "$1" | grep -q ELF && objdump -p "$1" \
#     | awk "/NEEDED/{print \$2}"' _ {} \; | sort -u
#
%global __provides_exclude_from ^%{instdir}/.*$
%global __requires_exclude_from ^%{instdir}/.*$

Name:           aria-fm
Version:        0.6.4
Release:        1%{?dist}
Summary:        Native Spotify desktop client — Go + Electron (Chromium) + librespot

License:        MIT
URL:            https://gitlab.com/cmdly/aria.fm

# %%{_arch} is "x86_64" on x86 and "aarch64" on arm64 — byte-identical to the
# arch component scripts/package-electron.sh puts in the asset name, so a single
# Source0 covers both lanes with no conditionals.
#
# Same generic package registry URL the AUR PKGBUILD pulls from. The %%2F is a
# literal percent-encoded slash in the GitLab project path and must be written
# %%%%2F in a spec so rpm's macro expansion leaves one %% behind.
Source0:        https://gitlab.com/api/v4/projects/cmdly%%2Faria.fm/packages/generic/aria-fm/v%{version}/aria-fm-v%{version}-linux-%{_arch}.tar.gz

# aarch64 is listed because the packaging works end to end on it (verified by
# building the tarball natively on Fedora Asahi), but the release CI does not
# publish an aarch64 tarball yet — see packaging/README.md. Until it does, an
# aarch64 build here will fail at source fetch, which is the honest failure.
ExclusiveArch:  x86_64 aarch64

# Runtime dependencies. Split by how each one is actually reached, because the
# distinction decides whether an ELF scanner could ever have found it:
#
#   NEEDED by aria-shell (the Electron/Chromium binary) — hard dynamic links.
Requires:       gtk3
Requires:       nss
Requires:       nspr
Requires:       atk
Requires:       at-spi2-atk
Requires:       at-spi2-core
Requires:       cairo
Requires:       pango
Requires:       glib2
Requires:       expat
Requires:       cups-libs
Requires:       dbus-libs
Requires:       mesa-libgbm
Requires:       libX11
Requires:       libXcomposite
Requires:       libXdamage
Requires:       libXext
Requires:       libXfixes
Requires:       libXrandr
Requires:       libxcb
Requires:       libxkbcommon
Requires:       systemd-libs
Requires:       libgcc
#
#   alsa-lib is BOTH a NEEDED of aria-shell and a runtime dlopen target of the
#   Go sidecar, which is cgo-free and binds libasound.so.2 through purego
#   (internal/audio/backend_alsa_linux.go, opening PCM "default"). Note the AUR
#   PKGBUILD's comment claims "nothing links it at build time" — that is not
#   accurate for the Electron binary, though the conclusion is the same:
#   runtime dependency, no BuildRequires, no headers, no pkg-config.
#   PipeWire/PulseAudio users still need it; their ALSA plugins sit behind the
#   same libasound.
Requires:       alsa-lib
#
#   dlopen-only — these are NOT in any NEEDED entry, so nothing could infer
#   them. Chromium opens libXss for idle detection and libnotify for desktop
#   notifications, both lazily.
Requires:       libXScrnSaver
Requires:       libnotify
#
#   Icon theme hierarchy for the 512x512 icon installed below.
Requires:       hicolor-icon-theme

# openssl is deliberately absent. librespot-ffi moved from native-tls to
# rustls, so the cdylib links no libssl/libcrypto — verified with
# `objdump -p liblibrespot_ffi.so | grep NEEDED`, which shows only libgcc_s,
# libm, libc and the loader. Trust roots come from the system store
# (ca-certificates, already present on any Fedora install).
#
# The cdylib itself is not a file in this package: it is go:embed'ed into
# aria-server and extracted to $XDG_CACHE_HOME/aria/lib at first use, so rpm's
# scanner cannot see its libgcc_s.so.1 requirement. That is why libgcc is
# listed explicitly above rather than left to inference.

Provides:       aria.fm = %{version}-%{release}
Conflicts:      aria.fm

%description
aria.fm is a native Spotify desktop client built as a Go sidecar (aria-server)
paired with an Electron shell, with librespot wrapped in a Rust cdylib and
loaded at runtime over FFI.

This package installs a prebuilt release: the Electron application bundle,
including its own Chromium runtime, lands in %{instdir}, with a launcher at
%{_bindir}/aria. A Spotify Premium account is required for playback.

%prep
%autosetup -n aria-fm-v%{version}-linux-%{_arch}

%build
# Nothing to build — this is a repack of a released binary tarball.

%install
# The whole Electron app: shell binary, Chromium runtime, and the aria-server
# sidecar under resources/.
install -d %{buildroot}%{instdir}
cp -a ./* %{buildroot}%{instdir}/

# Installed separately below under their proper system paths; don't double-ship.
rm -f %{buildroot}%{instdir}/aria.desktop \
      %{buildroot}%{instdir}/aria.png \
      %{buildroot}%{instdir}/LICENSE

# Launcher on PATH.
install -d %{buildroot}%{_bindir}
cat > %{buildroot}%{_bindir}/aria <<'LAUNCHER'
#!/bin/sh
exec /opt/aria.fm/aria-shell "$@"
LAUNCHER
chmod 755 %{buildroot}%{_bindir}/aria

# chrome-sandbox must be setuid root for Electron's setuid sandbox path. On a
# kernel with unprivileged user namespaces enabled (Fedora's default) Chromium
# prefers the namespace sandbox and never execs this, but shipping it
# non-setuid breaks the fallback with "SUID sandbox helper binary is not
# configured correctly". Set here rather than via %%attr in %%files so the file
# is listed exactly once (a glob plus an %%attr line for the same path builds,
# but warns "File listed twice").
chmod 4755 %{buildroot}%{instdir}/chrome-sandbox

install -Dm644 aria.desktop %{buildroot}%{_datadir}/applications/aria.desktop
# Icon installed under the name the desktop file references (Icon=aria).
install -Dm644 aria.png \
  %{buildroot}%{_datadir}/icons/hicolor/512x512/apps/aria.png

%files
%license LICENSE
%{_bindir}/aria
%{_datadir}/applications/aria.desktop
%{_datadir}/icons/hicolor/512x512/apps/aria.png
%dir %{instdir}
# Modes come from the buildroot as-is, including the setuid bit set on
# chrome-sandbox in %%install.
%{instdir}/*

%changelog
* Wed Jul 29 2026 Kaylin Aurora <kaylin@cmdly.dev> - 0.6.4-1
- Initial RPM packaging, mirroring the AUR binary repack.
