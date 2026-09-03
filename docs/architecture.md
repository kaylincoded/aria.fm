# Architecture — aria.fm

**Updated:** 2026-09-03 (against v0.7.0) · **Pattern:** Electron/Chromium shell ↔ Go sidecar over a local HTTP/WS server, with a runtime-loaded Rust playback engine.

## Executive summary

aria.fm is two processes. The **Electron shell** (`electron/main.js`) spawns
`aria-server` as a sidecar, waits for `GET /health` on `127.0.0.1:34115`, and
loads the server-hosted UI in a `BrowserWindow`; it also supervises the
sidecar (restart on death, orphan reclaim, log capture) and refuses to load a
page it did not itself put on that port. The **Go sidecar**
(`cmd/aria-server`) is the hub: an Iris server exposes every exported
`app.App` method as `POST /api/<Method>` and pushes events over `/ws`. `App`
owns the subsystem handles, runs a 2-second playback poll loop, and drives the
session-lifecycle state machine. Spotify playback itself runs inside a **Rust
cdylib** (librespot 0.8, from the separate `librespot-ffi` repo) loaded at
runtime via `purego`. Audio leaves librespot as raw PCM through a C callback,
crosses into Go, passes the EQ, and is written to a platform sink (oto on
mac/win, a purego ALSA backend on linux). The UI is a React/TypeScript app
served by the sidecar — from `frontend/dist` in dev, from `internal/webui`'s
`go:embed` in production.

## Component map

```
┌──────────────────────────────────────────────────────────────────────┐
│ Electron shell (electron/main.js)                                      │
│   spawn + /health gate · shell-guard (fail closed) · sidecar-supervisor │
│   sidecar-reclaim (orphans) · sidecar-log (rotated file) · IPC chrome  │
│   ┌────────────────────────────────────────────────────────────────┐   │
│   │ Chromium renderer — frontend/src (React 19 / TS)                │   │
│   │   lib/rpc.ts  POST /api/<Method>   lib/wsEvents.ts  /ws         │   │
│   └───────────────▲───────────────────────────────┬────────────────┘   │
└───────────────────┼───────────────────────────────┼────────────────────┘
      { event, data } frames                        │ JSON array of positional args
                    │                               ▼
┌───────────────────┴──────────────────────────────────────────────────┐
│ aria-server (cmd/aria-server/main.go) — Iris on 127.0.0.1:34115        │
│   /api/* (reflection over App, originGuard)  /ws (wshub)  /health      │
│   /img (imgproxy, SSRF allowlist)  static UI (dist or go:embed)        │
│ ┌────────────────────────────────────────────────────────────────────┐ │
│ │ app/app.go — the service                                            │ │
│ │  • frontend-callable methods  • emitLoop (2s poll)  • session FSM   │ │
│ │  • reconnect backoff / fastRestart  • radio + station cache         │ │
│ │  • MPRIS / Now Playing bridge  • volume + settings persistence       │ │
│ └──┬─────────┬──────────┬──────────────┬──────────┬────────┬──────────┘ │
└────┼─────────┼──────────┼──────────────┼──────────┼────────┼────────────┘
     ▼         ▼          ▼              ▼          ▼        ▼
 auth.Manager webapi   librespot.Session audio.Player store  mpris / nowplaying
 (PKCE ×2,    (Web API, (purego → cdylib) (eq → sink) (sqlite) (D-Bus / MPNowPlaying)
  keyring)     retries)       │
                              ▼
               librespot-ffi cdylib (Rust, librespot 0.8) — embedded, extracted to
               the cache dir, dlopen'd · Spirc transport · autoplay · lyrics ·
               CallbackSink → PCM callback → audio.Player
```

## Key flows

### Transport (play/pause/seek/next/prev)
FFI-first. `app.go` checks `localActive()` (is aria.fm the active Connect
device, per the last poll snapshot). If yes → `librespot.Session` Spirc call
(~tens of ms). On `ErrSessionNotReady` or if not active → Spotify Web API
(`webapi.Client`), which retries once on 5xx/429 and handles the "no active
device → transfer then retry" race. A 404 from a player endpoint during a
dealer reconnect is treated as a device race and retried (`play_recovery.go`),
not reported as missing content.

### Audio
The cdylib decodes to s16le stereo @ 44.1 kHz; its `CallbackSink` invokes the
registered C callback per packet → `pcm.go::pcmTrampoline` copies into a Go
slice → `audio.Player.Write` → `internal/audio/eq` (10-band RBJ peaking
biquads, headroom-trimmed presets) → unbuffered `io.Pipe` → the platform
backend pulls at hardware rate (`backend_oto.go` on mac/win via CoreAudio /
WASAPI; `backend_alsa_linux.go`, purego against `libasound.so.2`, on linux).
Backpressure flows backward: a full sink blocks the Rust decode thread, pacing
playback to wall-clock. Volume is applied as post-buffer sink gain for instant
audibility; the cloud-side volume is pinned to 100%.

### Playback state → UI
`emitLoop` polls `/v1/me/player` every 2s, diffs against the last snapshot,
and broadcasts `playback:state` over `/ws` + pushes MPRIS / Now Playing state.
Track changes additionally refresh the queue out-of-band. Local FFI events
(`player:playing` / `player:paused`) update the integrations immediately
without waiting for the next poll. Other topics: `session:state`,
`connect:connected` / `connect:error` / `connect:revoked`, `radio:started` /
`radio:stopped`, `update:available`. Frames are `{ event, data }`;
`lib/wsEvents.ts` keeps its handler map across reconnects.

### Session lifecycle
A state machine: `idle → connecting → connected`, with `reconnecting`
(backoff schedule `2s/5s/15s/60s`) → `disconnected` on drop. A `reconnectGen`
counter invalidates stale in-flight backoff goroutines. On reconnect, a
pre-drop snapshot (track URI + position) resumes playback from cached audio.
User-initiated restarts (Preferences Apply / Clear Cache) and
playback-ended events route through `fastRestart` instead of the backoff.

### Sidecar lifecycle (shell side)
`main.js` spawns the sidecar with piped stdio and `ARIA_SHELL_WATCHDOG=1`; the
sidecar reads its stdin to EOF and exits when the shell goes away (a read
*error* is not EOF and does not exit — 0.6.7). If the sidecar dies, the
supervisor respawns it under an attempt ceiling and re-runs the `/health`
gate while the renderer stays put, so scroll / tab / filter survive (0.7.0).
On launch, an orphaned `aria-server` still holding `:34115` from an unclean
exit is reclaimed — safe because the shell holds the single-instance lock.
In a packaged build the shell loads only when it owns the sidecar (fail
closed against a port squatter); `originGuard` / `internal/localorigin`
reject cross-origin `/api` and `/ws` traffic on the server side.

### Auth
OAuth PKCE. Two `auth.Manager`s — one for the Web API, one for the librespot
session — run the browser handshake against a local callback listener on
`127.0.0.1:8888`, store refresh tokens in the OS keyring (`go-keyring`), and
hand fresh access tokens to `webapi.Client` and `librespot.StartWithToken`.
A Spotify Free account is caught pre-flight and shown a block screen rather
than a mid-session librespot crash (0.6.0).

### Radio
`internal/radio` resolves a station for any track / album / artist / playlist
through `lrs_get_autoplay_context` (librespot-ffi ≥ 0.1.3) and pages the
autoplay continuation with cross-page de-duplication as the queue drains.
`app/station_cache.go` snapshots 100 tracks per seed so a station page is
stable on revisit.

## Concurrency model

- One audio context per process (enforced by `sync.Once`).
- `app.App` guards shared state (`lastState`, session fields, device ID,
  volume timer) with a single `sync.RWMutex`.
- FFI callbacks (`eventTrampoline`, `pcmTrampoline`) run on Rust threads
  crossed into Go; they must return quickly and hand heavy work to goroutines.
- Background goroutines: `emitLoop`, `autoCheckUpdates`, per-reconnect backoff
  timers, `resolveAriaDeviceID`, queue refresh, radio top-up, the stdin
  watchdog.
- `wshub.Hub` fans out to every `/ws` client; slow clients are dropped rather
  than blocking the broadcaster.

## Degradation contract

`librespot` is `nil` when the cdylib can't be loaded; `audio` is `nil` when
no device opens; `store` is `nil` when `metadata.db` can't be opened. Every
method in `app.go` guards these so the UI surface shrinks but never crashes.

## Testing strategy

Go unit tests live beside their packages (`go test ./...` via `task test`,
which stages the cdylib first): `app` (overview, play recovery, station
cache, whatsnew), `cmd/aria-server` (API dispatch, lifecycle), `audio`
(ALSA backend, eq), `auth`, `imgproxy`, `librespot` loaders, `localorigin`,
`radio`, `settings`, `store`, `updater` (asset pick, minisign verify),
`webapi` (errors, paging), `whatsnew`, `wshub`. The Electron shell's pure
modules have `node --test` suites (`cd electron && npm test`). `cmd/*-smoke`
and `cmd/*-probe` are manual diagnostics. The frontend has lint
(`task frontend:lint`) but no automated test suite.

## Build & packaging

`Taskfile.yml` orchestrates: `frontend:build` (Bun) → `librespot:stage`
(fetch the pinned cdylib into `internal/librespot/embedded/`) → `go build
-tags production`. `scripts/package-electron.sh` wraps that plus
electron-builder (AppImage + tarball on linux for x86_64 and aarch64, NSIS
on windows, dmg universal + arm64 on mac) and `scripts/check-asar.sh`. CI is
GitLab (`.gitlab-ci.yml`: check → build → release; `build:windows` on
`electronuserland/builder:wine`, `build:mac` on a tag-only macOS runner, and
a `trigger:site` for aria.fm). Distribution: AUR `aria-fm-bin`, COPR
`cmdly/aria-fm`, a Flatpak manifest, and the release assets, all repacking
the same tarball — see `packaging/README.md`. Releases are signed with
minisign (`aria-fm-release.pub`); the updater verifies before applying.
