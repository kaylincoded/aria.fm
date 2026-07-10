# Architecture — aria.fm

**Generated:** 2026-05-26 · **Pattern:** Wails v3 desktop app — Go service layer ↔ React WebView, with a runtime-loaded Rust playback engine.

## Executive summary

aria.fm is a single-process desktop app. A Go service layer (`app.App`) is the hub: it owns subsystem handles, exposes frontend-callable methods over the Wails bridge, runs a 2-second playback poll loop, and drives a session-lifecycle state machine. Actual Spotify playback runs inside a **Rust cdylib** (librespot 0.8) loaded at runtime via `purego` (dlopen — no cgo). Audio leaves librespot as raw PCM through a C callback, crosses into Go, and is written to an `oto` sink. The UI is a React/TypeScript app served from `//go:embed`'d assets and rendered in WebKitGTK.

## Component map

```
┌────────────────────────────────────────────────────────────────┐
│ WebKitGTK WebView (frontend/src — React/TS)                      │
│   pages, components, lib/* caches                                │
└───────────────▲──────────────────────────────┬──────────────────┘
        events  │ (playback:state, session:state)│ Call.ByName(...)
                │                                ▼
┌───────────────┴──────────────────────────────────────────────────┐
│ app/app.go  —  Wails service layer (the hub)                      │
│   • frontend-callable methods   • emitLoop (2s poll)              │
│   • session lifecycle FSM       • reconnect backoff               │
│   • MPRIS bridge                • volume persist throttle         │
└───┬───────────┬───────────┬───────────┬───────────┬──────────────┘
    │           │           │           │           │
    ▼           ▼           ▼           ▼           ▼
 auth.Mgr   webapi.Client  librespot.Session  audio.Player  mpris.Server
 (PKCE,     (Spotify       (FFI → Rust)        (oto sink)    (D-Bus)
  keyring)   Web API)            │
                                 ▼
                    librespot-ffi (Rust cdylib, librespot 0.8)
                    Spotify Connect session · decode · cache
                    CallbackSink → PCM callback → audio.Player
```

## Key flows

### Transport (play/pause/seek/next/prev)
FFI-first. `app.go` checks `localActive()` (is aria.fm the active Connect device, per the last poll snapshot). If yes → `librespot.Session` Spirc call (~tens of ms). On `ErrSessionNotReady` or if not active → Spotify Web API (`webapi.Client`), which itself retries once on 5xx/429 and handles the "no active device → transfer then retry" race (`playWithRetry`).

### Audio
`librespot-ffi` decodes to s16le stereo @ 44.1 kHz; `CallbackSink::write_bytes` invokes the registered C callback per packet → `pcm.go::pcmTrampoline` copies into a Go slice → `audio.Player.Write` → unbuffered `io.Pipe` → oto pulls at hardware rate. Backpressure flows backward: a full sink blocks the Rust decode thread, pacing playback to wall-clock. Volume is applied as post-buffer oto gain for instant audibility; the cloud-side volume is pinned to 100%.

### Playback state → UI
`emitLoop` polls `/v1/me/player` every 2s, diffs against the last snapshot (`stateChanged`, currently via full JSON marshal), and emits `playback:state` to the frontend + pushes MPRIS state. Track changes additionally refresh the queue out-of-band. Local FFI events (`player:playing/paused`) update MPRIS immediately without waiting for the next poll.

### Session lifecycle
A state machine: `idle → connecting → connected`, with `reconnecting` (backoff schedule `2s/5s/15s/60s`) → `disconnected` on drop. A `reconnectGen` counter invalidates stale in-flight backoff goroutines. On reconnect, a pre-drop snapshot (track URI + position) resumes playback from cached audio. User-initiated restarts (Preferences Apply / Clear Cache) route through `fastRestart` instead of the backoff.

### Auth
OAuth PKCE. `auth.Manager` runs the browser handshake against a local callback server, stores the refresh token in the OS keyring (`go-keyring`), and hands fresh access tokens to `webapi.Client` and `librespot.StartWithToken`.

## Concurrency model

- One `oto.Context` per process (enforced by `sync.Once`).
- `app.App` guards shared state (`lastState`, session fields, device ID, volume timer) with a single `sync.RWMutex`.
- FFI callbacks (`eventTrampoline`, `pcmTrampoline`) run on Rust threads crossed into Go; they must return quickly and hand heavy work to goroutines. The PCM path takes two mutexes per packet today (see performance-analysis B4).
- Background goroutines: `emitLoop`, `autoCheckUpdates`, per-reconnect backoff timers, `resolveAriaDeviceID`, queue refresh.

## Degradation contract

`librespot` is `nil` when the cdylib can't be loaded (dev without `cargo build`); `audio` is `nil` without PulseAudio. Every method in `app.go` guards these so the UI surface shrinks but never crashes.

## Testing strategy

Go unit tests live beside their packages (`*_test.go` — auth/pkce, settings, librespot loader). `cmd/*-smoke` are standalone manual smoke binaries for audio, auth, librespot, and the Web API. Frontend has lint (`bun run lint`) but no automated test suite present. `go test ./...` is run via `task test` (which stages the cdylib first).

## Build & packaging

`Taskfile.yml` orchestrates: `frontend:build` (Bun) → `librespot:stage` (copy cdylib into the Go embed dir) → `go build -tags production`. CI is GitLab (`.gitlab-ci.yml`, trixie base, GTK4/WebKitGTK/soup dev libs). Distribution via AUR (`packaging/aur`, source + `-bin`).
