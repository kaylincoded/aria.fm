# Install

You need a Spotify **Premium** account, because librespot's playback path requires one.

The first time you open aria.fm, you also make a Client ID; see [Signing in](#signing-in).

<p align="center">
  <a href="#arch-linux"><img alt="Arch Linux" src="https://img.shields.io/badge/Arch-AUR-1793d1?style=flat-square&logo=archlinux&logoColor=white" /></a>
  <a href="#fedora"><img alt="Fedora" src="https://img.shields.io/badge/Fedora-COPR-51a2da?style=flat-square&logo=fedora&logoColor=white" /></a>
  <a href="#debian-and-ubuntu"><img alt="Debian and Ubuntu" src="https://img.shields.io/badge/Debian%20%7C%20Ubuntu-apt-a80030?style=flat-square&logo=debian&logoColor=white" /></a>
  <a href="#flatpak"><img alt="Flatpak" src="https://img.shields.io/badge/Flatpak-fm.aria.Client-4a90d9?style=flat-square&logo=flatpak&logoColor=white" /></a>
  <a href="#any-linux"><img alt="AppImage" src="https://img.shields.io/badge/AppImage-x86__64%20%7C%20aarch64-1c6aa8?style=flat-square&logo=appimage&logoColor=white" /></a>
  <a href="#windows"><img alt="Windows" src="https://img.shields.io/badge/Windows-installer-0078d4?style=flat-square" /></a>
  <a href="#macos"><img alt="macOS" src="https://img.shields.io/badge/macOS-notarized%20dmg-000000?style=flat-square&logo=apple&logoColor=white" /></a>
</p>

Every Linux channel ships x86_64 and aarch64. Package-manager installs update
through their package manager; the in-app updater stays out of the way on those.

## Arch Linux

<a href="https://aur.archlinux.org/packages/aria-fm-bin"><img alt="AUR version" src="https://img.shields.io/aur/version/aria-fm-bin?style=flat-square&logo=archlinux&logoColor=white&label=aria-fm-bin" /></a>

```bash
yay -S aria-fm-bin        # or: paru -S aria-fm-bin
```

## Fedora

A [COPR](https://copr.fedorainfracloud.org/coprs/cmdly/aria-fm) repacks the
release tarball for Fedora 43, 44 and rawhide.

```bash
sudo dnf copr enable cmdly/aria-fm
sudo dnf install aria-fm
```

## Debian and Ubuntu

The project runs its own apt repository. Tested on bookworm, trixie, and Ubuntu
22.04 and 24.04.

```bash
sudo curl -fsSL https://aria.fm/apt/aria-fm.sources \
  -o /etc/apt/sources.list.d/aria-fm.sources
sudo apt update && sudo apt install aria-fm
```

That single `.sources` file carries the repository's signing key inline. For apt
older than 2.4, the classic two-file recipe is in
[`packaging/README.md`](../packaging/README.md). apt is the only update channel for
a `.deb` install. The in-app updater deliberately leaves dpkg alone.

## Flatpak

The manifest (`packaging/flatpak/fm.aria.Client.yml`) builds from the same
release tarball and can be built locally with `flatpak-builder`; see
[`packaging/README.md`](../packaging/README.md).

## Any Linux

Grab the AppImage (one file, and it updates itself in place) or the tarball
from the [releases page](https://gitlab.com/cmdly/aria.fm/-/releases).

```bash
# AppImage
chmod +x aria.fm-*.AppImage && ./aria.fm-*.AppImage

# or the tarball
tar xzf aria-fm-*-linux-x86_64.tar.gz
cd aria-fm-*-linux-x86_64 && ./aria-fm
```

The AppImage needs no libfuse2, but it holds only the executable: like the
tarball and the packages it uses the system's GTK 3 and ALSA at runtime, plus
a Secret Service keyring (gnome-keyring, KWallet) for the sign-in token.

Every release also carries version-less `latest` alias links.

## Windows

Download `aria-fm-setup-v<version>.exe` from the
[releases page](https://gitlab.com/cmdly/aria.fm/-/releases) and run it. It
installs per user, into `%LOCALAPPDATA%\Programs\aria.fm`, so it needs no
administrator rights. It carries no
Authenticode signature, so SmartScreen shows an unknown-publisher warning on
first run: **More info → Run anyway**.

## macOS

Download a `.dmg` from the
[releases page](https://gitlab.com/cmdly/aria.fm/-/releases). `mac-universal`
runs natively on Apple Silicon and Intel; `mac-arm64` is a smaller
Apple-Silicon-only download. Mount it and drag aria.fm to Applications.

Since 0.7.5 the dmg and the app inside it are Developer ID signed, notarized by
Apple and stapled, so it opens with no Gatekeeper warning and no network
round-trip on first launch. A Homebrew cask exists in
[`packaging/homebrew/`](../packaging/homebrew/) but is not published to a tap yet.

## Checking a download

macOS builds are Developer ID signed and notarized. Windows and Linux binaries
carry no OS-level code signature, so verify those downloads come from the
[releases page](https://gitlab.com/cmdly/aria.fm/-/releases). In-app self-updates
are verified before launch against a
[minisign](https://jedisct1.github.io/minisign/) key embedded in the app and
published as [`aria-fm-release.pub`](../aria-fm-release.pub); the signing key is
held offline by the maintainer and never enters CI.

## Signing in

Spotify lets a hobby project sign in only a few people, so each listener registers a
Client ID of their own. It's free, and the account that makes it needs Premium.

1. Open aria.fm and choose **Continue with Spotify**. The setup opens.
2. Follow its link to Spotify's developer site and create an app. aria.fm gives you the
   name, the description and the redirect URI to copy.
3. Copy the Client ID Spotify gives you and come back. aria.fm fills it in and checks it.
   It never needs the client secret, so leave that where it is.
4. Sign in. Spotify asks you to agree twice, in the same browser tab.

Already have a Client ID? Paste it at the top of the setup. Its app needs
`http://127.0.0.1:8888/callback` as a redirect URI.

### If your account can't play music

Spotify refuses music to some Premium accounts in apps like aria.fm. If yours is one,
aria.fm offers to set up Soloist, Spotify's own player, which plays the music while you
control it from aria.fm. It needs a key from
[Spotify's Soloist page](https://developer.spotify.com/dashboard/soloist), which is free
with Premium. aria.fm downloads Soloist from Spotify; it isn't part of aria.fm or covered
by its license. Spotify has no Soloist for Intel Macs or for Windows on ARM.
