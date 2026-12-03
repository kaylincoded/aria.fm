# Project Overview — aria.fm

**Updated:** 2026-10-31 (the native cut-over, aria.fm-i24e)

## Purpose

aria.fm is a **native Spotify desktop client** for Linux, Windows and macOS.
Its defining trait: transport commands (play/pause/seek/next/previous/volume)
go straight to librespot's Spirc command channel through a Rust FFI shim, so
they round-trip in tens of milliseconds instead of through the Spotify Web API.
The Web API is used for catalog/library data and as a transport fallback when
aria.fm isn't the active Connect device. A Spotify Premium account is required.

## Repository classification

- **Type:** Monolith, one Go module producing one desktop executable
- **Primary language:** Go 1.27 (UI, service layer, audio, integrations)
- **Companion languages:** none in the app. The Rust cdylib lives in its own
  repo and is consumed prebuilt; Spotify sign-in and provider registration come
  from the `aria.fm/provider/spotify` and `aria.fm/sdk` modules (ADR 0001).
- **Architecture:** a single process. `internal/window` draws the UI natively with
  MyGo and calls `app.App` directly; the cdylib is loaded at runtime via
  `purego` (dlopen, no cgo).

## Tech stack

| Category | Technology | Version | Role |
|----------|-----------|---------|------|
| UI | [MyGo](https://github.com/egoist/mygo) `ui` package | v0.7.3 | Native window, drawing, input, menus, single-instance lock; GTK 3 on Linux through purego |
| Packaging | `mygo build` via `scripts/package-native.sh` | v0.7.3 | tarball / AppImage / .deb, NSIS installer, signed dmg + zip |
| Backend | Go | 1.27.3 | Service layer (`app/`), Web API client, audio, MPRIS / Now Playing, updater |
| Playback engine | librespot via [librespot-ffi](https://gitlab.com/cmdly/librespot-ffi) | 0.8 | Spotify Connect session, decode, encrypted-audio cache; prebuilt cdylib, `go:embed`'d on linux/darwin |
| FFI | ebitengine/purego | v0.11.1 | dlopen the cdylib, ALSA and GTK, no cgo |
| Audio out | ebitengine/oto (mac/win) · purego ALSA (linux) | v3.4.0 | CoreAudio / WASAPI / ALSA sink; post-buffer gain; 10-band EQ |
| Metadata cache | modernc.org/sqlite | v1.53.0 | `metadata.db` in the cache root — warm library loads, cgo-free |
| Linux integration | godbus/dbus | v5.2.2 | MPRIS media-key / lockscreen / volume control |
| Secrets | zalando/go-keyring | v0.2.8 | OAuth refresh token in the OS keyring (Secret Service / Credential Manager / Keychain) |
| Updates | minisign-verified self-updater | — | GitLab release assets; AppImage swap, installer relaunch on Windows, `.app` swap on macOS, no-op on package-manager installs |

## High-level structure

```
cmd/aria.fm/            # ENTRY — main() and bootstrap: what starts, in order
internal/window/        # the native UI: the shell, pages, its fixture and UI tests
app/                    # the service: every UI-callable method, session FSM, poll loop
internal/               # Go subsystems (audio, cache, imgproxy, librespot, mpris, radio, store, updater, webapi, …)
pkg/types/              # DTOs shared by app and the UI
mygo.json               # MyGo app and packaging config
packaging/              # AUR PKGBUILD · RPM spec (COPR) · Flatpak manifest · Homebrew cask
docs/releases/          # per-tag notes (a Go package — embedded for What's New)
cmd/*-smoke, *-probe    # standalone diagnostics
```

## Notable design decisions

- **One process, native UI.** The interface calls `app.App` in-process and
  receives its events on the UI thread; there is no HTTP/WebSocket boundary to
  secure and no webview. The UI was ported 1:1 from the earlier React interface
  (`internal/window/PORTING.md`, `PARITY.md`).
- **FFI-first transport** with Web API fallback (gated on the cached active-device ID).
- **Local post-buffer volume** via sink gain (instant), with the Spotify-cloud volume pinned to 100%; the EQ sits on the same local s16le path and never touches the stream Spotify sees.
- **Typed boundary by construction** — the UI depends on a `Backend` interface
  with `app.App`'s own signatures and the shared `pkg/types` DTOs, so a changed
  method or DTO fails to compile rather than failing at runtime.
- **Cgo-free everywhere** — purego for the cdylib, ALSA and GTK, modernc sqlite, so `GOOS`/`GOARCH` alone cross-build linux/aarch64, darwin and windows.
- **Prebuilt cdylib** — `librespot-ffi` builds once per release; aria.fm fetches the pinned version and embeds it (linux/darwin) or ships it exe-adjacent (windows). The loader takes only that copy or an explicit `ARIA_LIBRESPOT_FFI` override, never a sibling dev build.
- **Stable asset names** — the native packages keep the release asset names
  the Electron builds used, so the self-updater moves existing installs across.
- **Graceful degradation** — missing cdylib (`librespot` nil), no audio device (`audio` nil) or an unopenable `metadata.db` (`store` nil) still bring up the UI.
- **Session resilience** — backoff auto-reconnect, resume of cached audio, and a reachability strip when Spotify can't be reached.
- **Provider boundary ratchet** — Spotify-specific lines in `app internal pkg cmd` are counted in CI and may only go down (ADR 0001).

## Performance

[performance-analysis.md](./performance-analysis.md) is the 2026-05-26 audit
(Wails era); [perf-research-2026-07-13.md](./perf-research-2026-07-13.md) is the
later home-page / artist-page latency plan. Both predate the native UI. The perf gate was rebuilt for it, in-process: `scripts/perf-harness.sh` (aria.fm-i24e.8).
