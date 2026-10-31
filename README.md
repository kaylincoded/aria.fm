<h1 align="center">aria.fm</h1>

<p align="center">
  <b>A native Spotify desktop client.</b><br />
  A Go core (an HTTP/WebSocket server plus in-process librespot) behind an Electron shell.<br />
  Transport commands skip the Web API, so play, pause and seek round-trip in tens of milliseconds.
</p>

<p align="center">
  <a href="https://gitlab.com/cmdly/aria.fm/-/releases"><img alt="Latest release" src="https://img.shields.io/gitlab/v/release/cmdly%2Faria.fm?style=flat-square&label=release&color=1db954" /></a>
  <a href="https://gitlab.com/cmdly/aria.fm/-/pipelines"><img alt="Pipeline status" src="https://img.shields.io/gitlab/pipeline-status/cmdly%2Faria.fm?branch=main&style=flat-square" /></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-7c8da0?style=flat-square" /></a>
</p>

<p align="center">
  <img alt="Go 1.26" src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white" />
  <img alt="Electron 42" src="https://img.shields.io/badge/Electron-42-47848f?style=flat-square&logo=electron&logoColor=white" />
  <img alt="React 19" src="https://img.shields.io/badge/React-19-61dafb?style=flat-square&logo=react&logoColor=white" />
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
- **Instant volume.** Local gain is applied *post-buffer*, so a slider drag is audible inside one frame. Left to librespot's SoftMixer, ~500ms of pre-buffered PCM would keep playing at the old level.
- **Ten themes.** Catppuccin Mocha, Dracula, Everforest, Gruvbox Dark, Kanagawa, Nord, One Dark, Rosé Pine, Solarized Dark and Tokyo Night, alongside aria.fm's own. Each supplies its ground, text and accent; the ramp between them is derived, so a theme keeps aria.fm's proportions rather than an editor's. None ships until every piece of text clears WCAG AA against it.
- **Synced lyrics.** Pulled from Spotify's `color-lyrics` endpoint, the same source the official client uses, and auto-scrolled in time with playback.
- **Radio stations.** Start radio on any track, album, artist or playlist for an endless mix that refills as it drains, reached through librespot's autoplay engine rather than assembled as a playlist.
- **Credits.** Performers, writers and producers for a track, from any right-click menu.
- **Volume normalization.** Optional loudness matching between tracks. It also buys back the headroom a locally attenuated stream would otherwise lack.
- **10-band equalizer.** An RBJ peaking-biquad cascade on the local output path, nine presets, trimmed for headroom so a boosted curve can't clip. It only affects local output and never touches the stream Spotify sees.
- **Offline cache.** librespot's encrypted-chunk cache with a configurable LRU cap, plus a capped cover-art cache that trims oldest-first.
- **Linux system integration.** An MPRIS service, so media keys, the lockscreen and the desktop volume sliders route into the same FFI path the in-app controls use. macOS gets `MPNowPlayingInfoCenter` and media keys.
- **Fits any window.** A three-state sidebar (labeled, 56px icon rail, off-canvas below 520px), a single-row player bar, and narrow widths that relocate controls into a `⋯` sheet rather than dropping them.
- **Session resilience.** Auto-reconnect with backoff, retry on transient Spotify 5xx, and a strip that says so when the backend can't reach Spotify at all. The Electron shell supervises the sidecar and restarts it within about a second, keeping the renderer's scroll, tab and filter across the restart.
- **License-clean.** MIT throughout, including the librespot crate. No GPL-adjacent Spotify client was used as an influence source.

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

Grab the self-contained AppImage (it updates itself in place) or the tarball
from the [releases page](https://gitlab.com/cmdly/aria.fm/-/releases).

```bash
# AppImage
chmod +x aria.fm-*.AppImage && ./aria.fm-*.AppImage

# or the tarball
tar xzf aria-fm-*-linux-x86_64.tar.gz
cd aria-fm-*-linux-x86_64 && ./aria-shell
```

Every release also carries version-less `latest` alias links.

### Windows

Download `aria-fm-setup-v<version>.exe` from the
[releases page](https://gitlab.com/cmdly/aria.fm/-/releases) and run it. It's an
assisted per-machine installer that lets you pick the install directory. It carries no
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

The Electron `main` process spawns `aria-server` as a sidecar, waits for
`/health`, then loads the server-hosted UI in a `BrowserWindow`. On Linux this
moved the webview from WebKitGTK, which topped out around 60fps on the test
panel, to Chromium, which runs at the display's full refresh rate. One shell now
covers all three platforms.

```mermaid
flowchart TB
    subgraph shell["Electron shell"]
        ui["React renderer<br/>(Chromium)"]
    end

    subgraph sidecar["aria-server · Go"]
        iris["Iris HTTP/WS server"]
        core["app<br/>transport · library · playlists<br/>lyrics · radio · settings"]
    end

    lib["librespot 0.8<br/>Rust cdylib, in-process"]
    ap["Spotify access point<br/>audio + Spirc"]
    api["Spotify Web API"]

    ui -->|"POST /api/&lt;Method&gt;"| iris
    iris -.->|"/ws events"| ui
    iris --> core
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
├── app/                # App core: the Go surface exposed to the UI
├── cmd/
│   ├── aria-server/    # Headless entry: Iris HTTP/WS server hosting `app`
│   └── *-smoke, *-probe  # Manual diagnostics (audio, auth, FFI, Web API, radio)
├── internal/
│   ├── audio/          # oto/v3 player: post-decode gain, drain-on-pause
│   │   └── eq/         # 10-band peaking-biquad equalizer on the s16le path
│   ├── auth/           # OAuth + login5 token exchange
│   ├── cache/          # encrypted-chunk LRU on top of librespot's cache
│   ├── imgproxy/       # cover-art proxy with an SSRF allowlist
│   ├── library/        # Liked Songs, saved albums, followed artists
│   ├── librespot/      # purego bridge to librespot-ffi (cdylib go:embed'd)
│   ├── localorigin/    # same-origin guard for /api + /ws
│   ├── lyrics/         # color-lyrics fetch via spclient
│   ├── mpris/          # godbus MPRIS player (Linux)
│   ├── nowplaying/     # macOS Now Playing (MPNowPlayingInfoCenter) + media keys
│   ├── playback/       # Connect device gating + play/queue helpers
│   ├── radio/          # autoplay station resolve + endless paging/dedup
│   ├── search/         # Web API search
│   ├── settings/       # JSON-persisted prefs (volume, cache cap, theme, …)
│   ├── store/          # SQLite metadata cache (warm library loads)
│   ├── updater/        # minisign-verified self-updater (GitLab releases)
│   ├── webapi/         # Typed Spotify Web API client
│   ├── webui/          # go:embed of the built frontend (production builds)
│   ├── whatsnew/       # "What's New" bullets from docs/releases front-matter
│   └── wshub/          # WebSocket fan-out hub that pushes events to the UI
├── pkg/types/          # Wire-format DTOs (mirrored on the JS side)
├── frontend/           # React 19 + TS 7 + Tailwind 4 + Vite 8 + Bun
│   └── src/lib/theme/  # theme catalog, derived ramps, contrast validation
├── electron/           # Electron shell; spawns + supervises aria-server
├── packaging/          # AUR · RPM/COPR · deb/apt · Flatpak · Homebrew cask
└── docs/releases/      # Per-tag notes; front-matter feeds in-app What's New
```

### The HTTP/WS boundary

Every exported `App` method is reachable at `POST /api/<Method>` with positional
JSON args, and events stream over a `/ws` WebSocket. The frontend calls through
hand-written typed wrappers in `frontend/src/lib/backend.ts`, and the DTOs in
`pkg/types/spotify.go` are mirrored by hand in `frontend/src/types/spotify.ts`.
Server-side dispatch is reflective (one registrar wires every method), but the
surface the UI touches stays typed on both ends.

Because dispatch is reflective, deleting an exported method deletes an HTTP
endpoint with no compile error on either side of the wire. Two CI gates cover
that seam: `TestAPISurfaceMatchesGolden` pins the route table, and
`TestFrontendRPCNamesAreRegistered` resolves every `rpc<T>("Name")` in
`backend.ts` against the registered methods.

## Stack

| Layer        | Tech                                                                       |
|--------------|----------------------------------------------------------------------------|
| Audio        | librespot 0.8, oto/v3, purego (cgo-free FFI)                               |
| Core         | Go 1.26, Iris HTTP/WS server (`cmd/aria-server`)                           |
| Shell        | Electron 42 (Chromium), electron-builder 26                                |
| Frontend     | React 19, TypeScript 7 (tsgo), Tailwind 4, Vite 8, Bun; react-virtuoso, cmdk, ogl |
| System bus   | godbus/dbus/v5 (MPRIS, Linux)                                              |
| Build        | [go-task](https://taskfile.dev); the frontend is `go:embed`'d into the sidecar and the librespot-ffi cdylib is fetched prebuilt from [its own repo](https://gitlab.com/cmdly/librespot-ffi) |

## Build

Tasks live in `Taskfile.yml` and need [go-task](https://taskfile.dev);
[`docs/development-guide.md`](docs/development-guide.md) has the longer version.

```bash
# One-time: frontend deps + Electron shell deps
task frontend:install                  # bun install (frontend/)
(cd electron && npm install)

# Dev: build the frontend, stage the pinned cdylib, build a dev aria-server,
# then launch the shell, which spawns the sidecar and loads its UI.
task dev

# Tests / lint
task test                              # stages the cdylib, then go test ./...
task lint                              # golangci-lint run ./...
task frontend:lint

# Production sidecar for the current OS (-tags production: frontend + cdylib
# embedded). linux:build / darwin:build / windows:build pick a target.
task build

# Release: production sidecar packaged via electron-builder.
scripts/package-electron.sh            # linux (default); also: mac | win

# Stage the cdylib on its own (needed before a bare `go build`).
task librespot:stage                   # scripts/fetch-librespot-ffi.sh
```

### How a release is assembled

```mermaid
flowchart LR
    ffi["librespot-ffi cdylib<br/>pinned in librespot-ffi.version"] --> embed
    fe["frontend<br/>bun run build"] --> embed["go build -tags production<br/>go:embed frontend + cdylib"]
    embed --> bin["aria-server<br/>one self-contained binary"]
    bin --> eb["electron-builder"]

    eb --> tar["tar.gz"]
    eb --> appimage["AppImage"]
    eb --> deb[".deb"]
    eb --> dmg["dmg + zip"]
    eb --> nsis["NSIS .exe"]

    tar --> aur["AUR"]
    tar --> copr["RPM · COPR"]
    tar --> flatpak["Flatpak"]
    deb --> apt["aria.fm/apt"]
```

The AUR, RPM and Flatpak packages all repack the published tarball rather than
building from source, since it already contains the shell, its bundled Chromium, and
the sidecar. The `.deb` is the exception: it is an electron-builder target
produced beside the AppImage. See [`packaging/README.md`](packaging/README.md)
for the invariants each one depends on.

A dev `go build` serves `frontend/dist` from disk. A `-tags production` build
`go:embed`s the frontend into the binary and embeds the cdylib, which is
extracted to the cache dir and `dlopen`'d at launch. The loader takes only that
embedded copy or an explicit `ARIA_LIBRESPOT_FFI=/path/to/lib` override. It
never walks the filesystem looking for a sibling dev build. That self-containment is
also what makes the self-updater straightforward: one file to replace, and the
new binary carries its own cdylib rather than overwriting a `.so` already mapped
into the running process.

Because `go:embed` resolves at compile time, a bare `go build` on Linux needs
`internal/librespot/embedded/librespot_ffi.so` in place first. The Taskfile's
build and test tasks fetch it for you; otherwise, run
`scripts/fetch-librespot-ffi.sh` once. To iterate on the FFI locally, point the
fetch at a local build with `LIBRESPOT_FFI_LIB=/path/to/artifact`.

## Status

**v0.8.2 is the current release, on Linux, Windows and macOS.** Linux ships x86_64
and aarch64 through the AUR, a Fedora COPR, an apt repository, an AppImage and a
tarball, plus a Flatpak manifest to build locally; Windows through an NSIS
installer; macOS through a signed and notarized dmg. See [Install](#install).

0.8.2 adds an update channel: choose Beta in Preferences to get release
candidates before they ship. 0.8.1 was a security and bug-fix release: other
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
- Queue panel; a What's New summary after each update, always reachable from Settings
- Self-update on AppImage, Windows and macOS; package-manager installs update through their package manager

Full history: [`docs/release-history.md`](docs/release-history.md).

Deferred to post-v0: light mode, Windows code signing, Windows SMTC now-playing,
show and episode detail pages.

## Docs

- [`docs/development-guide.md`](docs/development-guide.md): setup, build / run / test, the smoke binaries under `cmd/`
- [`docs/architecture.md`](docs/architecture.md): component map, key flows, concurrency model
- [`docs/release-history.md`](docs/release-history.md): every version, newest first
- [`docs/releases/`](docs/releases/): per-tag notes; the source of each GitLab release description and of in-app What's New
- [`packaging/README.md`](packaging/README.md): AUR / RPM+COPR / deb+apt / Flatpak / Homebrew invariants and gotchas
- [`electron/README.md`](electron/README.md): the shell, sidecar lifecycle, environment variables

## Privacy

aria.fm does not collect, store or transmit any personal information, and sends
no telemetry to the project. Spotify authentication tokens are stored locally on
your own machine. Full policy at [aria.fm/privacy](https://aria.fm/privacy.html).

macOS builds are Developer ID signed and notarized. Windows and Linux binaries
carry no OS-level code signature, so verify those downloads come from the
[releases page](https://gitlab.com/cmdly/aria.fm/-/releases). In-app self-updates
are verified before launch against a
[minisign](https://jedisct1.github.io/minisign/) key embedded in the app and
published as [`aria-fm-release.pub`](aria-fm-release.pub); the signing key is
held offline by the maintainer and never enters CI.

## License

MIT. See [LICENSE](LICENSE).
