<h1 align="center">
  <br>
  aria.fm
  <br>
</h1>

<p align="center">
  <b>A native Spotify desktop client</b> — Go + Wails3 + librespot, tuned for sub-50ms transport feel.
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white" />
  <img src="https://img.shields.io/badge/Wails-v3_alpha-d62b27?style=flat-square" />
  <img src="https://img.shields.io/badge/librespot-0.8-1db954?style=flat-square&logo=spotify&logoColor=white" />
  <img src="https://img.shields.io/badge/React-18-61dafb?style=flat-square&logo=react&logoColor=white" />
  <img src="https://img.shields.io/badge/License-MIT-7c8da0?style=flat-square" />
</p>

<p align="center">
  <img src="docs/screenshot.png" alt="aria.fm screenshot" width="800" />
</p>

---

## Highlights

- **FFI-first transport** — Pause / Play / Seek / Next / Previous / Volume hit librespot's Spirc command channel directly via a Rust FFI shim. Roundtrips finish in tens of milliseconds; the Spotify Web API is a fallback only when Aria isn't the active Connect device.
- **Instant volume** — Local oto gain is applied *post-buffer*, so a slider drag is audible inside one frame. The Spotify-cloud volume is pinned to 100%; only the local attenuation moves. (librespot's SoftMixer leaves ~500ms of stale pre-buffered PCM at the old level — aria avoids that.)
- **Synced lyrics** — Pulled live from Spotify's `color-lyrics` spclient endpoint (the same source the official client uses) through librespot's client-token. Auto-scrolls in time with playback.
- **Offline cache** — librespot's encrypted-audio chunk cache with a configurable LRU cap exposed in Preferences. Cache size readout lives in the sidebar.
- **System integration (Linux)** — MPRIS service so media keys, lockscreen, and gnome/KDE volume sliders all route into the same FFI transport path as the in-app controls.
- **Session resilience** — Auto-reconnect with backoff on session drop, a connection banner that shows the next retry, and graceful resume of cached audio on restart.
- **Type-safe boundary** — Every Go ↔ JS call is a hand-written Wails wrapper with mirrored DTOs in `pkg/types/spotify.go` ↔ `frontend/src/types/spotify.ts`. No reflection surprises at runtime.
- **License-clean** — librespot crate is MIT. The codebase deliberately avoids any GPL-adjacent Spotify clients as influence sources.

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
│       ├── pages/            Library / Search / Album / Artist / Lyrics
│       └── components/       TrackRow, NowPlayingBar, Sidebar, …
└── main.go             # Wails3 app construction
```

### Why a Rust FFI shim?

Aria runs librespot in-process so transport commands can short-circuit the Web API. Two layers, each with a job:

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
| Build        | wails3 task, `cargo` for the FFI crate                            |

## Build

Premium Spotify account required (librespot's playback path needs it).

```bash
# librespot FFI crate
cd librespot-ffi && cargo build --release && cd ..

# Frontend
cd frontend && bun install && bun run build && cd ..

# Dev (hot-reload Go + Vite + the binary)
wails3 dev

# Release build
wails3 task linux:build
./build/bin/aria
```

## Status

Phase 1 — feature-complete desktop client. Currently shipping:

- Library, Search, Album, Artist pages with stack-style navigation
- Pause / Resume / Seek / Next / Previous / Shuffle / Repeat / Volume — FFI-first
- Synced lyrics overlay with auto-scroll
- Linux MPRIS integration (media keys, lockscreen, KDE/GNOME volume)
- Offline cache with configurable cap
- Preferences UI
- Session bring-up + auto-reconnect

In flight: Playlist detail + edit ops, library tab grids (saved albums / followed artists / saved playlists), real-time library search, macOS `MPNowPlayingInfoCenter` + Windows SMTC.

## License

MIT — see [LICENSE](LICENSE).
