# Project Overview — aria.fm

**Updated:** 2026-09-03 (against v0.7.0)

## Purpose

aria.fm is a **native Spotify desktop client** for Linux, Windows and macOS
(the last still labelled beta: unsigned dmgs). Its defining trait: transport
commands (play/pause/seek/next/previous/volume) go straight to librespot's
Spirc command channel through a Rust FFI shim, so they round-trip in tens of
milliseconds instead of through the Spotify Web API. The Web API is used for
catalog/library data and as a transport fallback when aria.fm isn't the active
Connect device.

## Repository classification

- **Type:** Monolith, multi-language (single cohesive app, one repo)
- **Primary language:** Go 1.26 (sidecar: service layer, HTTP/WS server, audio, integrations)
- **Companion languages:** TypeScript/React (frontend), JavaScript (Electron shell). The Rust cdylib lives in its own repo and is consumed prebuilt.
- **Architecture:** Electron/Chromium shell ↔ Go sidecar over a local Iris HTTP/WS server, with the Rust `cdylib` loaded at runtime via `purego` (dlopen, no cgo).

## Tech stack

| Category | Technology | Version | Role |
|----------|-----------|---------|------|
| App shell | Electron + electron-builder | 42 / 26 | Chromium window; spawns, health-gates and supervises the sidecar; AppImage / NSIS / dmg packaging |
| Backend | Go | 1.26.3 | Service layer (`app/`), Web API client, audio, MPRIS / Now Playing, updater |
| HTTP/WS | kataras/iris | v12.2.11 | `POST /api/<Method>`, `/ws` events, `/img` proxy, static UI on `127.0.0.1:34115` |
| Playback engine | librespot via [librespot-ffi](https://gitlab.com/cmdly/librespot-ffi) | 0.8 / v0.1.5 | Spotify Connect session, decode, encrypted-audio cache; prebuilt cdylib, `go:embed`'d |
| FFI | ebitengine/purego | v0.10.1 | dlopen the cdylib, no cgo |
| Audio out | ebitengine/oto (mac/win) · purego ALSA (linux) | v3.4.0 | CoreAudio / WASAPI / ALSA sink; post-buffer gain; 10-band EQ |
| Metadata cache | modernc.org/sqlite | v1.53.0 | `metadata.db` in the cache root — warm library loads, cgo-free |
| Frontend | React · TypeScript (tsgo) · Tailwind · Vite · Bun | 19 · 7 · 4 · 8 | UI; react-virtuoso lists, cmdk palette, ogl backdrop shader, node-vibrant palettes |
| Linux integration | godbus/dbus | v5.2.2 | MPRIS media-key / lockscreen / volume control |
| Secrets | zalando/go-keyring | v0.2.8 | OAuth refresh token in the OS keyring (Secret Service / Credential Manager / Keychain) |
| Updates | minisign-verified self-updater | — | GitLab release assets; AppImage swap, NSIS relaunch, no-op on package-manager installs |

## High-level structure

```
cmd/aria-server/        # ENTRY — wires subsystems, registers App over Iris, serves UI
app/app.go              # the service: all frontend-callable methods, session FSM, poll loop
internal/               # Go subsystems (audio, auth, cache, librespot, mpris, radio, store, …)
pkg/types/              # shared DTOs, hand-mirrored in frontend/src/types/
frontend/src/           # React/TS UI (pages, components, caches in lib/)
electron/               # the shell: main.js + shell-guard / sidecar-* modules
packaging/              # AUR PKGBUILD · RPM spec (COPR) · Flatpak manifest
docs/releases/          # per-tag notes (a Go package — embedded for What's New)
cmd/*-smoke, *-probe    # standalone diagnostics
```

## Notable design decisions

- **FFI-first transport** with Web API fallback (gated on the cached active-device ID).
- **Local post-buffer volume** via sink gain (instant), with the Spotify-cloud volume pinned to 100%; the EQ sits on the same local s16le path and never touches the stream Spotify sees.
- **Hand-written type-safe boundary** — every Go↔JS DTO is mirrored by hand; no reflection on the frontend side, no codegen. (The server does use reflection once, at startup, to route `POST /api/<Method>` to `App` methods.)
- **Cgo-free everywhere** — purego for the cdylib and for ALSA on Linux, modernc sqlite, so `GOOS`/`GOARCH` alone cross-build the linux/aarch64 and mac x86_64 sidecars.
- **Prebuilt cdylib** — `librespot-ffi` builds once per release; aria.fm fetches the pinned version and embeds it (linux/darwin) or ships it exe-adjacent (windows). The loader takes only the embedded copy or an explicit `ARIA_LIBRESPOT_FFI` override, never a sibling dev build.
- **Fail-closed shell** — in a packaged build the window loads only when the shell launched its own sidecar and it is still alive (port-squatter defence); orphans from an unclean exit are reclaimed under the single-instance lock.
- **Graceful degradation** — missing cdylib (`librespot` nil), no audio device (`audio` nil) or an unopenable `metadata.db` (`store` nil) still bring up the UI.
- **Session resilience** — backoff auto-reconnect, resume of cached audio, sidecar restart with renderer state preserved.

## Performance

[performance-analysis.md](./performance-analysis.md) is the 2026-05-26 audit
(Wails era); its backend-paging and render-storm items were addressed in
0.2.0–0.2.1 and its architectural section informed the 0.3.0 Iris/Electron
split. [perf-research-2026-07-13.md](./perf-research-2026-07-13.md) is the
later home-page / artist-page latency plan.
