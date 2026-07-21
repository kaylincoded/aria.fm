# Project Overview — aria.fm

**Updated:** 2026-07-21

## Purpose

aria.fm is a **native Spotify desktop client** for Linux, macOS, and Windows. Its defining trait: transport commands (play/pause/seek/next/previous/volume) go straight to librespot's Spirc command channel through a Rust FFI shim, so they round-trip in tens of milliseconds instead of through the Spotify Web API. The Web API is used for catalog/library data and as a transport fallback when aria.fm isn't the active Connect device.

## Repository classification

- **Type:** Monolith, multi-language (single cohesive app, one repo)
- **Primary language:** Go 1.26 (backend/service layer)
- **Companion languages:** Rust (librespot FFI cdylib, separate repo), TypeScript/React (frontend)
- **Architecture:** Electron shell spawns a Go HTTP/WS server (`aria-server`) as a sidecar. The Go server hosts the `app` surface, serves the frontend bundle, proxies images, and streams events over WebSocket. A Rust cdylib is loaded at runtime via purego (dlopen, no cgo).

## Tech stack

| Category | Technology | Version | Role |
|----------|-----------|---------|------|
| App shell | Electron | 42 | Desktop window + sidecar lifecycle + window IPC |
| Backend | Go | 1.26.3 | HTTP/WS server (`cmd/aria-server`), `app` surface, Spotify Web API client, audio, system integration |
| Playback engine | librespot | 0.8 (Rust) | Spotify Connect session, decode, encrypted-audio cache |
| FFI | ebitengine/purego | 0.10.1 | dlopen the Rust cdylib, no cgo |
| Audio out | ebitengine/oto | v3.4.0 | CoreAudio/ALSA/WASAPI sink |
| Frontend | React | 19 + TypeScript 7 | UI, built with Bun/Vite 8 |
| Styling | Tailwind CSS | 4.3 | Utility-first CSS, CSS-first config |
| HTTP framework | Iris | v12 | Router, WebSocket, middleware (`cmd/aria-server`) |
| Linux integration | godbus/dbus | v5.2.2 | MPRIS media-key/lockscreen control |
| macOS integration | purego/objc | — | MPNowPlayingInfoCenter + MPRemoteCommandCenter |
| Secrets | zalando/go-keyring | v0.2.8 | OAuth refresh token in the OS keyring |
| SQLite | modernc.org/sqlite | v1.53.0 | Pure-Go SQLite (no cgo) for metadata cache |
| Packaging | electron-builder | 26 | AppImage, DMG, NSIS installer |

## High-level structure

```
cmd/aria-server/main.go     # Entry point — Iris HTTP/WS server
app/app.go                  # Service layer — all frontend-callable methods
internal/                   # Go subsystems (audio, auth, cache, librespot, mpris, webapi, …)
  librespot/                # purego bridge to external librespot-ffi cdylib
  wshub/                    # WebSocket fan-out hub (replaces Wails runtime events)
  webui/                    # Frontend serving (go:embed in production, disk in dev)
frontend/src/               # React/TS UI (pages, components, caches in lib/)
pkg/types/                  # Shared DTOs, hand-mirrored in frontend/src/types/
electron/                   # Electron shell — spawns sidecar, BrowserWindow, packaging
```

## Notable design decisions

- **FFI-first transport** with Web API fallback (gated on the cached active-device ID).
- **Sidecar architecture** — the Go server runs as a child process of Electron, communicating over HTTP/WS. A held-open stdin pipe is the watchdog (sidecar exits when the shell dies).
- **Local post-buffer volume** via oto gain (instant), with the Spotify-cloud volume pinned to 100%.
- **Hand-written type-safe boundary** — every Go↔JS DTO is mirrored by hand; no codegen.
- **Graceful degradation** — missing cdylib (`librespot` nil) or no audio device (`audio` nil) still brings up the UI.
- **Session resilience** — backoff auto-reconnect, cached audio resume, orphan sidecar reclaim on restart.

## Performance

See [performance-analysis.md](./performance-analysis.md) for the ranked catalog of opportunities and [perf-research-2026-07-13.md](./perf-research-2026-07-13.md) for the latest implementation plan.
