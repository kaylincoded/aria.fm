# Project Overview — aria.fm

**Generated:** 2026-05-26

## Purpose

aria.fm is a **native Spotify desktop client** for Linux (with macOS/Windows build targets). Its defining trait: transport commands (play/pause/seek/next/previous/volume) go straight to librespot's Spirc command channel through a Rust FFI shim, so they round-trip in tens of milliseconds instead of through the Spotify Web API. The Web API is used for catalog/library data and as a transport fallback when aria.fm isn't the active Connect device.

## Repository classification

- **Type:** Monolith, multi-language (single cohesive app, one repo)
- **Primary language:** Go 1.26 (backend/service layer)
- **Companion languages:** Rust (librespot FFI cdylib), TypeScript/React (frontend)
- **Architecture:** Wails v3 desktop app — Go service layer ↔ React WebView frontend, with a Rust `cdylib` loaded at runtime via `purego` (dlopen, no cgo).

## Tech stack

| Category | Technology | Version | Role |
|----------|-----------|---------|------|
| App shell | Wails | v3.0.0-alpha.95 | Desktop window + Go↔JS bridge (WebKitGTK on Linux) |
| Backend | Go | 1.26.3 | Service layer (`app/`), Spotify Web API client, audio, MPRIS |
| Playback engine | librespot | 0.8 (Rust) | Spotify Connect session, decode, encrypted-audio cache |
| FFI | ebitengine/purego | 0.9.1 | dlopen the Rust cdylib, no cgo |
| Audio out | ebitengine/oto | v3.4.0 | PulseAudio/CoreAudio sink |
| Frontend | React | 18 + TypeScript | UI, built with Bun/Vite |
| Linux integration | godbus/dbus | v5.2.2 | MPRIS media-key/lockscreen control |
| Secrets | zalando/go-keyring | v0.2.6 | OAuth refresh token in the OS keyring |

## High-level structure

```
main.go                 # wires subsystems, creates Wails app + window
app/app.go              # the Wails service layer — all frontend-callable methods
internal/               # Go subsystems (audio, auth, cache, librespot, mpris, webapi, …)
librespot-ffi/          # Rust cdylib: Spotify Connect session + CallbackSink
frontend/src/           # React/TS UI (pages, components, caches in lib/)
pkg/types/              # shared DTOs, hand-mirrored in frontend/src/types/
cmd/                    # standalone smoke-test binaries
```

## Notable design decisions

- **FFI-first transport** with Web API fallback (gated on the cached active-device ID).
- **Local post-buffer volume** via oto gain (instant), with the Spotify-cloud volume pinned to 100%.
- **Hand-written type-safe boundary** — every Go↔JS DTO is mirrored by hand; no reflection.
- **Graceful degradation** — missing cdylib (`librespot` nil) or no PulseAudio (`audio` nil) still brings up the UI.
- **Session resilience** — backoff auto-reconnect, zero-drop resume of cached audio.

## Performance

A dedicated audit lives in [performance-analysis.md](./performance-analysis.md) — it identifies a compounding backend N+1 / frontend pagination cascade as the top opportunity, plus render-storm and realtime-audio-path findings.
