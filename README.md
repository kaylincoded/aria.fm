<h1 align="center">aria.fm</h1>

<p align="center">
  <b>A native Spotify desktop client.</b> A Go core (HTTP/WebSocket server + librespot) behind an Electron (Chromium) shell. Transport commands skip the Web API, so play/pause/seek round-trip in the tens of milliseconds.
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white" />
  <img src="https://img.shields.io/badge/Electron-42-47848f?style=flat-square&logo=electron&logoColor=white" />
  <img src="https://img.shields.io/badge/librespot-0.8-1db954?style=flat-square&logo=spotify&logoColor=white" />
  <img src="https://img.shields.io/badge/React-19-61dafb?style=flat-square&logo=react&logoColor=white" />
  <img src="https://img.shields.io/badge/License-MIT-7c8da0?style=flat-square" />
</p>

<div align="center">
  <img src="docs/screenshot.png" alt="aria.fm screenshot" width="700" />
</div>

<div align="center">
  <img src="docs/lyrics-demo.gif" alt="Lyrics overlay auto-scrolling in time with playback" width="700" />
</div>

---

## Highlights

- **FFI-first transport.** Pause, play, seek, next, previous, and volume go straight to librespot's Spirc command channel through a Rust FFI shim. The Spotify Web API is a fallback for when aria.fm isn't the active Connect device.
- **Instant volume.** Local oto gain is applied *post-buffer*, so a slider drag is audible inside one frame. The Spotify-cloud volume stays pinned at 100% and only the local attenuation moves. librespot's SoftMixer normally leaves ~500ms of pre-buffered PCM playing at the old level; aria.fm skips that.
- **Synced lyrics.** Pulled from Spotify's `color-lyrics` spclient endpoint (the same source the official client uses) through librespot's client-token, then auto-scrolled in time with playback.
- **Right-click context menus.** Track rows get a full menu: Save / Remove from Liked Songs with a live ✓ checkmark, Add to queue, Start radio, Go to radio, Go to artist (with a submenu when there are multiple), Go to album, Copy link to song. Album, artist, and playlist menus carry the same surface for follow toggles and share.
- **Radio stations.** Start radio on any track, album, artist, or playlist and it plays an endless mix, refilling the queue as it drains. A station's tracks are generated on demand rather than kept as a playlist, so they come from the same autoplay engine the official client uses, reached through a thin `lrs_get_autoplay_context` call into librespot. Go to radio opens the station as a browsable page seeded with the entity's artwork; while one plays, a RADIO badge on the now-playing bar links back to the live queue with the current track highlighted. A track with no station of its own falls back to its primary artist's radio.
- **Like from anywhere.** A heart toggle on the now-playing bar and on every track row — shown on hover, or always lit when the song is already saved. The heart, the right-click menu, and the rows all read one reactive `librarySet` cache, so a toggle in one place updates the rest at once. Saved-state fills in behind the scenes, and 50 hearts on a page batch into a single `/v1/me/tracks/contains` call instead of 50. The Library page also has a Shuffle button that starts Liked Songs on a random track.
- **Now-playing links through.** Click the track title in the now-playing bar and it opens the album, scrolled to the track you're hearing — the way the title behaves in Spotify and Apple Music.
- **Offline cache.** librespot's encrypted-audio chunk cache, with a configurable LRU cap exposed in Preferences and a size readout in the sidebar.
- **Linux system integration.** An MPRIS service so media keys, the lockscreen, and the GNOME/KDE volume sliders all route into the same FFI transport path the in-app controls use.
- **Session resilience.** Auto-reconnect with backoff when the session drops, a connection banner that shows the next retry, and resume of cached audio after restart. Spotify Web API calls retry once on 5xx and 429 before the error reaches the user, and every request writes a `webapi: METHOD path → status (duration)` line to the dev terminal so you can see what actually happened. Token refreshes retry transient token-endpoint failures rather than surfacing a startup error, and a genuinely revoked refresh token drops you to a clean re-auth instead of looping the reconnect. A library fetch that loses the cold-start race retries on session connect instead of stranding on an empty list.
- **Typed HTTP/WS boundary.** The Go core runs a local [Iris](https://www.iris-go.com/) server: every exported `App` method is reachable at `POST /api/<Method>` (positional JSON args), and events stream over a `/ws` WebSocket. The frontend calls through hand-written typed wrappers in `frontend/src/lib/backend.ts`, and the DTOs in `pkg/types/spotify.go` are mirrored by hand in `frontend/src/types/spotify.ts`. The server-side dispatch is reflective (one registrar wires all methods), but the surface the UI touches stays fully typed on both ends.
- **10-band equalizer.** An RBJ peaking-biquad cascade on the local s16le write path, under Settings ▸ Playback with nine presets. Local-only like the volume slider — it shapes what this machine outputs and never touches the stream Spotify sees — and presets are trimmed for headroom so a boosted curve can't clip at any volume.
- **Fits any window.** The sidebar has three states — labeled, a 56px icon rail, and off-canvas behind a menu button below 520px — and collapsing is a preference, not a consequence of the window. The player bar is a single row (seek is a hairline along its top edge); narrow widths move shuffle / repeat / lyrics / queue / volume into a `⋯` sheet rather than dropping them, and search rides the top bar whenever the sidebar is hidden.
- **Sidecar supervision.** The Electron shell owns `aria-server`: it reclaims an orphan still holding port 34115 after an unclean exit, restarts the sidecar within about a second if it dies — while the renderer keeps its scroll position, tab and filter — and captures the sidecar's stdout/stderr so a crash is diagnosable instead of silent.
- **License-clean.** MIT throughout, including the librespot crate. The codebase deliberately avoids any GPL-adjacent Spotify clients as influence sources.

## Architecture

```
aria.fm/
├── app/                # App core — the Go surface exposed to the UI
│                       # (transport, library, playlists, lyrics, settings)
├── cmd/
│   ├── aria-server/    # Headless entry: Iris HTTP/WS server hosting `app`
│   └── *-smoke, *-probe  # Manual diagnostics (audio, auth, FFI, Web API, radio)
├── internal/
│   ├── audio/          # oto/v3 player — post-decode gain, drain-on-pause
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
│   ├── settings/       # JSON-persisted prefs (volume, cache cap, …)
│   ├── store/          # SQLite metadata cache (warm library loads)
│   ├── updater/        # minisign-verified self-updater (GitLab releases)
│   ├── webapi/         # Typed Spotify Web API client
│   ├── webui/          # go:embed of the built frontend (production builds)
│   ├── whatsnew/       # "What's New" bullets from docs/releases front-matter
│   └── wshub/          # WebSocket fan-out hub — pushes events to the UI
├── pkg/types/          # Wire-format DTOs (mirrored on the JS side)
├── frontend/           # React 19 + TS + Tailwind 4 + Vite 8 + Bun
│   └── src/
│       ├── App.tsx           Nav stack + shell
│       ├── lib/nav.tsx       Hand-rolled router (no URL bar to integrate)
│       ├── lib/rpc.ts        POST /api/<Method> transport
│       ├── lib/wsEvents.ts   /ws event subscription (Wails-Events-shaped)
│       ├── lib/backend.ts    Typed wrappers over rpc
│       ├── pages/            Library / Search / Album / Artist / Playlist / Station / Lyrics
│       ├── lib/menus/        Per-entity context-menu builders
│       └── components/       TrackRow, NowPlayingBar, QueuePanel, CommandPalette,
│                             PreferencesModal, WhatsNew, ContextMenu, Sidebar, …
├── electron/           # Electron shell — spawns + supervises aria-server,
│                       # BrowserWindow, window-control IPC, electron-builder
├── packaging/          # AUR PKGBUILD · RPM spec (COPR) · Flatpak manifest
├── docs/releases/      # Per-tag release notes; front-matter feeds What's New
└── Taskfile.yml        # `task dev | build | test | lint` (go-task)
```

### Why a Rust FFI shim?

aria.fm runs librespot in-process so transport commands can skip the Web API entirely. The Go layer holds the Spirc command channel; the Rust crate underneath owns audio decoding and the Spotify session.

```
            ┌──────────────────────────────────────────────┐
 Electron  ─┤  React UI (Chromium renderer)                │
  shell     └──────────────────────────────────────────────┘
                              │  POST /api/<Method>  +  /ws events
            ┌──────────────────────────────────────────────┐
  Go core  ─┤  Iris HTTP/WS server  ──▶  app               │
 aria-server│  Spirc command channel  ◀── FFI ──▶  Web API │
            └──────────────────────────────────────────────┘
                              │                       │
            ┌─────────────────────────────────┐  ┌────────┐
            │  librespot 0.8 (Rust, in-proc)  │  │  HTTPS │
            └─────────────────────────────────┘  └────────┘
```

The Electron `main` process spawns `aria-server` as a sidecar, waits for
`/health`, then loads the server-hosted UI in a `BrowserWindow`. On Linux this
moved the webview off WebKitGTK (capped at ~60fps on the test panel) onto
Chromium, which hits the display's full refresh rate. Windows already used a
Chromium WebView and macOS WKWebView is fine; the single Electron shell now
covers all three.

The active-device gate (`app.localActive`) decides which path a given action takes — local Spirc when aria.fm owns playback, Web API when a phone or another desktop client does.

## Stack

| Layer        | Tech                                                              |
|--------------|-------------------------------------------------------------------|
| Audio        | librespot 0.8, oto/v3, purego (cgo-free FFI)                      |
| Core         | Go 1.26, Iris HTTP/WS server (`cmd/aria-server`)                  |
| Shell        | Electron (Chromium), electron-builder                             |
| Frontend     | React 19, TypeScript (tsgo / TS 7), Tailwind 4, Vite 8, Bun; react-virtuoso, cmdk, ogl |
| System bus   | godbus/dbus/v5 (MPRIS — Linux)                                    |
| Build        | [go-task](https://taskfile.dev) — `task dev` for dev, `task build` for a production sidecar, `scripts/package-electron.sh` for release; the frontend is `go:embed`'d into the sidecar and the librespot-ffi cdylib is fetched prebuilt from [its own repo](https://gitlab.com/cmdly/librespot-ffi) |

## Install

A Premium Spotify account is required (librespot's playback path needs it).

**Arch Linux** — install from the AUR; pacman handles updates (the
in-app updater stays out of the way on managed installs):

```bash
yay -S aria-fm-bin      # or paru -S aria-fm-bin
```

**Fedora** — a [COPR](https://copr.fedorainfracloud.org/coprs/cmdly/aria-fm)
repacks the same release tarball (Fedora 43 / 44 / rawhide, x86_64 + aarch64);
dnf handles updates:

```bash
dnf copr enable cmdly/aria-fm
dnf install aria-fm
```

**Other Linux** — grab the latest build from the
[releases page](https://gitlab.com/cmdly/aria.fm/-/releases): either the
self-contained `.AppImage` (self-updates in place), or the tarball (the
Electron app dir with the `aria-server` sidecar bundled under `resources/`).
Both ship for x86_64 and aarch64 (`aria.fm-<ver>-arm64.AppImage`,
`aria-fm-v<ver>-linux-aarch64.tar.gz`); each release also carries
version-less `latest` alias links. A Flatpak manifest
(`packaging/flatpak/fm.aria.Client.yml`) builds from the same tarball but is
not on Flathub yet.

```bash
# AppImage
chmod +x aria.fm-*.AppImage && ./aria.fm-*.AppImage

# or the tarball
tar xzf aria-fm-*-linux-x86_64.tar.gz
cd aria-fm-*-linux-x86_64 && ./aria-shell
```

**Windows** — download `aria-fm-setup-v<version>.exe` from the
[releases page](https://gitlab.com/cmdly/aria.fm/-/releases) and run it
(assisted installer, per-machine, choosable install directory). The installer
is unsigned, so SmartScreen shows an unknown-publisher warning on first run —
use "More info → Run anyway".

**macOS** — download a `.dmg` from the
[releases page](https://gitlab.com/cmdly/aria.fm/-/releases): the
`mac-universal` build runs native on both Apple Silicon and Intel, or grab
`mac-arm64` for a smaller Apple-Silicon-only download. Mount it and drag
aria.fm to Applications. Since 0.7.5 the dmg and the app inside it are signed
with a Developer ID certificate, notarized by Apple and stapled, so it opens
without a Gatekeeper warning and without a network round-trip on first
launch.

## Build

Premium Spotify account required (librespot's playback path needs it).

Tasks live in `Taskfile.yml` and need [go-task](https://taskfile.dev);
`docs/development-guide.md` has the longer version.

```bash
# One-time: frontend deps + Electron shell deps
task frontend:install                  # bun install (frontend/)
(cd electron && npm install)

# Dev — build the frontend, stage the pinned librespot-ffi cdylib, build a
# dev aria-server, then launch the Electron shell, which spawns aria-server
# as a sidecar and loads the server-hosted UI.
task dev

# Tests / lint
task test                              # stages the cdylib, then go test ./...
task lint                              # golangci-lint run ./...
task frontend:lint

# Production sidecar for the current OS (-tags production: frontend +
# cdylib embedded). linux:build / darwin:build / windows:build pick a target.
task build

# Release — production sidecar packaged into an Electron app via
# electron-builder → AppImage + tarball (linux), dmg (mac), NSIS (win).
scripts/package-electron.sh            # linux (default); also: mac | win

# Stage the cdylib on its own (pinned in librespot-ffi.version, fetched
# prebuilt from gitlab.com/cmdly/librespot-ffi) — needed before a bare
# `go build`; the dev/build/test tasks do it for you.
task librespot:stage                   # scripts/fetch-librespot-ffi.sh
```

A dev `go build` of `aria-server` serves `frontend/dist` from disk (rebuild
the frontend and restart to pick up changes). A `-tags production` build
instead `go:embed`s the frontend into the binary, so a release sidecar is a
single self-contained file; the librespot cdylib is likewise embedded and
extracted to the cache dir + dlopen'd at launch. The loader takes only that
embedded copy or an explicit `ARIA_LIBRESPOT_FFI=/path/to/lib` override — it
never walks the filesystem for a sibling dev build (since 0.5.6).

The cdylib itself lives in its own repo,
[gitlab.com/cmdly/librespot-ffi](https://gitlab.com/cmdly/librespot-ffi),
which builds it once per release and publishes the linux `.so` (x86_64 +
aarch64), the darwin `.dylib` (arm64 + x86_64) and the windows `.dll`; aria.fm fetches the version pinned in
`librespot-ffi.version` rather than recompiling the Rust crate in every
build/pipeline. To iterate on the FFI locally, point the fetch at a local
build: `LIBRESPOT_FFI_LIB=/path/to/artifact scripts/fetch-librespot-ffi.sh
[linux|windows]`.

Because `go:embed` resolves at compile time, a linux `go build` needs
`internal/librespot/embedded/librespot_ffi.so` in place first — the
Taskfile build and test tasks fetch it automatically; for a bare
`go build`, run `scripts/fetch-librespot-ffi.sh` once. A self-contained
binary is also what makes the GitLab-releases self-updater
straightforward: one file to replace, and the new binary carries its own
cdylib instead of overwriting a `.so` that's already mapped into the
running process.

## Status

**v0.7.5 — current release (Linux + Windows + macOS).** Install from
the AUR (`aria-fm-bin`), a Flatpak or RPM (see `packaging/`), the AppImage,
the release tarball, the Windows installer, or a signed and notarized mac dmg
(universal or arm64); Linux ships x86_64 and aarch64 builds. See
[Install](#install). 0.7.5 takes macOS out of beta — Developer ID signed,
notarized by Apple, and updating itself in place like every other platform.
Packaging is electron-builder (AppImage + AUR tarball on Linux, NSIS on
Windows, dmg on macOS), with Flatpak and RPM manifests under `packaging/`.

<details>
<summary><b>How it got here</b> — the platform milestones, 0.3.0 onward</summary>

Since 0.3.0 the app runs on an Electron/Chromium shell —
moved off WebKitGTK (capped at ~60fps on the test panel) — driving the same
UI over a local Go HTTP/WS server and hitting the display's full refresh
rate. 0.5.2 brought Windows: the librespot cdylib loads through a hardened
`LoadLibraryEx` path, audio runs on WASAPI via oto, and credentials land in
Windows Credential Manager. macOS graduated to a shipped build in 0.5.7 and
to universal (Apple Silicon + Intel) dmgs in 0.6.0. 0.6.4 adds radio
stations, 0.6.5 adds Flatpak and RPM packaging plus Linux aarch64
builds, 0.6.7 adds a 10-band equalizer, 0.7.0 reworks the interface
to fit any window size — a collapsible sidebar, a slimmer player bar, and
detail pages that stop assuming a desktop — 0.7.1 makes artist and
album pages settle in rather than snap, and stops paying for a full-window
blur on every scroll frame, 0.7.2 brings sign-in into the same design as
everything behind it, 0.7.3 adds display scaling, an autoplay
switch, and a queue that works before you press play, 0.7.4 fixes what
0.7.3 broke and stops the updater claiming you're current when it cannot
update you at all.

</details>

The feature baseline:

- Library with Songs / Albums / Artists / Playlists tabs, plus Search, Album, Artist, and Playlist pages with stack-style navigation
- Command palette (Ctrl/⌘+K) — search-and-act from any view: play a track in place, jump to an album/artist, or fire app commands (navigate, play/pause, shuffle, preferences) without leaving the screen
- Pause / Resume / Seek / Next / Previous / Shuffle / Repeat / Volume — FFI-first
- Right-click context menus across every surface (tracks, album / artist / playlist heroes + tiles, now-playing): Save / Follow toggles, Add to queue, Add to playlist (+ new playlist), Go to artist · album, Copy link
- Playlist edit details / delete / add-to-playlist for owned playlists
- Radio: Start radio / Go to radio on any track, album, artist, or playlist — endless autoplay stations with a live-queue browse page and a now-playing RADIO badge that links to it
- Like toggle on the now-playing bar and track rows; Shuffle button on the Library page
- Now-playing track title links into its album and scrolls to the track
- Synced lyrics overlay with auto-scroll
- Artist pages show monthly-listener counts (Pathfinder via the librespot client-token)
- Linux MPRIS integration (media keys, lockscreen, KDE/GNOME volume); macOS Now Playing widget + media keys (MPNowPlayingInfoCenter / MPRemoteCommandCenter)
- Offline cache with configurable cap, plus a capped cover-art cache that trims oldest-first; Preferences reports and clears audio, cover art and the metadata database together, with a breakdown of where the space went; Preferences with Account + About (Windows self-updates by fetching and launching the release installer; package-manager installs update through pacman / dnf; AppImage installs swap the `$APPIMAGE` file in place — since 0.6.7; macOS swaps the whole .app bundle from a published zip and restarts into it — since 0.7.5)
- 10-band equalizer under Settings ▸ Playback with nine presets — local-only, and headroom-trimmed so boosted curves can't clip
- Queue panel; a What's New summary shown once after each update and always reachable from Settings
- Responsive shell: the sidebar collapses to an icon rail or slides off-canvas below 520px, search moves to the top bar at those widths, and the narrow player keeps every control behind a `⋯` sheet; sign-out asks first
- Session bring-up + auto-reconnect, with silent retry on transient Spotify 5xx; the Electron shell supervises the sidecar — restarts it if it dies, keeps the renderer's scroll / tab / filter state across the restart, and captures its logs

<details>
<summary><b>Release history</b> — every version since v0.1.0, newest first</summary>

<details>
<summary><b>0.7.5</b> — macOS stops being the platform with caveats</summary>

macOS stops being the platform with caveats. Every mac build before this one was ad-hoc signed — no Developer ID, no team identifier — which is why macOS refused to open it; the dmgs and the app inside them are now signed, notarized by Apple and stapled, so the first launch works offline. macOS also had no in-place update at all: a dmg is read-only, so there was nothing to apply, and the app honestly said it couldn't update itself. Releases now publish a zip of the .app alongside the dmg, and an update swaps the whole bundle and restarts into it — verified twice, because a correctly signed archive of a wrongly signed app passes the archive check and fails the unpacked one. A release candidate compared as newer than the release it precedes with its pre-release part discarded, so tagging `0.7.5-rc1` would have offered it to every install; candidates now only reach people already running one. The Content-Security-Policy that shipped report-only in 0.7.4 reported nothing across seventeen surfaces and now blocks, and the shell requires the process answering on its local port to prove it is the sidecar aria.fm started before anything is rendered. Cover art accumulated with nothing to trim it — 634 MB after two months, 40 MB of it filesystem overhead from a sidecar file stored next to every image — so the sidecar is gone and the cache is capped and trimmed oldest-first; Preferences was counting only cached audio, so both the size it showed and the "Clear cache" it ran left most of the cache behind. Library reads issued one database write per row before the read could return, serially: a warm fifty-track read went from 431µs to 128µs. Also: Spotify's `Retry-After` is honored instead of retried through, and a keychain that can't be unlocked means signed out rather than a refusal to start

</details>

<details>
<summary><b>0.7.4</b> — the fixes 0.7.3 needed, and the machinery to notice next time</summary>

the fixes 0.7.3 needed, and the machinery to notice next time. Add to queue had been silently dead since 0.7.3: the queue work removed the method the button calls and left the caller in place, and routes here are generated by reflection over the app's exported methods, so deleting one deletes an HTTP endpoint with no compile error on either side of the wire. A blank access token with an unexpired-looking expiry passed the freshness check and sent a run of bearer-less requests that reads as being signed out — the fix had existed since July on a branch that never merged. The player bar was missing until something changed, because playback state is only broadcast on a difference and opening the app between two of them told the front end nothing. MPRIS volume snapped back after two seconds, which was the poll interval: the write always worked, and the publish was echoing Spotify's cloud-side volume, which the session pins to maximum. A connection wobble emptied the library and lost your scroll, because the explanation replaced the view rather than covering it. And the updater told every Mac it was up to date while newer releases sat published — it matched Go's name for the platform against names the release has never used, and no-match and nothing-newer were the same answer. Underneath: a Content-Security-Policy in report-only, which found and fixed one real violation; a front end that has tests for the first time; a pipeline that fails on a front-end call to a method that does not exist, a WebSocket message nobody sends, coverage falling, or a test committed skipped; a reconnect schedule proven end to end rather than assumed; and releases that sign every published file from a list read off the registry, carrying a signed manifest of what each artifact is

</details>

<details>
<summary><b>0.7.3</b> — display scaling and a queue that works before you press play</summary>

the whole app scales: Ctrl/⌘ with `+`, `−` and `0`, or a Display scale row in Preferences with a Reset that shows only off-default (Electron nulls the application menu on Linux/Windows, which is where Chromium's zoom accelerators come from, so they had been dead in the shell); real shell zoom rather than a CSS transform, so vh-sized surfaces keep meaning the window, and per machine rather than per account. Queuing a track with nothing playing used to lose it — Spotify's queue belongs to an active session, so the add is answered 200 and dropped — aria.fm parks those adds itself and hands them over in order once a session exists; queue rows are playable and start the queue from that point; the player bar stops disappearing when nothing is loaded, becoming a 40px status strip that grows into the full player as one surface rather than swapping for it, with a queue count on the button in both. Play after the queue ran out did nothing (librespot stops with nothing loaded while the cloud still names a track) and the finished queue came back in full on the way out; the sidebar's Library row stops wearing the selected fill on album and artist pages, and controls answer a press; autoplay is a setting now (Preferences ▸ Playback, backed by a new `lrs_set_autoplay` in librespot-ffi 0.1.6) so an album can end where it ends, and pressing Next off the end lands where letting the last track play out lands — with the tracks Spotify had already queued, in that order; a finished list stops coming back (skip recovery replaying the last track, resume restarting the cloud's cursor reset, the cloud reporting a finished track as playing for a poll or two, and the panel serving the list you just heard); playing a queue row keeps the album it came from, so the last visible row of a 199-track album no longer plays one song and stops; and Ctrl+A stops selecting the whole interface when the command palette is left blurred by a workspace switch

</details>

<details>
<summary><b>0.7.2</b> — sign-in, designed like the rest of the app</summary>

sign-in is designed like the rest of the app: a full-surface stage with the wordmark on the sidebar's own band geometry, so the sidebar unfolds beneath a mark that hasn't moved; the headline as the subject rather than an icon over a centered column; the app monogram as cropped ground, tracked tighter than the icon because optical spacing doesn't scale. It replaces an `EmptyState` — the "no search results" component — inside a live shell whose sidebar was drawn but unusable, and names the Premium requirement before a login, a captcha and an emailed code discover it; lyrics gets a close button and answers Escape, where the only exit had been a player-bar toggle that doesn't announce it's on; Preferences rail tabs fill the rail instead of centering at their own widths, which left every tab icon on a different axis

</details>

<details>
<summary><b>0.7.1</b> — artist and album pages settle in</summary>

artist and album pages settle in rather than snap: sections rise top-down, cover art fades in, and the hero dissolves from one artist to the next instead of cutting; the frosted track panel no longer costs a full-window Gaussian on every frame (the blur is a cached 320px rendition served by the image proxy); jumping to a track no longer leaves every page — artist and Library included — wedged scrolled at the top until a restart; monthly listeners are served stale-while-revalidate so genres show with the artist's name and the count joins when it lands; the card cross-fade stops flashing dark at its midpoint, and the backdrop stops stepping brighter after a dissolve; "Fans also like" no longer renders first and gets shoved down as the network sections land; the command palette stops logging an accessibility error on every open; `cmd/frost-probe` writes the proxy's frost rendition for a local file

</details>

<details>
<summary><b>0.7.0</b> — an interface that fits any window</summary>

the interface fits any window size: a three-state sidebar (labeled / 56px icon rail / off-canvas below a new `xs` 520px breakpoint, with collapse as a persisted preference), a single-row player bar with the seek hairline on its top edge, top-bar search on phone widths, a `⋯` sheet that relocates rather than removes controls in the narrow player, tighter rows and detail pages that stop assuming a desktop; right-click context menus on command-palette rows; toasts about things that happened while you were away wait until you're back; sign-out confirms first; a sidecar restart keeps scroll position / tab / filter instead of reloading; equalizer presets are headroom-trimmed so they can't clip; player 404s during a dealer reconnect retry instead of reporting "doesn't seem to exist on Spotify"; backend errors carry a structured status; hero text stays legible over light cover art; `scripts/netcut.sh` simulates a Spotify outage for testing

</details>

<details>
<summary><b>0.6.7</b> — the 10-band equalizer</summary>

10-band parametric equalizer (RBJ peaking-biquad cascade on the local s16le write path, nine presets, Settings ▸ Playback); the Electron shell restarts a dead `aria-server` in about a second instead of leaving a window where every call fails with "Failed to fetch", and captures the sidecar's stdout/stderr so crashes are diagnosable; the sidecar's stdin watchdog no longer exits on a transient pipe error; AppImage self-update works (`pickAsset` never matched the GOARCH-named AppImage assets); `scripts/publish-copr.sh` makes COPR publishing one command; the darwin cdylib fetch no longer dies on a SIGPIPE'd `head`

</details>

<details>
<summary><b>0.6.6</b> — stable radio pages, and What's New</summary>

radio pages are cached and stable (`GetStation` resolves a 100-track snapshot once per seed and serves it from memory, so revisiting is a map hit and the playing track stays highlighted where it sits); a What's New modal on first launch after an update, fed by YAML front-matter in `docs/releases/<tag>.md` embedded at build time; librespot session reconnects after Spotify stopped accepting third-party OAuth tokens on login5 (the AP-bound credential is re-exchanged); AUR builds for aarch64 and a Fedora COPR (`cmdly/aria-fm`) with a dual-arch SRPM

</details>

<details>
<summary><b>0.6.5</b> — Flatpak, RPM, and Linux aarch64</summary>

Flatpak and RPM packaging plus Linux aarch64 releases. The flatpak (`fm.aria.Client`) runs Chromium's sandbox through zypak rather than a setuid `chrome-sandbox`, and needs `--talk-name=org.freedesktop.secrets` (keyring), `--share=network` (the OAuth callback binds `127.0.0.1:8888` while the browser opens on the host) and `--socket=pulseaudio` (the sidecar speaks ALSA and resolves through the runtime's pulse plugin). The RPM repacks the release tarball for COPR, with stripping disabled — stripped Electron binaries do not start — and rpm's ELF scanner excluded from `/opt/aria.fm` so the bundled `libEGL`/`libffmpeg`/`libvulkan` are neither advertised as system libraries nor demanded as dependencies. `build:linux-arm64` cross-builds the aarch64 tarball and AppImage on the x86 runner, since the cgo-free sidecar needs only `GOOS`/`GOARCH`. Also fixes a startup failure on any session without an OS keyring (minimal WM, container, or a flatpak without the secrets permission), where a non-"not found" keyring error killed the sidecar before it bound its port

</details>

<details>
<summary><b>0.6.4</b> — radio stations, and macOS Now Playing</summary>

radio + macOS Now Playing: Start radio / Go to radio on any track, album, artist, or playlist. Stations resolve through Spotify's autoplay engine via a new `lrs_get_autoplay_context` in librespot-ffi 0.1.3 — a station's tracks are generated on demand rather than stored as a playlist, so the typed autoplay call is the only way to reach them — then play endlessly, topping the queue up as it drains with cross-page de-duplication. Go to radio opens the station as a browse page seeded with the entity's artwork; the Play button follows the order shown; viewing the station that's playing shows its live queue with the current track highlighted, and a now-playing RADIO badge links back to it. A track with no station of its own falls back to its primary artist's radio. macOS also gains a real Now Playing widget and media-key controls (`MPNowPlayingInfoCenter` / `MPRemoteCommandCenter`), a BackBar that stays clickable inside the titlebar drag strip, and a re-encoded app icon that renders above 128px

</details>

<details>
<summary><b>0.6.3</b> — artist-page album cards</summary>

wire the album-card context menu on the artist page (right-clicking those cards did nothing before)

</details>

<details>
<summary><b>0.6.2</b> — hotkey hints</summary>

hotkey-hint fix (ignore the Super modifier while a hint-hold is active) plus a first pass of perf quick wins

</details>

<details>
<summary><b>0.6.1</b> — library search</summary>

library-search fix: fold precomposed Latin letters so an accented title matches an unaccented query and vice-versa

</details>

<details>
<summary><b>0.6.0</b> — palette-first search, and macOS arm64 + universal dmgs</summary>

palette-first search + account gating: the command palette becomes the primary search-and-act surface, with a live "In your library" group and a fast library filter; a pre-flight account check turns a Spotify Free login into a clear block screen instead of a mid-session librespot crash; a sidecar stdin-EOF watchdog so `aria-server` exits with the shell that spawned it; macOS gains arm64 + universal dmgs, built first on hosted mac CI and then cross-compiled from Linux via osxcross

</details>

<details>
<summary><b>0.5.8</b> — AppImage launch and multi-device fixes</summary>

desktop launch + multi-device fixes: AppImages now ship electron-builder's modern fuse3 runtime (`toolsets.appimage`), so they launch on distros that carry only libfuse3 — Arch/CachyOS ship no libfuse2, and the old AppImageKit runtime couldn't mount itself, so nothing opened; the Electron shell reclaims an orphaned sidecar still holding port 34115 after an unclean exit (crash / OOM / SIGKILL) — it identifies the port's owner and kills it only when the executable is our own `aria-server` (safe under the single-instance lock), so a fresh sidecar binds instead of the app failing closed with "background service could not be started"; and two aria.fm installs on one Spotify account stop colliding onto a single Connect device — the device name is qualified with the machine's hostname (`aria.fm (hostname)`), since librespot derives the Connect id from the name, so each install shows and resolves as its own device (previously the second machine could latch onto the first's id and control it instead of playing locally); relatedly the now-playing bar surfaces only playback that is actually on this machine — a different active device (another aria.fm install, a phone) no longer advances a silent progress bar here

</details>

<details>
<summary><b>0.5.7</b> — macOS beta (Intel)</summary>

macOS beta (Intel): darwin graduates from override-only dev platform to a shipped build — the librespot dylib rides the same go:embed+extract path as linux (extraction by our own process carries no quarantine xattr, so dlopen never trips Gatekeeper library validation), audio runs on CoreAudio via oto, credentials land in the macOS Keychain, and the shell gets a real mac app menu (About panel says Cmdly/MIT/aria.fm, Cmd-Q and clipboard accelerators work), traffic-light headroom above the wordmark, and dock-reopen that reconnects to the live sidecar instead of a dead window; mpris is honestly stubbed on darwin (no session D-Bus) pending `MPNowPlayingInfoCenter`; CI now cross-compile-gates darwin amd64+arm64 (and cargo-checks both apple targets in librespot-ffi) on every push, and a scripted VM smoke gate (`scripts/vm-mac-test.sh`) covers loader/FFI/boot/audio/packaging per release; the dmg is unsigned (Settings → Privacy & Security → "Open Anyway") and x86_64 — native on Intel, Rosetta 2 on Apple Silicon, arm64-native deferred until real-hardware validation; also: right-clicking the playback-bar title tracks the context menu correctly, and the dev sidecar spawns from the repo root

</details>

<details>
<summary><b>0.5.6</b> — supply-chain and startup hardening</summary>

supply-chain + startup hardening, and an instant hero: the librespot loader no longer walks the filesystem for a sibling dev checkout — it loads only the pinned embedded cdylib (or an explicit `ARIA_LIBRESPOT_FFI` override), after a stale AVX-512 dev build silently shadowed the shipped lib and SIGILL'd startup on a non-AVX-512 CPU; that incident also bought three ISA gates (librespot-ffi pins a baseline rustup toolchain and refuses to publish artifacts with AVX-512 instructions, and aria's fetch script refuses to embed them) plus a packaged-asar completeness check in CI; main-process crashes now log to `logs/crash.log` and exit instead of hanging invisibly under Wayland; detail-page heroes paint an album-palette ambient gradient at +0ms (pre-warmed with the image prefetch) so the photo crossfades over a stable color floor instead of popping from dark

</details>

<details>
<summary><b>0.5.5</b> — verified updates and a guarded shell</summary>

security hardening + verified updates: the self-updater verifies every downloaded artifact against an offline minisign key (public key published in-repo) and only accepts https download URLs pointing at the project's own release assets; the Electron shell fails closed unless it owns the sidecar on port 34115 — a port-squatter's page can never render in the trusted window — and takes a single-instance lock so a second launch focuses the first; the Go server rejects cross-origin requests to `/api` and `/ws`; the image proxy refuses host-less redirects and GraphQL vars are JSON-encoded rather than string-built; playlist descriptions decode entities via `DOMParser` instead of `innerHTML`; an auth refresh race that could revoke the grant is fixed; liked-songs stops duplicating rows on scroll; release artifacts renamed `aria-*` → `aria-fm-*`; TypeScript 7.0 + dep bumps. The tag was re-cut in place: the first 0.5.5 build shipped without `shell-guard.js` in the asar and hung before opening a window (AUR `0.5.5-2`)

</details>

<details>
<summary><b>0.5.4</b> — silent-stop resilience</summary>

silent-stop resilience: playback that stops out from under the app (rather than pausing) now freezes the now-playing bar as paused — metadata and progress stay, and play restarts the track in its original album/playlist context at the same position (the `/v1/me/player` context finally rides the DTO); full librespot player-event forwarding via librespot-ffi 0.1.2 with librespot's own logs on at info, so the next silent stop names its cause in the journal; windows sidecar logs to a size-rotated `%LOCALAPPDATA%\aria.fm\logs` file (they previously went nowhere); the Connect device, MPRIS identity, and in-app copy now read "aria.fm" instead of "Aria"

</details>

<details>
<summary><b>0.5.3</b> — Windows self-update, and a Linux desktop icon</summary>

Windows self-update: About no longer misreads Program Files as a package-manager install; the updater matches the `aria-setup-*.exe` release asset and launches it via ShellExecute (UAC-elevated, closes the running app, reinstalls in place), with Store-managed detection reserved for a future MSIX package; Linux desktop icon: the release tarball ships `aria.png` and the AUR package installs it to hicolor, so launchers stop showing a placeholder

</details>

<details>
<summary><b>0.5.2</b> — Windows support</summary>

Windows support: the librespot cdylib loads via `LoadLibraryEx` behind build tags (dependent DLLs never resolve from CWD/PATH; exe-adjacent `librespot_ffi.dll`, published by librespot-ffi v0.1.1's new cross-build CI); MPRIS build-tagged to linux with a no-op stub elsewhere; windows-safe updater binary swap (rename-aside with rollback) and settings saves (retry against AV sharing violations); WASAPI startup no longer blocks the server; assisted per-machine NSIS installer with the sidecar spawned console-less and shut down via `taskkill /T`; new "a." monogram icon set (ico/png/icns from one plate SVG) shared with the aria.fm site favicon

</details>

<details>
<summary><b>0.5.1</b> — artist and album page legibility</summary>

artist/album page legibility + control affordances: gradient scrim under the hero (mood at the top, solid page background by the track list) with soft-halo header text shadows; track lists on frosted panels whose blur rides the page transition (in-panel hero copy, not `backdrop-filter` — that pops in late inside animating cards); now-playing rows signal with an animated equalizer glyph (static when paused, reduced-motion aware), a leading accent bar, semibold title, and an accent-tinted background; favorite hearts always visible (shape carries state); "Show all N" is a real outline button; seek/volume sliders get 24px hit targets and an always-visible volume thumb; toned-down shader mood lighting

</details>

<details>
<summary><b>0.5.0</b> — identity, typography, and discovery</summary>

identity + discovery: bundled "Standby" typography (Creato Display app-wide, Louis George Café wordmark with rose `.fm`); "Fans also like" related-artists on artist pages (rides the existing pathfinder overview request — zero extra network, SQLite-cached warm loads); solid transport icons with springy hover scale (transport / hearts / slider thumbs, one shared curve, reduced-motion aware); quiet volume slider; instant now-playing metadata after skip (reconcile poll burst); library Shuffle opens on a random track; lyrics auto-scroll rides the same 900ms curve as the line fades

</details>

<details>
<summary><b>0.4.0</b> — full de-Wails and a toolchain refresh</summary>

platform modernization + full de-Wails: removed the legacy Wails framework (aria-server no longer link-depends on Wails cgo; dropped the gtk4/webkitgtk/libsoup build deps), refreshed the toolchain (Electron 33→42, React 18→19, Vite 6→8/Rolldown, electron-builder 25→26, lucide 0→1, go-keyring/purego), clearing all known npm advisories

</details>

<details>
<summary><b>0.3.2</b> — the ambient album-art backdrop</summary>

ambient album-art gradient backdrop (palette-reactive OGL shader on detail / now-playing surfaces); autofocus the search input on Search-tab entry; eliminate layout shift on scroll & page transitions

</details>

<details>
<summary><b>0.3.1</b> — the command palette</summary>

command palette (Ctrl/⌘+K via cmdk); drop Spotify's null search entries; fix an ArtistPage hook-order crash on cold navigation

</details>

<details>
<summary><b>0.3.0</b> — Wails → Electron/Chromium shell, for >60fps</summary>

Wails → Electron/Chromium shell on Linux for >60fps (Go core served over a local HTTP/WS server, frontend embedded in the sidecar); electron-builder packaging (AppImage + AUR tarball)

</details>

<details>
<summary><b>0.2.4</b> — the local data layer</summary>

local SQLite data layer + WebKitGTK/Hyprland render fixes; AUR packaging bump

</details>

<details>
<summary><b>0.2.3</b> — auth refresh and library-load resilience</summary>

auth refresh resilience (retry transient token-endpoint 5xx / 429; clean re-auth instead of a reconnect loop when a refresh token is revoked) and library load recovery (a failed cold-start fetch retries on session connect instead of stranding on an empty state)

</details>

<details>
<summary><b>0.2.2</b> — artist pages</summary>

monthly-listener counts on artist pages

</details>

<details>
<summary><b>0.2.1</b> — scroll performance</summary>

UI polish + scroll performance (GPU-layer promotion, list windowing)

</details>

<details>
<summary><b>0.2.0</b> — backend-owned paging and an image proxy</summary>

backend-owned paging (full album / playlist / saved-album / followed-artist / playlist loaders with bounded concurrency + `singleflight` dedup), a Go image proxy with an SSRF allowlist, and a frontend render-storm pass (`React.memo`, off-screen `content-visibility`, shared IntersectionObserver)

</details>

</details>

Deferred to post-v0: Windows code signing, Windows SMTC now-playing, show / episode detail pages.

## Docs

- [`docs/development-guide.md`](docs/development-guide.md) — setup, build / run / test, the smoke binaries under `cmd/`
- [`docs/architecture.md`](docs/architecture.md) — component map, key flows, concurrency model
- [`docs/releases/`](docs/releases/) — per-tag release notes; the source of each GitLab release description and of the in-app What's New
- [`packaging/README.md`](packaging/README.md) — AUR / RPM + COPR / Flatpak invariants and gotchas
- [`electron/README.md`](electron/README.md) — the shell, sidecar lifecycle, environment variables

## Privacy

This program does not collect, store, or transmit any personal information
from users of aria.fm, and sends no telemetry to the project. Spotify
authentication tokens are stored locally on the user's own machine. Full
policy at [aria.fm/privacy](https://aria.fm/privacy.html).

macOS builds are Developer ID signed and notarized as of 0.7.5; Windows and
Linux binaries carry no OS-level code signature (no Authenticode), so verify
those downloads come from the
[releases page](https://gitlab.com/cmdly/aria.fm/-/releases). In-app
self-updates are verified before launch against a
[minisign](https://jedisct1.github.io/minisign/) key embedded in the app
(published as [`aria-fm-release.pub`](aria-fm-release.pub)); the signing key
is held offline by the maintainer and never enters CI.

## License

MIT — see [LICENSE](LICENSE).
