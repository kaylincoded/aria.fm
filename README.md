<h1 align="center">aria.fm</h1>

<p align="center">
  <b>A native Spotify desktop client.</b> Go + Wails3 + librespot. Transport commands skip the Web API, so play/pause/seek round-trip in the tens of milliseconds.
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white" />
  <img src="https://img.shields.io/badge/Wails-v3_alpha-d62b27?style=flat-square" />
  <img src="https://img.shields.io/badge/librespot-0.8-1db954?style=flat-square&logo=spotify&logoColor=white" />
  <img src="https://img.shields.io/badge/React-18-61dafb?style=flat-square&logo=react&logoColor=white" />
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

- **FFI-first transport.** Pause, play, seek, next, previous, and volume go straight to librespot's Spirc command channel through a Rust FFI shim. The Spotify Web API is a fallback for when Aria isn't the active Connect device.
- **Instant volume.** Local oto gain is applied *post-buffer*, so a slider drag is audible inside one frame. The Spotify-cloud volume stays pinned at 100% and only the local attenuation moves. librespot's SoftMixer normally leaves ~500ms of pre-buffered PCM playing at the old level; aria skips that.
- **Synced lyrics.** Pulled from Spotify's `color-lyrics` spclient endpoint (the same source the official client uses) through librespot's client-token, then auto-scrolled in time with playback.
- **Right-click context menus.** Track rows get a full menu: Save / Remove from Liked Songs with a live ✓ checkmark, Add to queue, Go to artist (with a submenu when there are multiple), Go to album, Copy link to song. Album, artist, and playlist menus carry the same surface for follow toggles and share. Saved-state lives in a reactive `librarySet` cache, so labels flip the moment `/v1/me/tracks/contains` resolves instead of waiting for the user to close the menu and reopen it.
- **Offline cache.** librespot's encrypted-audio chunk cache, with a configurable LRU cap exposed in Preferences and a size readout in the sidebar.
- **Linux system integration.** An MPRIS service so media keys, the lockscreen, and the GNOME/KDE volume sliders all route into the same FFI transport path the in-app controls use.
- **Session resilience.** Auto-reconnect with backoff when the session drops, a connection banner that shows the next retry, and resume of cached audio after restart. Spotify Web API calls retry once on 5xx and 429 before the error reaches the user, and every request writes a `webapi: METHOD path → status (duration)` line to the dev terminal so you can see what actually happened.
- **Type-safe boundary.** Every Go ↔ JS call is a hand-written Wails wrapper, and the DTOs in `pkg/types/spotify.go` are mirrored by hand in `frontend/src/types/spotify.ts`. Nothing in the boundary relies on reflection.
- **License-clean.** MIT throughout, including the librespot crate. The codebase deliberately avoids any GPL-adjacent Spotify clients as influence sources.

## Architecture

```
aria.fm/
├── app/                # Wails App bindings — the Go ↔ JS surface
│                       # (transport, library, playlists, lyrics, settings)
├── cmd/                # `aria` binary entry
├── internal/
│   ├── audio/          # oto/v3 player — post-decode gain, drain-on-pause
│   ├── auth/           # OAuth + login5 token exchange
│   ├── cache/          # encrypted-chunk LRU on top of librespot's cache
│   ├── library/        # Liked Songs, saved albums, followed artists
│   ├── librespot/      # purego bridge to librespot-ffi
│   ├── lyrics/         # color-lyrics fetch via spclient
│   ├── mpris/          # godbus MPRIS player (Linux)
│   ├── nowplaying/     # MPRIS metadata + state push
│   ├── playback/       # Connect device gating + play/queue helpers
│   ├── search/         # Web API search
│   ├── settings/       # JSON-persisted prefs (volume, cache cap, …)
│   └── webapi/         # Typed Spotify Web API client
├── librespot-ffi/      # Rust crate — thin C ABI over librespot 0.8
│   └── src/lib.rs        lrs_pause/play/seek/next/prev, lrs_set_volume,
│                         lrs_get_lyrics, lrs_start, lrs_stop
├── pkg/types/          # Wire-format DTOs (mirrored on the JS side)
├── frontend/           # React 18 + TS + Tailwind 4 + Vite 6 + Bun
│   └── src/
│       ├── App.tsx           Nav stack + shell
│       ├── lib/nav.tsx       Hand-rolled router (no URL bar to integrate)
│       ├── lib/backend.ts    Typed Wails wrappers
│       ├── pages/            Library / Search / Album / Artist / Playlist / Lyrics
│       ├── lib/menus/        Per-entity context-menu builders
│       └── components/       TrackRow, NowPlayingBar, ContextMenu, Sidebar, …
└── main.go             # Wails3 app construction
```

### Why a Rust FFI shim?

Aria runs librespot in-process so transport commands can skip the Web API entirely. The Go layer holds the Spirc command channel; the Rust crate underneath owns audio decoding and the Spotify session.

```
            ┌──────────────────────────────────────────────┐
  React UI ─┤  Wails Events / typed RPC                    │
            └──────────────────────────────────────────────┘
                              │
            ┌──────────────────────────────────────────────┐
  Go (app) ─┤  Spirc command channel  ◀── FFI ──▶  Web API │
            └──────────────────────────────────────────────┘
                              │                       │
            ┌─────────────────────────────────┐  ┌────────┐
            │  librespot 0.8 (Rust, in-proc)  │  │  HTTPS │
            └─────────────────────────────────┘  └────────┘
```

The active-device gate (`app.localActive`) decides which path a given action takes — local Spirc when Aria owns playback, Web API when a phone or another desktop client does.

## Stack

| Layer        | Tech                                                              |
|--------------|-------------------------------------------------------------------|
| Audio        | librespot 0.8, oto/v3, purego (cgo-free FFI)                      |
| Backend      | Go 1.26, Wails v3 alpha                                           |
| Frontend     | React 18, TypeScript (tsgo / TS 7), Tailwind 4, Vite 6, Bun       |
| System bus   | godbus/dbus/v5 (MPRIS — Linux)                                    |
| Build        | `wails3 dev` for live, `bun run build` + `go build` for release, `cargo build --release` for the FFI crate |

## Build

Premium Spotify account required (librespot's playback path needs it).

```bash
# librespot FFI crate (the cdylib has to be in place before Go can link)
cd librespot-ffi && cargo build --release && cd ..

# Frontend deps
cd frontend && bun install && cd ..

# Dev — hot-reloads Go + Vite + relaunches the binary on save.
wails3 dev

# Release build — frontend bundle then the Go binary.
cd frontend && bun run build && cd ..
go build -o build/aria ./
./build/aria
```

## Status

Phase 1 covers the desktop client, and it's usable day-to-day. Shipping right now:

- Library, Search, Album, Artist, Playlist pages with stack-style navigation
- Pause / Resume / Seek / Next / Previous / Shuffle / Repeat / Volume — FFI-first
- Right-click context menus on every track row — Save / Remove / Add to queue / Go to artist · album / Copy link
- Synced lyrics overlay with auto-scroll
- Linux MPRIS integration (media keys, lockscreen, KDE/GNOME volume)
- Offline cache with configurable cap
- Preferences UI
- Session bring-up + auto-reconnect, with silent retry on transient Spotify 5xx

In flight: right-click menus on album / artist / playlist heroes and grid tiles, playlist edit / delete / add-tracks ops for owned playlists, library tab grids (saved albums / followed artists / saved playlists), real-time library search, macOS `MPNowPlayingInfoCenter` + Windows SMTC.

## License

MIT — see [LICENSE](LICENSE).
