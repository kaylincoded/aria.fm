<div align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/wordmark-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="docs/brand/wordmark-light.svg" />
    <img alt="aria.fm" src="docs/brand/wordmark.svg" width="260" />
  </picture>
<br /><br />
  <b>A fast, native Spotify client for Linux, macOS and Windows.</b><br />
  No Electron, no browser underneath. Just your music.
<br /><br />
  <a href="https://aria.fm">Website</a> ·
  <a href="#install">Install</a> ·
  <a href="docs/features.md">Features</a> ·
  <a href="https://report.aria.fm/">Report a bug</a>
<br /><br />
  <img src="docs/demo-artist.webp" alt="Scrolling an artist's page in aria.fm, opening an album and playing a song from it" width="900" />
</div>

<br />

- **Instant controls.** Play, pause and seek respond in tens of milliseconds.
- **Your listening stats.** Top artists, tracks, albums and genres for any period, kept on your computer.
- **Runs your other devices.** Move the music to a speaker, TV or phone and control it from here.
- **Keyboard friendly.** Ctrl/⌘+K finds and plays anything.
- **Sounds how you like it.** 10-band equalizer, volume normalization and mono.
- **The rest of it.** Synced lyrics, song credits, radio from any track, and media keys.

<br />

<div align="center">
  <img src="docs/demo-search.webp" alt="Opening search and typing bohemian, which finds Bohemian Rhapsody by Queen" width="49%" />
  <img src="docs/demo-devices.webp" alt="Opening the devices list and moving the song to the kitchen speaker" width="49%" />
<br /><br />
  <img src="docs/stats.webp" alt="The Stats page at All time: 159,571 minutes and 52,727 plays, with the top artists, tracks and albums" width="900" />
</div>

## Install

**v0.10.0 is the current release.** You need **Spotify Premium**.

> **Not open to everyone yet.** Spotify limits how many people can sign in to a hobby
> project like this one, and each account has to be added by hand. If yours hasn't been,
> aria.fm will install but stop at sign-in. We're working on letting you sign in with
> your own Spotify Client ID instead.

| | |
|---|---|
| **Arch** | `yay -S aria-fm-bin` |
| **Fedora** | `sudo dnf copr enable cmdly/aria-fm && sudo dnf install aria-fm` |
| **Debian, Ubuntu** | [Add the apt repository](docs/install.md#debian-and-ubuntu) |
| **Any Linux** | [AppImage or tarball](https://gitlab.com/cmdly/aria.fm/-/releases) |
| **macOS** | [Signed and notarized dmg](https://gitlab.com/cmdly/aria.fm/-/releases) |
| **Windows** | [Installer](https://gitlab.com/cmdly/aria.fm/-/releases) (unsigned, so SmartScreen will ask: **More info → Run anyway**) |

More detail for each is in the [install guide](docs/install.md).

## Privacy

No telemetry. Your sign-in stays in your system keyring and your history stays on
your computer. The project only hears from you if you send a bug report.
[Full policy](https://aria.fm/privacy.html).

## Under the hood

One Go executable, with the interface drawn by [MyGo](https://github.com/egoist/mygo)
and [librespot](https://github.com/librespot-org/librespot) playing in the same process.
The bridge between them is [librespot-ffi](https://gitlab.com/cmdly/librespot-ffi), our own
Rust library, which lets Go drive librespot directly without cgo.
Start with the [architecture](docs/architecture.md) or the
[development guide](docs/development-guide.md).

aria.fm is developed on [GitLab](https://gitlab.com/cmdly/aria.fm). The GitHub copy is a
mirror, so please open [issues](https://gitlab.com/cmdly/aria.fm/-/work_items) and merge requests on GitLab. No GitLab account? Report a
problem at [report.aria.fm](https://report.aria.fm/) instead.

[MIT licensed](LICENSE), with third-party licenses in
[THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt). Not affiliated with Spotify.
