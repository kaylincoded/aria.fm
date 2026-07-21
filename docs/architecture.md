# Architecture — aria.fm

**Updated:** 2026-07-21 · **Pattern:** Electron shell + Go HTTP/WS sidecar server with a runtime-loaded Rust playback engine.

## Executive summary

aria.fm is a multi-process desktop app. An **Electron shell** spawns a **Go HTTP/WS server** (`aria-server`) as a sidecar process and renders the server-hosted UI in a `BrowserWindow`. The Go server is the hub: it owns subsystem handles, exposes frontend-callable methods over HTTP RPC, streams events over WebSocket, runs a 2-second playback poll loop, and drives a session-lifecycle state machine. Actual Spotify playback runs inside a **Rust cdylib** (librespot 0.8) loaded at runtime via purego (dlopen — no cgo). Audio leaves librespot as raw PCM through a C callback, crosses into Go, and is written to an oto sink. The UI is a React 19 / TypeScript 7 app bundled with Vite 8 and served by the Go server.

## Component map

```
┌────────────────────────────────────────────────────────────────┐
│ Electron Shell (electron/main.js)                                │
│   Spawns sidecar · stdin watchdog · LoadGuard · IPC (window)     │
│   Reclaims orphan sidecar · Single-instance lock                  │
└────┬──────────────────────────────────────────────────┬──────────┘
     │ polls /health                                     │
     ▼                                                  │
┌────────────────────────────────────────────┐          │
│ Go HTTP/WS Server (cmd/aria-server)         │          │
│ Iris v12 on 127.0.0.1:34115                │          │
│                                             │          │
│  POST /api/<Method>  ← RPC                 │          │
│  GET  /ws            → events (JSON)       │◀─────────┘
│  GET  /img           → image proxy         │  BrowserWindow
│  GET  /health        → {"ok":true}         │  loads UI
│  GET  /              → frontend bundle     │  from here
└────┬───────────────────────────────────────┘
     │
     ▼
┌──────────────────────────────────────────────────────────────┐
│ app/app.go — Service layer (the hub)                           │
│   • Frontend-callable methods  • emitLoop (2s playback poll)   │
│   • Session lifecycle FSM      • Reconnect backoff (2/5/15/60s)│
│   • Connect device gating      • Radio station management      │
│   • MPRIS bridge               • macOS Now Playing             │
└──┬──────┬──────┬──────┬──────┬──────┬──────┬──────────────────┘
   │      │      │      │      │      │      │
   ▼      ▼      ▼      ▼      ▼      ▼      ▼
 auth   webapi  librespot  audio  mpris  nowplaying  store
.Mgr   .Client .Session   .Player .Server .(macOS)   (SQLite)
(PKCE, (Spotify (FFI →    (oto    (D-Bus  (purego/   (metadata
keyring)Web API) Rust)     sink)   Linux)  objc)      cache)
                 │
                 ▼
     librespot-ffi (Rust cdylib, external repo)
     Spotify Connect session · decode · cache
     CallbackSink → PCM callback → audio.Player
```

## Key flows

### Sidecar lifecycle
1. Electron `main` resolves the `aria-server` binary (packaged as `extraResource` or dev build).
2. Spawns it via `child_process.spawn()` with `ARIA_SHELL_WATCHDOG=1` and stdin held open.
3. Polls `GET /health` every 300ms up to 15s.
4. On healthy response, creates a `BrowserWindow` loading `http://127.0.0.1:34115`.
5. The stdin pipe is the watchdog — when Electron dies, the pipe closes and the Go server exits.
6. On unclean exit, `reclaimOrphanSidecar()` kills any stale `aria-server` still bound to port 34115.

### Transport (play/pause/seek/next/prev)
FFI-first. `app.go` checks `localActive()` (is aria.fm the active Connect device). If yes → librespot.Session Spirc call (~tens of ms). On `ErrSessionNotReady` or if not active → Spotify Web API (`webapi.Client`), which retries once on 5xx/429 and handles the "no active device → transfer then retry" race.

### Audio
librespot-ffi decodes to s16le stereo @ 44.1 kHz; `CallbackSink::write_bytes` invokes the registered C callback per packet → `pcm.go::pcmTrampoline` copies into a Go slice → `audio.Player.Write` → unbuffered `io.Pipe` → oto pulls at hardware rate. Backpressure flows backward: a full sink blocks the Rust decode thread, pacing playback to wall-clock. Volume is applied as post-buffer oto gain for instant audibility; the cloud-side volume is pinned to 100%.

### Playback state → UI
Two paths:
1. **WebSocket events** — librespot FFI events (`player:playing`, `player:paused`) fire immediately for local transport.
2. **Poll loop** — `emitLoop` polls `/v1/me/player` every 2s, diffs against the last snapshot, and emits `playback:state` to the frontend WebSocket hub.

### Auth
OAuth PKCE. `auth.Manager` opens the system browser to Spotify's consent page, runs a loopback callback server on `127.0.0.1:8888/callback`, exchanges the code for tokens, and persists the refresh token in the OS keyring (go-keyring). Fresh access tokens are handed to both `webapi.Client` and `librespot.StartWithToken`.

## Concurrency model

- One `oto.Context` per process (enforced by `sync.Once`).
- `app.App` guards shared state with a single `sync.RWMutex`.
- FFI callbacks (`eventTrampoline`, `pcmTrampoline`) run on Rust threads crossed into Go; they must return quickly and hand heavy work to goroutines.
- Background goroutines: `emitLoop`, auto-check updates, per-reconnect backoff timers, queue refresh.
- WebSocket hub fans out events to all connected frontend clients; slow clients drop frames (non-blocking).

## Security model

- **Origin guard** — `/api` and `/ws` reject cross-origin requests (CSRF/DNS-rebinding protection).
- **Port guard** — Electron's `shell-guard.js` refuses to load the UI unless the sidecar was spawned by this process, preventing port squatting.
- **Single-instance lock** — second Electron launches focus the existing window.
- **Image proxy** — `GET /img` only proxies `*.scdn.co` and `*.spotifycdn.com` (SSRF protection).
- **Verified updates** — self-updater verifies downloads against an embedded minisign key.

## Degradation contract

`librespot` is `nil` when the cdylib can't be loaded (dev without `ARIA_LIBRESPOT_FFI`); `audio` is `nil` without a working oto sink. Every method in `app.go` guards these so the UI surface shrinks but never crashes.

## Build & packaging

`Taskfile.yml` orchestrates: `frontend:build` (Bun/Vite) → `librespot:stage` (fetch cdylib into `go:embed` dir) → `go build -tags production` → `electron-builder` packages the result. CI is GitLab (`.gitlab-ci.yml`). Distribution via AUR (`packaging/aur`), AppImage, tarball, NSIS installer (Windows), and DMG (macOS).
