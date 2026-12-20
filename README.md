<h1 align="center">aria.fm</h1>

<p align="center">
  <b>A native Spotify desktop client.</b><br />
  One Go executable: a native UI, the player core and librespot in the same process.<br />
  Transport commands skip the Web API, so play, pause and seek round-trip in tens of milliseconds.
</p>

<p align="center">
  <a href="https://gitlab.com/cmdly/aria.fm/-/releases"><img alt="Latest release" src="https://img.shields.io/gitlab/v/release/cmdly%2Faria.fm?style=flat-square&label=release&color=1db954" /></a>
  <a href="https://gitlab.com/cmdly/aria.fm/-/pipelines"><img alt="Pipeline status" src="https://img.shields.io/gitlab/pipeline-status/cmdly%2Faria.fm?branch=main&style=flat-square" /></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-7c8da0?style=flat-square" /></a>
  <a href="https://awesomemygo.dev/apps/aria-fm"><img alt="Listed on Awesome MyGo" src="https://awesomemygo.dev/badge.svg" height="20" /></a>
</p>

<p align="center">
  <img alt="Go 1.27" src="https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go&logoColor=white" />
  <img alt="MyGo 1.0 beta" src="https://img.shields.io/badge/MyGo-1.0%20beta-7c8da0?style=flat-square" />
  <img alt="librespot 0.8" src="https://img.shields.io/badge/librespot-0.8-1db954?style=flat-square&logo=spotify&logoColor=white" />
</p>

<div align="center">
  <img src="docs/screenshot.png" alt="aria.fm screenshot" width="700" />
</div>

<div align="center">
  <img src="docs/lyrics-demo.gif" alt="Lyrics overlay auto-scrolling in time with playback" width="700" />
</div>

---

## Highlights

- **FFI-first transport.** Play, pause, seek, next, previous and volume go straight to librespot's Spirc command channel through a Rust FFI shim. The Web API is the fallback for when aria.fm isn't the active Connect device.
- **A remote for your other devices.** The devices panel lists every Spotify Connect device on the account and moves the sound between them. While another device is playing, aria.fm is its remote, as Spotify's own apps are: a play, the transport, the queue and the volume slider act on that device, and the bar shows what it is playing.
- **Your own listening stats.** aria.fm keeps a record of what you play, on your computer only, and Stats reads it: an Overview of totals and your top artists, tracks, albums and genres for any period, a Recents feed, a Recap, a calendar of your days, and a page for each artist and genre. Preferences ▸ History pauses the recording, exports it as JSON Lines or CSV, and deletes a range of dates or all of it.
- **A Now playing panel.** Lyrics, the artist, the credits and what plays next for the current song, and what autoplay is basing its picks on. Side panels sit beside the page when the window has room and over it when it doesn't.
- **Instant volume.** Local gain is applied *post-buffer*, so a slider drag is audible inside one frame. Left to librespot's SoftMixer, ~500ms of pre-buffered PCM would keep playing at the old level.
- **Ten themes.** Catppuccin Mocha, Dracula, Everforest, Gruvbox Dark, Kanagawa, Nord, One Dark, Rosé Pine, Solarized Dark and Tokyo Night, alongside aria.fm's own. Each supplies its ground, text and accent; the ramp between them is derived, so a theme keeps aria.fm's proportions rather than an editor's. None ships until every piece of text clears WCAG AA against it.
- **Synced lyrics.** Pulled from Spotify's `color-lyrics` endpoint, the same source the official client uses, and auto-scrolled in time with playback.
- **Radio stations.** Start radio on any track, album, artist or playlist for an endless mix that refills as it drains, reached through librespot's autoplay engine rather than assembled as a playlist.
- **Credits.** Performers, writers and producers for a track, from any right-click menu.
- **Volume normalization.** Optional loudness matching between tracks. It also buys back the headroom a locally attenuated stream would otherwise lack.
- **10-band equalizer.** An RBJ peaking-biquad cascade on the local output path, nine presets plus curves of your own saved by name, trimmed for headroom so a boosted curve can't clip. It only affects local output and never touches the stream Spotify sees. Playback also has a volume level, mono output, and a switch that skips explicit songs.
- **Offline cache.** librespot's encrypted-chunk cache with a configurable LRU cap, plus a capped cover-art cache that trims oldest-first.
- **Linux system integration.** An MPRIS service, so media keys, the lockscreen and the desktop volume sliders route into the same FFI path the in-app controls use. On macOS the app has a Now Playing entry in Control Center and answers the media keys, through MyGo's `MPNowPlayingInfoCenter` and `MPRemoteCommandCenter` support.
- **Fits any window.** A labeled sidebar you can drag between 224 and 360px wide, a 56px icon rail, and a drawer below 520px; a single-row player bar; and narrow widths that move controls into a `⋯` sheet rather than dropping them.
- **Works from the keyboard.** A command palette (Ctrl/⌘+K), Back and Forward (Alt+←/→), the volume on Ctrl/⌘+↑/↓, and a track list that is one Tab stop: the arrows choose a song, Enter plays it, and Shift+F10 or the Menu key opens its menu. Dialogs keep the keyboard until they close.
- **Report a problem from inside the app.** A form sends a bug report with only what you choose to include; see [Privacy](#privacy).
- **Native, one process.** The whole interface is drawn natively with [MyGo](https://github.com/egoist/mygo) and calls the player core directly: no webview, no local HTTP server, no Node runtime. One executable per platform, and it builds cgo-free everywhere.
- **Session resilience.** Auto-reconnect with backoff, retry on transient Spotify 5xx, and a strip that says so when aria.fm can't reach Spotify at all.
- **License-clean.** aria.fm is MIT. What it links and embeds is MIT, Apache-2.0, BSD or ISC almost throughout; the audio decoders inside the playback library are MPL-2.0, used unmodified. Every license is in `THIRD-PARTY-NOTICES.txt`, in every package and in Preferences ▸ About; the deb also carries it as its copyright file (`cmd/finish-deb`). No GPL-adjacent Spotify client was used as an influence source.

## Install

You need a Spotify **Premium** account, because librespot's playback path requires one.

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

### Arch Linux

<a href="https://aur.archlinux.org/packages/aria-fm-bin"><img alt="AUR version" src="https://img.shields.io/aur/version/aria-fm-bin?style=flat-square&logo=archlinux&logoColor=white&label=aria-fm-bin" /></a>

```bash
yay -S aria-fm-bin        # or: paru -S aria-fm-bin
```

### Fedora

A [COPR](https://copr.fedorainfracloud.org/coprs/cmdly/aria-fm) repacks the
release tarball for Fedora 43, 44 and rawhide.

```bash
sudo dnf copr enable cmdly/aria-fm
sudo dnf install aria-fm
```

### Debian and Ubuntu

The project runs its own apt repository. Tested on bookworm, trixie, and Ubuntu
22.04 and 24.04.

```bash
sudo curl -fsSL https://aria.fm/apt/aria-fm.sources \
  -o /etc/apt/sources.list.d/aria-fm.sources
sudo apt update && sudo apt install aria-fm
```

That single `.sources` file carries the repository's signing key inline. For apt
older than 2.4, the classic two-file recipe is in
[`packaging/README.md`](packaging/README.md). apt is the only update channel for
a `.deb` install. The in-app updater deliberately leaves dpkg alone.

### Flatpak

The manifest (`packaging/flatpak/fm.aria.Client.yml`) builds from the same
release tarball and can be built locally with `flatpak-builder`; see
[`packaging/README.md`](packaging/README.md).

### Any Linux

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

### Windows

Download `aria-fm-setup-v<version>.exe` from the
[releases page](https://gitlab.com/cmdly/aria.fm/-/releases) and run it. It
installs per user, into `%LOCALAPPDATA%\Programs\aria.fm`, so it needs no
administrator rights. It carries no
Authenticode signature, so SmartScreen shows an unknown-publisher warning on
first run: **More info → Run anyway**.

### macOS

Download a `.dmg` from the
[releases page](https://gitlab.com/cmdly/aria.fm/-/releases). `mac-universal`
runs natively on Apple Silicon and Intel; `mac-arm64` is a smaller
Apple-Silicon-only download. Mount it and drag aria.fm to Applications.

Since 0.7.5 the dmg and the app inside it are Developer ID signed, notarized by
Apple and stapled, so it opens with no Gatekeeper warning and no network
round-trip on first launch. A Homebrew cask exists in
[`packaging/homebrew/`](packaging/homebrew/) but is not published to a tap yet.

## Architecture

aria.fm is a single Go executable. `internal/window` draws the interface with
MyGo's native `ui` package and calls the `app.App` service in the same
process. There is no webview, no local HTTP or WebSocket server and no
JavaScript runtime. The librespot cdylib is loaded into the same process
through purego, so nothing on any platform needs cgo.

```mermaid
flowchart TB
    subgraph proc["aria.fm · one Go process"]
        ui["Native UI<br/>internal/window (MyGo ui)"]
        core["app.App<br/>transport · library · playlists<br/>lyrics · radio · settings"]
    end

    lib["librespot 0.8<br/>Rust cdylib, in-process"]
    ap["Spotify access point<br/>audio + Spirc"]
    api["Spotify Web API"]

    ui -->|"method calls"| core
    core -.->|"events, on the UI thread"| ui
    core -->|"purego FFI"| lib
    core -->|"HTTPS"| api
    lib <-->|"TLS"| ap
```

aria.fm runs librespot in-process so transport can skip the Web API entirely.
The Go layer holds the Spirc command channel; the Rust crate underneath owns
audio decoding and the Spotify session. Which path a given command takes is one
decision:

```mermaid
flowchart LR
    cmd(["play · pause · seek<br/>next · prev · volume"]) --> gate{"app.localActive"}
    gate -->|"aria.fm owns playback"| spirc["Spirc command channel<br/>through the FFI shim"]
    gate -->|"a phone or another<br/>client owns it"| web["Spotify Web API<br/>/v1/me/player/*"]
    spirc --> fast(["tens of milliseconds"])
    web --> slow(["a network round-trip"])
```

### Layout

```
aria.fm/
├── app/                # App core: the service the UI calls, session FSM, poll loop, remote control
├── cmd/
│   ├── aria.fm/        # The desktop app: main(), flags, the -fixture data
│   ├── finish-deb/     # Packaging step for the .deb
│   └── *-smoke, *-probe  # Manual diagnostics (audio, auth, FFI, Web API, radio, updater)
├── internal/
│   ├── window/         # The whole interface, drawn with MyGo's native ui package, and its tests
│   │                   #   (PORTING.md: how it was ported; PARITY.md: the parity ledger)
│   ├── boot/           # boot.Open: builds app.App from the subsystems below
│   ├── audio/          # local output (oto/v3, purego ALSA): post-decode gain, drain-on-pause
│   │   └── eq/         # 10-band peaking-biquad equalizer on the s16le path
│   ├── cache/          # cache root, layout and usage stats (librespot owns the audio LRU)
│   ├── history/        # the play log behind Stats: one SQLite row per finished stream
│   ├── imgproxy/       # cover-art fetch with a host allowlist and a capped disk cache
│   ├── librespot/      # purego bridge to librespot-ffi (cdylib go:embed'd on linux/darwin)
│   ├── logx/           # logging: log/slog, readable lines, a level per area
│   ├── mpris/          # godbus MPRIS player (Linux)
│   ├── nowplaying/     # what macOS Now Playing shows and when (the system side is MyGo's)
│   ├── platform/       # what the app needs from the OS before and around the window
│   ├── radio/          # autoplay station resolve + endless paging/dedup
│   ├── report/         # in-app bug reports: the form's draft, scrubbing, sending
│   ├── secretstore/    # OS keyring backend for provider secrets
│   ├── settings/       # JSON-persisted prefs (volume, cache cap, theme, …)
│   ├── store/          # SQLite metadata cache (warm library loads)
│   ├── theme/          # color system: design tokens, the ten themes, contrast checks
│   ├── tick/, work/    # repeating and one-shot background work, panics contained
│   ├── updater/        # minisign-verified self-updater (GitLab releases)
│   ├── webapi/         # Typed Spotify Web API client, lyrics, credits
│   ├── whatsnew/       # "What's New" bullets from docs/releases front-matter
│   └── …               # test and proof support: repocheck, srctest, signinproof, liveproof, upstream
├── pkg/types/          # Shared DTOs between app and the UI
├── mygo.json           # MyGo packaging config (name, identifier, icons, out dir)
├── packaging/          # AUR · RPM/COPR · Flatpak · Homebrew cask, icons, metainfo
└── docs/releases/      # Per-tag notes; front-matter feeds in-app What's New
```

Spotify sign-in and the provider registration come from two separate modules,
`aria.fm/provider/spotify` and `aria.fm/sdk`; see
[`docs/adr/0001-providers-sdk.md`](docs/adr/0001-providers-sdk.md).

### The UI boundary

`internal/window/backend.go` declares `Backend`: every `app.App` method the UI
calls, with App's own signatures. The live app satisfies it as it is, and the
UI tests substitute a fixture. Calls that can block on the network run off the
main thread. App's events reach the window through an `app.Emitter` that hands
each one to the UI thread. Both sides share the Go types in `pkg/types`, so a
changed DTO or a removed method is a compile error rather than a silent break.

## Stack

| Layer        | Tech                                                                       |
|--------------|----------------------------------------------------------------------------|
| Audio        | librespot 0.8, oto/v3, purego (cgo-free FFI and ALSA)                      |
| Core         | Go 1.27 (`app/`, `internal/`)                                              |
| UI           | [MyGo](https://github.com/egoist/mygo) 1.0 (beta) native `ui` package (`internal/window`); GTK 3 on Linux, loaded through purego |
| System bus   | godbus/dbus/v5 (MPRIS, Linux)                                              |
| Storage      | modernc.org/sqlite (metadata cache, play log), zalando/go-keyring (tokens) |
| Build        | [go-task](https://taskfile.dev); `mygo build` packages every platform; the librespot-ffi cdylib is fetched prebuilt from [its own repo](https://gitlab.com/cmdly/librespot-ffi) |

## Build

Tasks live in `Taskfile.yml` and need [go-task](https://taskfile.dev);
[`docs/development-guide.md`](docs/development-guide.md) has the longer version.
There is no Node, Bun or npm step anywhere.

```bash
# Dev: stage the pinned cdylib, build build/bin/aria.fm, run it.
task dev
task dev VERSION=v0.7.4                # report a version (previews What's New)

# The UI with canned data: no account, no network.
go run ./cmd/aria.fm -fixture

# Tests / lint
task test                              # stages the cdylib, then go test ./...
task lint                              # golangci-lint v2.14.0, four targets; a CI gate at zero findings

# Release packages for the current OS (scripts/package-native.sh).
task build
scripts/package-native.sh v0.9.0 linux # also: win | mac (mac only on a Mac)

# Stage the cdylib on its own (needed before a bare `go build`).
task librespot:stage                   # scripts/fetch-librespot-ffi.sh
```

### How a release is assembled

```mermaid
flowchart LR
    ffi["librespot-ffi cdylib<br/>pinned in librespot-ffi.version"] --> build
    src["cmd/aria.fm + app + internal"] --> build["mygo build<br/>(scripts/package-native.sh)"]

    build --> tar["tar.gz"]
    build --> appimage["AppImage"]
    build --> deb[".deb"]
    build --> nsis["NSIS .exe"]
    build --> dmg["dmg + zip<br/>(signed, notarized)"]

    tar --> aur["AUR"]
    tar --> copr["RPM · COPR"]
    tar --> flatpak["Flatpak"]
    deb --> apt["aria.fm/apt"]
```

`scripts/package-native.sh [VERSION] [linux|win|mac]` stamps the version into
`mygo.json`, links it into `aria.fm/app.version`, runs `mygo build` for the
target, and renames the outputs to the release asset names:

| Target | Output under `dist/` |
|---|---|
| linux | `aria-fm-<tag>-linux-<x86_64\|aarch64>.tar.gz`, `aria.fm-<ver>.AppImage` (`-arm64` on aarch64), `aria-fm_<ver>_<amd64\|arm64>.deb` |
| win | `aria-fm-setup-<tag>.exe` (needs `makensis`) |
| mac | `mac/aria-fm-<tag>-mac-{arm64,universal}.{dmg,zip}`, signed, notarized and stapled, then checked by `scripts/verify-mac-signature.sh` |

`TARGET_ARCH=aarch64` cross-builds the Linux arm64 set. The asset names are
the ones the Electron builds used, which is what lets the self-updater move an
existing install onto the native app. The AppImage is built with a pinned
appimagetool and static type2 runtime; the `.deb` installs to `/opt/aria-fm`
with `/usr/bin/aria-fm`.

The AUR, RPM and Flatpak packages all repack the published tarball rather than
building from source. The `.deb` is the exception: it comes out of `mygo build`
beside the AppImage. See [`packaging/README.md`](packaging/README.md) for the
invariants each one depends on.

On Linux and macOS the cdylib is `go:embed`'d, extracted to the cache dir and
`dlopen`'d at launch; on Windows it ships as `librespot_ffi.dll` beside
`aria.fm.exe`. The loader takes only that copy or an explicit
`ARIA_LIBRESPOT_FFI=/path/to/lib` override. It never walks the filesystem
looking for a sibling dev build. That self-containment is also what makes the
self-updater straightforward: one file to replace, and the new binary carries
its own cdylib rather than overwriting a `.so` already mapped into the running
process.

Because `go:embed` resolves at compile time, a bare `go build` on Linux needs
`internal/librespot/embedded/librespot_ffi.so` in place first. The Taskfile's
dev and test tasks fetch it for you, as does a fresh `wt` worktree's pre-start
hook; otherwise, run `scripts/fetch-librespot-ffi.sh` once. To iterate on the
FFI locally, point the fetch at a local build with
`LIBRESPOT_FFI_LIB=/path/to/artifact`.

## Status

**v0.10.0 is the current release, on Linux, Windows and macOS.** Linux ships x86_64
and aarch64 through the AUR, a Fedora COPR, an apt repository, an AppImage and a
tarball, plus a Flatpak manifest to build locally; Windows through an NSIS
installer; macOS through a signed and notarized dmg. See [Install](#install).

0.10.0 is a big release: Stats from a play log kept on your computer, remote
control of whichever device is playing, a devices panel and a Now playing
panel, side panels that dock beside the page, in-app bug reports, and
better keyboard and screen-reader support.

0.9.0 is the first release built from this tree. Up to 0.8.2, aria.fm was an
Electron shell around a Go sidecar; it is now one native Go program, with only
the playback engine (librespot, through librespot-ffi) in Rust. The features are
the same. Its first launch removes the old version's browser files, around a
gigabyte on a long-used install, and keeps your settings.

0.8.2 added an update channel: choose Beta in Preferences to get new versions
early, while they're still being tested. 0.8.1 was a security and bug-fix release: other
programs on your computer can no longer control the app, and links open in your
browser rather than inside it.
0.8.0 added the theme engine: ten built-in palettes, each checked for contrast
before it's offered. 0.7.7 added track credits, and 0.7.6 added volume
normalization and made outages visible instead of leaving the interface
silently frozen.

The feature baseline:

- Library with Songs / Albums / Artists / Playlists tabs, plus Search, Album, Artist, Playlist and Station pages with stack-style navigation
- Command palette (Ctrl/⌘+K) to play a track in place, jump to an album or artist, or run app commands without leaving the screen
- Pause / Resume / Seek / Next / Previous / Shuffle / Repeat / Volume, all FFI-first
- Right-click context menus across every surface: Save and Follow toggles, Add to queue, Add to playlist, Start radio, View credits, Go to artist · album, Copy link
- Playlist edit details / delete / add-to-playlist for owned playlists
- Radio on any track, album, artist or playlist, with a browsable station page and a now-playing RADIO badge that links to the live queue
- Like toggle on the now-playing bar and every track row, reading one reactive cache so a toggle anywhere updates everywhere
- Synced lyrics overlay with auto-scroll; artist pages with monthly-listener counts
- Ten themes under Preferences ▸ Appearance; 10-band equalizer and volume normalization under Playback
- Offline audio cache and cover-art cache, both capped, both reported and clearable from Preferences
- Linux MPRIS (media keys, lockscreen, desktop volume); macOS Now Playing widget and media keys
- Queue panel; a What's New summary after each update, always reachable from Preferences
- Self-update on AppImage, Windows and macOS; package-manager installs update through their package manager
- Stats, from a play log kept on your computer: Overview, Recents, Recap, a calendar of days, artist and genre pages, full rankings; the log can be paused, exported and pruned from Preferences ▸ History
- A devices panel, and remote control of whichever device is playing: plays, the transport, the queue and the volume go to it
- A Now playing panel: lyrics, the artist, credits, what plays next and what autoplay is based on
- Side panels that dock beside the page; Back and Forward; a sidebar whose edge drags
- A queue in three parts, with whole albums and playlists queueable; removing from the library offers Undo
- Playback: a volume level, mono output, an explicit-song switch, saved equalizer curves; mute on the speaker icon; time left on the duration
- In-app bug reports
- Keyboard and screen-reader support: track lists as one Tab stop with arrows, Enter and Shift+F10; dialogs that keep the keyboard

Full history: [`docs/release-history.md`](docs/release-history.md).

Deferred to post-v0: light mode, Windows code signing, Windows SMTC now-playing,
show and episode detail pages.

## Docs

- [`docs/development-guide.md`](docs/development-guide.md): setup, build / run / test, the smoke binaries under `cmd/`
- [`docs/architecture.md`](docs/architecture.md): component map, key flows, concurrency model
- [`docs/release-history.md`](docs/release-history.md): every version, newest first
- [`docs/releases/`](docs/releases/): per-tag notes; the source of each GitLab release description and of in-app What's New
- [`packaging/README.md`](packaging/README.md): AUR / RPM+COPR / deb+apt / Flatpak / Homebrew invariants and gotchas
- [`docs/RELEASING.md`](docs/RELEASING.md): the ordered release sequence, signing and per-platform verification
- [`internal/window/PORTING.md`](internal/window/PORTING.md): how the UI was ported to MyGo, and the rules a UI change follows
- [`internal/window/PARITY.md`](internal/window/PARITY.md): the parity ledger against the old interface, deliberate deviations included

## Privacy

aria.fm sends no telemetry to the project. Your Spotify sign-in is stored in
your system keyring, and the play history behind Stats in a file on your own
computer; neither leaves it. Recording can be paused, and the history exported
or deleted, from Preferences ▸ History.

The one thing that goes to the project is a bug report, and only when you send
one. It carries what you type, and only the extras you tick: an email address
to reply to, the app's log with identifying details scrubbed out, a screenshot
of the window, the song that was playing. It also says which OS release and
kernel you are on, so a bug can be reproduced. Full policy at
[aria.fm/privacy](https://aria.fm/privacy.html).

macOS builds are Developer ID signed and notarized. Windows and Linux binaries
carry no OS-level code signature, so verify those downloads come from the
[releases page](https://gitlab.com/cmdly/aria.fm/-/releases). In-app self-updates
are verified before launch against a
[minisign](https://jedisct1.github.io/minisign/) key embedded in the app and
published as [`aria-fm-release.pub`](aria-fm-release.pub); the signing key is
held offline by the maintainer and never enters CI.

## License

MIT. See [LICENSE](LICENSE).
