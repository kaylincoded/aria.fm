# aria.fm

**A native Spotify desktop client.** Go core (HTTP/WebSocket server + librespot) behind an Electron shell. Transport commands skip the Web API — play/pause/seek round-trip in tens of milliseconds.

![Go 1.26](https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white)
![Electron 42](https://img.shields.io/badge/Electron-42-47848f?style=flat-square&logo=electron&logoColor=white)
![librespot 0.8](https://img.shields.io/badge/librespot-0.8-1db954?style=flat-square&logo=spotify&logoColor=white)
![React 19](https://img.shields.io/badge/React-19-61dafb?style=flat-square&logo=react&logoColor=white)
![License MIT](https://img.shields.io/badge/License-MIT-7c8da0?style=flat-square)

<div align="center">
  <img src="docs/screenshot.png" alt="aria.fm screenshot" width="700" />
  <img src="docs/lyrics-demo.gif" alt="Lyrics overlay auto-scrolling in time with playback" width="700" />
</div>

---

- [Features](#features)
- [Screenshots & Demos](#screenshots--demos)
- [Architecture](#architecture)
- [Stack](#stack)
- [Install](#install)
  - [Arch Linux (AUR)](#arch-linux-aur)
  - [Other Linux (AppImage / tarball)](#other-linux-appimage--tarball)
  - [Windows (installer)](#windows-installer)
  - [macOS (DMG)](#macos-dmg)
- [Quick Start (Development)](#quick-start-development)
  - [Prerequisites](#prerequisites)
  - [One-command dev](#one-command-dev)
  - [Step-by-step dev](#step-by-step-dev)
- [Build for Distribution](#build-for-distribution)
- [Troubleshooting](#troubleshooting)
- [Privacy](#privacy)
- [Changelog](#changelog)
- [License](#license)

---

## Features

- **FFI-first transport** — Pause, play, seek, next, previous, and volume go straight to librespot's Spirc command channel through a Rust FFI shim. The Spotify Web API is a fallback when aria.fm isn't the active Connect device.
- **Instant volume** — Local oto gain applied post-buffer, audible inside one frame. Spotify-cloud volume stays pinned at 100%. librespot's SoftMixer normally leaves ~500ms of pre-buffered PCM playing at the old level; aria.fm skips that.
- **Synced lyrics** — Pulled from Spotify's `color-lyrics` spclient endpoint (the same source the official client uses) through librespot's client-token, then auto-scrolled in time with playback.
- **Right-click context menus** — Track rows get a full menu: Save / Remove from Liked Songs (with a live checkmark), Add to queue, Start radio, Go to radio, Go to artist (submenu when multiple), Go to album, Copy link. Album, artist, and playlist menus carry the same surface for follow toggles and share.
- **Radio stations** — Start radio on any track, album, artist, or playlist. Endless mix, refilling the queue as it drains. Tracks generated on demand via Spotify's autoplay engine (reached through librespot), not stored as a playlist. Go to radio opens the station as a browsable page seeded with the entity's artwork. While one plays, a RADIO badge on the now-playing bar links back to the live queue with the current track highlighted. A track with no station of its own falls back to its primary artist's radio.
- **Like from anywhere** — Heart toggle on the now-playing bar and every track row — shown on hover, or always lit when saved. Reactive `librarySet` cache updates every instance at once. 50 hearts on a page batch into a single API call instead of 50.
- **Now-playing links through** — Click the track title in the now-playing bar and it opens the album, scrolled to the track you're hearing — the way the title behaves in Spotify and Apple Music.
- **Command palette** — Ctrl/⌘+K to search-and-act from any view: play a track, jump to an album/artist, or fire app commands (navigate, play/pause, shuffle, preferences) without leaving the screen.
- **Offline cache** — Encrypted-audio chunk cache with configurable LRU cap in Preferences, size readout in the sidebar.
- **Linux MPRIS + macOS Now Playing** — Media keys, lockscreen, volume sliders, and the macOS Now Playing widget (MPNowPlayingInfoCenter) all route through the same FFI transport path the in-app controls use.
- **Session resilience** — Auto-reconnect with backoff (2s, 5s, 15s, 60s), a connection banner that shows the next retry, and resume of cached audio after restart. Spotify Web API calls retry once on 5xx and 429 before the error reaches the user. Token refreshes retry transient token-endpoint failures. A genuinely revoked refresh token drops you to a clean re-auth instead of looping the reconnect.
- **Typed HTTP/WS boundary** — The Go core runs an Iris v12 server: every exported `App` method is reachable at `POST /api/<Method>` (positional JSON args), and events stream over a `/ws` WebSocket. The frontend calls through hand-written typed wrappers in `frontend/src/lib/backend.ts`, and the DTOs in `pkg/types/spotify.go` are mirrored by hand in `frontend/src/types/spotify.ts`.
- **Library with Songs / Albums / Artists / Playlists tabs** — plus Search, Album, Artist, and Playlist pages with stack-style navigation.
- **Playlist management** — Edit details, delete, and add-tracks-to-playlist for owned playlists. "Add to playlist" with new-playlist creation from any track context menu.
- **Artist pages** — Monthly-listener counts (Pathfinder via the librespot client-token), top tracks, discography, and "Fans also like" related artists.
- **Command palette (Ctrl/⌘+K)** — Search across all your library and the Spotify catalog without leaving your current view.

## Screenshots & Demos

| | |
|---|---|
| **Main UI** | `docs/screenshot.png` — Library, sidebar, now-playing bar |
| **Synced lyrics** | `docs/lyrics-demo.gif` — Auto-scrolling lyrics overlay |

## Architecture

```
aria.fm/
├── app/                # Go surface exposed to the UI
│                       # (transport, library, playlists, lyrics, settings)
├── cmd/
│   └── aria-server/    # Headless HTTP/WS server (Iris v12) hosting app
├── internal/
│   ├── audio/          # oto/v3 player — post-decode gain, drain-on-pause
│   ├── auth/           # OAuth PKCE + OS keyring token persistence
│   ├── cache/          # Encrypted-chunk LRU cache
│   ├── imgproxy/       # Cover-art proxy with SSRF allowlist
│   ├── library/        # Liked Songs, saved albums, followed artists
│   ├── librespot/      # purego bridge to librespot-ffi (cdylib go:embed'd)
│   ├── localorigin/    # Same-origin guard for /api + /ws
│   ├── lyrics/         # color-lyrics fetch via spclient
│   ├── mpris/          # godbus MPRIS player (Linux)
│   ├── nowplaying/     # macOS Now Playing + media keys
│   ├── playback/       # Connect device gating + play/queue helpers
│   ├── radio/          # Autoplay station resolve + endless paging/dedup
│   ├── search/         # Web API search
│   ├── settings/       # JSON-persisted prefs (volume, cache cap, ...)
│   ├── store/          # SQLite metadata cache (warm library loads)
│   ├── updater/        # Minisign-verified self-updater (GitLab releases)
│   ├── webapi/         # Typed Spotify Web API client
│   ├── webui/          # go:embed of the built frontend
│   └── wshub/          # WebSocket fan-out hub
├── pkg/types/          # Wire-format DTOs (mirrored on the JS side)
├── frontend/           # React 19 + TS + Tailwind 4 + Vite 8 + Bun
│   └── src/
│       ├── App.tsx           # Nav stack + shell
│       ├── lib/nav.tsx       # Stack-based router (no URL bar to integrate)
│       ├── lib/rpc.ts        # POST /api/<Method> transport
│       ├── lib/wsEvents.ts   # /ws event subscription
│       ├── lib/backend.ts    # Typed wrappers over rpc
│       ├── pages/            # Library / Search / Album / Artist / Playlist / Station / Lyrics
│       ├── lib/menus/        # Per-entity context-menu builders
│       └── components/       # TrackRow, NowPlayingBar, ContextMenu, Sidebar, ...
└── electron/           # Electron shell — spawns aria-server, BrowserWindow,
                        # window-control IPC, electron-builder packaging
```

### Why a Rust FFI shim?

aria.fm runs librespot in-process so transport commands can skip the Web API entirely. The Go layer holds the Spirc command channel; the Rust crate underneath owns audio decoding and the Spotify session.

```
             ┌──────────────────────────────────────────────┐
 Electron   ─┤  React UI (Chromium renderer)                │
  shell       └──────────────────────────────────────────────┘
                               │  POST /api/<Method>  +  /ws events
             ┌──────────────────────────────────────────────┐
  Go core   ─┤  Iris HTTP/WS server  ──▶  app               │
 aria-server  │  Spirc command channel  ◀── FFI ──▶  Web API │
             └──────────────────────────────────────────────┘
                               │                       │
             ┌─────────────────────────────────┐  ┌────────┐
             │  librespot 0.8 (Rust, in-proc)  │  │  HTTPS │
             └─────────────────────────────────┘  └────────┘
```

The Electron `main` process spawns `aria-server` as a sidecar, waits for `/health`, then loads the server-hosted UI in a `BrowserWindow`. On Linux this moved the webview off WebKitGTK (capped at ~60fps on the test panel) onto Chromium, which hits the display's full refresh rate.

A held-open stdin pipe acts as a watchdog — when the Electron shell dies, the pipe closes and the Go server exits. An orphan-reclaim mechanism on the next launch kills any stale `aria-server` still bound to port 34115.

The active-device gate decides which path a given action takes — local Spirc when aria.fm owns playback, Web API when a phone or another desktop client does.

## Stack

| Layer        | Tech                                                                  |
|--------------|-----------------------------------------------------------------------|
| Audio        | librespot 0.8, oto/v3, purego (cgo-free FFI)                         |
| Core         | Go 1.26, Iris v12 HTTP/WS server (`cmd/aria-server`)                 |
| Shell        | Electron 42, electron-builder 26                                      |
| Frontend     | React 19, TypeScript 7, Tailwind 4, Vite 8, Bun                      |
| System bus   | godbus/dbus/v5 (MPRIS — Linux), purego/objc (macOS Now Playing)      |
| SQLite       | modernc.org/sqlite (pure-Go, no cgo)                                  |
| Secrets      | zalando/go-keyring (OS keyring — macOS Keychain, Linux secret-service, Windows Credential Manager) |
| Build        | `task dev` for dev, `task build` for release; frontend is `go:embed`'d into the sidecar |

## Install

A **Premium Spotify account** is required (librespot's playback path needs it). A Spotify Free account will be blocked after sign-in with a clear message.

### Arch Linux (AUR)

The AUR package handles updates through pacman (the in-app updater stays out of the way on managed installs).

**If you already have an AUR helper:**

```bash
yay -S aria-fm-bin
# or
paru -S aria-fm-bin
```

**If you don't have yay or paru installed:**

First install an AUR helper:

```bash
# Install yay:
sudo pacman -S --needed git base-devel
git clone https://aur.archlinux.org/yay.git
cd yay
makepkg -si
cd .. && rm -rf yay

# Then install aria.fm:
yay -S aria-fm-bin
```

Or install manually:

```bash
git clone https://aur.archlinux.org/aria-fm-bin.git
cd aria-fm-bin
makepkg -si
cd .. && rm -rf aria-fm-bin
```

After install, launch from your application menu or run `aria-fm` in a terminal.

### Other Linux (AppImage / tarball)

Grab the latest build from the [releases page](https://gitlab.com/cmdly/aria.fm/-/releases). Two formats available:

**AppImage** (self-contained, recommended):

```bash
chmod +x aria.fm-*.AppImage
./aria.fm-*.AppImage
```

AppImages are portable — keep them anywhere, move them between machines. To integrate into your launcher, use [AppImageLauncher](https://github.com/TheAssassin/AppImageLauncher).

**Tarball** (the Electron app dir with the `aria-server` sidecar bundled under `resources/`):

```bash
tar xzf aria-fm-*-linux-x86_64.tar.gz
cd aria-fm-*-linux-x86_64
./aria-shell
```

The in-app updater handles subsequent releases for both formats (AppImage self-update is deferred — update manually by replacing the AppImage).

### Windows (installer)

Download `aria-fm-setup-v<version>.exe` from the [releases page](https://gitlab.com/cmdly/aria.fm/-/releases) and run it. This is an assisted per-machine NSIS installer — you can choose the install directory. The installer is unsigned, so SmartScreen shows an unknown-publisher warning on first run:

1. Click **"More info"**
2. Click **"Run anyway"**
3. Follow the installer prompts

After install, launch from the Start Menu. The in-app self-updater handles subsequent releases by downloading the new installer and launching it (UAC-elevated, reinstalls in place).

### macOS (DMG)

Download a `.dmg` from the [releases page](https://gitlab.com/cmdly/aria.fm/-/releases):

- **`mac-universal`** — runs natively on both Apple Silicon and Intel
- **`mac-arm64`** — smaller download, Apple Silicon only

Mount the DMG and drag aria.fm to Applications.

The app is unsigned, so macOS will block it on first launch:

**Sequoia (15.x):** System Settings → Privacy & Security → scroll down to the "Security" section → click "Open Anyway" next to aria.fm → click "Open" in the confirmation dialog.

**Older macOS:** Right-click aria.fm in Finder → click Open → click "Open" in the dialog. This only needs to be done once.

## Quick Start (Development)

### Prerequisites (macOS)

```bash
# Install Homebrew (if you don't have it):
/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"

# Install Go 1.26+:
brew install go

# Install Node.js 20+ (for the Electron shell):
brew install node

# Install Bun (JavaScript runtime + package manager):
curl -fsSL https://bun.sh/install | bash

# Install Task (task runner — like Make but better):
brew install go-task

# Verify everything installed:
go version    # need go1.26+
node --version  # need v20+
bun --version
task --version
```

> **Apple Silicon (M1/M2/M3/M4):** everything above runs natively (arm64). No Rosetta needed.

**Other platforms:**

- **Linux:** install Go, Bun, Node.js, Task via your package manager, plus `libpulse-dev` (Debian) / `pulseaudio-libs-devel` (Fedora) / `pulseaudio` (Arch).
- **Windows:** install Go, Node.js, Bun, and Task from their respective installers. Then install the C toolchain: `winget install Microsoft.VisualStudio.2022.BuildTools --force` (or install Visual Studio with "Desktop development with C++").

### One-command dev

```bash
task dev
```

This runs: `frontend:build` → `librespot:stage` → `go build` → `electron npm start`. The Go server starts on `127.0.0.1:34115` and the Electron window opens once `/health` responds.

First run takes a while (downloading dependencies); subsequent runs are fast.

### Step-by-step dev

```bash
# 1. Clone the repo (if you haven't already)
git clone git@gitlab.com:cmdly/aria.fm.git
cd aria.fm

# 2. Fetch the prebuilt Rust FFI cdylib for macOS
# (arm64 on Apple Silicon, x86_64 on Intel)
scripts/fetch-librespot-ffi.sh darwin $(uname -m)

# 3. Install and build the frontend
cd frontend && bun install && bun run build && cd ..

# 4. Build the Go server
go build -o build/bin/aria-server ./cmd/aria-server

# 5. Launch the Electron shell (it spawns the sidecar)
cd electron && npm install && npm start
```

**Hot-reload during frontend work:** In dev mode (`aria-server` built without `-tags production`), the Go server serves `frontend/dist` from disk. Rebuild the frontend (`cd frontend && bun run build`) and refresh the Electron window (Cmd+R) to pick up changes — no Go recompile needed.

**Running without Electron:** Start the server directly and open `http://127.0.0.1:34115` in a browser:

```bash
go build -o build/bin/aria-server ./cmd/aria-server
./build/bin/aria-server
```

Then open Chrome/Safari to `http://127.0.0.1:34115`. The UI works in any browser, but window controls (minimize/maximize/close) and media keys won't be available — those come from the Electron shell.

## Build for Distribution

```bash
# Build the production sidecar (assets + cdylib embedded):
scripts/fetch-librespot-ffi.sh
cd frontend && bun install && bun run build && cd ..
task linux:build        # or darwin:build, windows:build

# Package into platform installer:
cd electron && npm run dist[:linux|mac|win]
```

A `-tags production` build `go:embed`s the frontend into the binary, producing a single self-contained sidecar. The librespot cdylib is likewise embedded and extracted to the cache directory + dlopen'd at launch (an optional dev-tree copy is preferred when present, for local FFI iteration).

The cdylib lives in its own repo — [gitlab.com/cmdly/librespot-ffi](https://gitlab.com/cmdly/librespot-ffi) — which builds it once per release and publishes `liblibrespot_ffi.so`, `librespot_ffi.dll`, and `.dylib` variants. aria.fm fetches the version pinned in `librespot-ffi.version` rather than recompiling the Rust crate in every build. To iterate on the FFI locally, point the fetch at a local build:

```bash
LIBRESPOT_FFI_LIB=/path/to/artifact scripts/fetch-librespot-ffi.sh [linux|darwin|windows]
```

## Troubleshooting

| Symptom | Likely cause | Fix |
|---------|-------------|-----|
| "Background service could not be started" | Port 34115 is in use (stale sidecar from a previous crash) | Kill the process on port 34115: `lsof -ti:34115 \| xargs kill -9`. On macOS: `kill -9 $(lsof -ti:34115)`. On Windows: `netstat -ano \| findstr :34115` then `taskkill /F /PID <pid>`. |
| App window opens but shows a blank white screen | Frontend hasn't built yet, or sidecar isn't serving | Check terminal output. Run `cd frontend && bun run build` if in dev mode. Check `http://127.0.0.1:34115/health` in a browser returns `{"ok":true}`. |
| "librespot failed to initialize" / play/pause does nothing | Missing or incompatible cdylib | Run `scripts/fetch-librespot-ffi.sh` to fetch the correct build for your platform. On macOS use `TARGET=darwin`. |
| No audio output / "audio device unavailable" | PulseAudio/WASAPI/CoreAudio issue | On Linux: `pactl info` to check PulseAudio is running. Restart: `pulseaudio -k && pulseaudio --start`. |
| Sign-in opens a browser tab that goes nowhere | Port 8888 is in use (the OAuth callback server) | Check `http://127.0.0.1:8888/callback` isn't conflicting. Kill the process: `lsof -ti:8888 \| xargs kill`. |
| App says "Premium required" but I have Premium | Account check failed on startup | Use Preferences → Account → "Reconnect" to re-trigger the check. |
| "This account is not registered" | Spotify Free account | aria.fm requires a Premium subscription for librespot playback. |
| Mac DMG says "aria.fm is damaged and can't be opened" | Gatekeeper (unsigned app) | System Settings → Privacy & Security → "Open Anyway". See [macOS install](#macos-dmg). |
| Can't build: `go:embed` fails because file not found | cdylib not fetched into embed directory | Run `scripts/fetch-librespot-ffi.sh [linux\|darwin\|windows]`. |
| Windows: SmartScreen blocks the installer | Unsigned binary | Click "More info" → "Run anyway". See [Windows install](#windows-installer). |
| Playback stutters / skips | Network latency or audio buffer underrun | Try a wired connection. Check Preferences → Cache → audio cache size. Reduce the "Audio cache limit" if set very high or low. |
| Liked Songs shows no tracks after sign-in | Library fetch started before the session was ready | Use the menu or Preferences → Account → "Reconnect". The next session connect retriggers the library load. |

## Privacy

This program does not collect, store, or transmit any personal information from users of aria.fm, and sends no telemetry to the project. Spotify authentication tokens are stored locally on the user's own machine (OS keyring). Full policy at [aria.fm/privacy](https://aria.fm/privacy.html).

Release binaries carry no OS-level code signature (no Authenticode/notarization), so always verify downloads come from the [releases page](https://gitlab.com/cmdly/aria.fm/-/releases). In-app self-updates are verified before launch against a [minisign](https://jedisct1.github.io/minisign/) key embedded in the app; the signing key is held offline by the maintainer and never enters CI.

## Changelog

See [CHANGELOG.md](CHANGELOG.md) for the full release history since v0.1.0. Notable milestones:

| Version | Highlights |
|---------|-----------|
| **v0.6.4** | Radio stations, macOS Now Playing + media keys |
| **v0.5.7** | macOS beta (Intel + arm64), universal DMGs |
| **v0.5.2** | Windows support (NSIS installer, WASAPI) |
| **v0.4.0** | Wails removal, Electron 42, React 19, Vite 8 |
| **v0.3.0** | Wails → Electron/Chromium shell (>60fps, AppImage) |
| **v0.1.0** | Initial release |

## License

MIT — see [LICENSE](LICENSE).
