# aria.fm — RPM repack of the published Linux release tarball.
#
# This deliberately mirrors packaging/aur/PKGBUILD: same files, same command,
# same runtime dependency set, same refusal to strip. Read the two together —
# where they disagree, one of them is wrong.
#
# This is NOT a from-source build. The tarball ships a prebuilt executable
# with the librespot cdylib embedded, which Fedora proper would reject as a
# bundled library; the target here is COPR / self-hosted repos, the same
# audience as the AUR package.

# Do not strip or post-process: the executable is built stripped (-s -w), and
# a Go binary has none of the debug info rpm's debuginfo pass expects. This is
# the RPM spelling of the AUR package's options=('!strip').
#
# Both globals are required, and for different reasons: debug_package %%{nil}
# stops rpm generating a -debuginfo subpackage, and __os_install_post %%{nil}
# disables the whole brp-* pipeline.
%global debug_package %{nil}
%global __os_install_post %{nil}

Name:           aria-fm
Version:        0.12.7
Release:        1%{?dist}
Summary:        Native Spotify desktop client — Go, a native UI, and librespot over FFI

License:        MIT
URL:            https://gitlab.com/cmdly/aria.fm

# BOTH arch tarballs are listed unconditionally, and %prep unpacks whichever
# matches the target. This looks wasteful next to a single %%{_arch}-templated
# Source0 — which is what this used to be — but that form cannot survive COPR.
#
# COPR builds the SRPM ONCE and reuses it for every enabled chroot. An
# arch-templated Source0 is resolved on the SRPM builder, so the SRPM would
# carry only that builder's tarball and the other chroot's %prep would fail
# looking for a directory that was never packed. Listing both keeps one SRPM
# valid for both chroots, keeps rpm's sha256 source verification, and needs no
# project-level network permission.
#
# The cost is a ~30MB SRPM that every chroot downloads in full. That is the
# accepted trade; see packaging/README.md.
#
# Same generic package registry URL the AUR PKGBUILD pulls from. The %%2F is a
# literal percent-encoded slash in the GitLab project path and must be written
# %%%%2F in a spec so rpm's macro expansion leaves one %% behind.
Source0:        https://gitlab.com/api/v4/projects/cmdly%%2Faria.fm/packages/generic/aria-fm/v%{version}/aria-fm-v%{version}-linux-x86_64.tar.gz
Source1:        https://gitlab.com/api/v4/projects/cmdly%%2Faria.fm/packages/generic/aria-fm/v%{version}/aria-fm-v%{version}-linux-aarch64.tar.gz

# Both arches are published as of v0.6.5 (`build:linux-arm64` in .gitlab-ci.yml).
# The 0.8.x packages were verified end to end on Fedora Asahi — build,
# install, launch; the native tarball's have not been yet.
ExclusiveArch:  x86_64 aarch64

# Runtime dependencies, hand-maintained: the executable is cgo-free and
# dlopens what it uses through purego, so it carries no NEEDED entries for
# rpm to generate them from. GTK 3 for windows, menus and input (its libepoxy
# is the OpenGL the UI draws with); alsa-lib for audio output, which
# PipeWire/PulseAudio users need too, since their ALSA plugins sit behind it.
Requires:       gtk3
Requires:       alsa-lib
Requires:       hicolor-icon-theme

# openssl is deliberately absent. librespot-ffi uses rustls, so the cdylib
# links no libssl/libcrypto. Trust roots come from the system store
# (ca-certificates, already present on any Fedora install).

Provides:       aria.fm = %{version}-%{release}
Conflicts:      aria.fm

%description
aria.fm is a native Spotify desktop client: one Go executable with a native
UI, and librespot wrapped in a Rust cdylib that it embeds and loads over FFI.

This package installs a prebuilt release, with %{_bindir}/aria-fm and, for
the command the Electron releases installed, %{_bindir}/aria. A Spotify
Premium account is required for playback.

%prep
# Unpack only the tarball matching the build target. The other one is present in
# the SRPM (see the Source0/Source1 note above) and deliberately left packed.
# ExclusiveArch limits this to exactly these two arches, so %else is aarch64.
%ifarch x86_64
%setup -q -n aria-fm-v%{version}-linux-x86_64
%else
%setup -q -T -b 1 -n aria-fm-v%{version}-linux-aarch64
%endif

%build
# Nothing to build — this is a repack of a released binary tarball.

%install
install -Dm755 aria-fm %{buildroot}%{_bindir}/aria-fm
ln -s aria-fm %{buildroot}%{_bindir}/aria
install -Dm644 aria-fm.desktop %{buildroot}%{_datadir}/applications/aria-fm.desktop
# Icon installed under the name the desktop file references (Icon=aria-fm).
install -Dm644 aria-fm.png \
  %{buildroot}%{_datadir}/icons/hicolor/512x512/apps/aria-fm.png
install -Dm644 fm.aria.Client.metainfo.xml \
  %{buildroot}%{_metainfodir}/fm.aria.Client.metainfo.xml

# Who installed this copy (aria.fm-pekr.8), read by Preferences.
install -d %{buildroot}%{_datadir}/aria-fm
echo "copr %{name}" > %{buildroot}%{_datadir}/aria-fm/install-source

%files
%license LICENSE
%license THIRD-PARTY-NOTICES.txt
%{_bindir}/aria-fm
%{_bindir}/aria
%{_datadir}/applications/aria-fm.desktop
%{_datadir}/icons/hicolor/512x512/apps/aria-fm.png
%{_metainfodir}/fm.aria.Client.metainfo.xml
%{_datadir}/aria-fm/install-source

%changelog
* Fri Jan 1 2027 Cmdly - 0.12.7-1
- Update to 0.12.7.

* Fri Jan 1 2027 Cmdly - 0.12.6-1
- Update to 0.12.6.

* Fri Jan 1 2027 Cmdly - 0.12.5-1
- Update to 0.12.5.

* Tue Dec 29 2026 Cmdly - 0.12.1-1
- Update to 0.12.1.

* Mon Dec 28 2026 Cmdly - 0.12.0-1
- Update to 0.12.0.

* Mon Dec 28 2026 Cmdly - 0.11.0-1
- Update to 0.11.0.

* Sun Dec 20 2026 Cmdly - 0.10.0-1
- Update to 0.10.0.

* Sun Nov 15 2026 Cmdly - 0.9.1-1
- Update to 0.9.1.

* Fri Oct 9 2026 Cmdly - 0.8.1-1
- Update to 0.8.1.

* Sat Sep 26 2026 Cmdly - 0.8.0-1
- Update to 0.8.0.

* Fri Sep 25 2026 Cmdly - 0.7.7-1
- Update to 0.7.7.

* Thu Sep 24 2026 Cmdly - 0.7.6-1
- Update to 0.7.6.

* Mon Sep 14 2026 Cmdly - 0.7.5-1
- Update to 0.7.5.

* Sat Sep 12 2026 Cmdly - 0.7.4-1
- Update to 0.7.4.

* Tue Sep 08 2026 Cmdly - 0.7.3-1
- Update to 0.7.3.

* Sat Sep 05 2026 Cmdly - 0.7.2-1
- Update to 0.7.2.

* Thu Sep 03 2026 Cmdly - 0.7.1-1
- Update to 0.7.1.

* Wed Sep 02 2026 Cmdly - 0.7.0-1
- Update to 0.7.0.

* Wed Aug 19 2026 Cmdly - 0.6.7-1
- Update to 0.6.7.

* Mon Aug 10 2026 Cmdly - 0.6.6-1
- Update to 0.6.6.

* Wed Jul 29 2026 Cmdly - 0.6.5-1
- Update to 0.6.5, the first release publishing a linux-aarch64 tarball.
- Ship both arch tarballs as Source0/Source1 so a single SRPM builds correctly
  in every COPR chroot; %prep unpacks the one matching the target.

* Wed Jul 29 2026 Cmdly - 0.6.4-1
- Initial RPM packaging, mirroring the AUR binary repack.
