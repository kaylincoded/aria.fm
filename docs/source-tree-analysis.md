# Source Tree Analysis — aria.fm

**Updated:** 2026-09-03 (against v0.7.0)

```
aria.fm/
├── cmd/
│   ├── aria-server/              # ENTRY POINT — main.go wires subsystems, builds the Iris app,
│   │   │                         #   registers App over /api by reflection, serves UI + /ws + /img + /health
│   │   ├── lifecycle.go          #   stdin watchdog (ARIA_SHELL_WATCHDOG), SIGTERM handling
│   │   ├── logging_*.go          #   per-OS log setup
│   │   └── mainthread_darwin.go  #   macOS main-thread pinning for MPNowPlayingInfoCenter
│   └── *-smoke, *-probe          # standalone diagnostics (audio, auth, ffi, librespot, webapi, radio, spclient, keymaster)
├── app/
│   ├── app.go                    # THE SERVICE (~2900 LOC). Every frontend-callable method; session lifecycle FSM;
│   │                             #   emitLoop (2s playback poll); reconnect backoff / fastRestart; MPRIS + Now Playing bridge
│   ├── overview.go               # artist overview via pathfinder (monthly listeners, related artists), store-cached
│   ├── play_recovery.go          # device-race 404 retry during dealer reconnect
│   └── station_cache.go          # 100-track snapshot per radio seed
├── internal/                     # Go subsystems (injected into App from main.go; librespot/audio/store may be nil)
│   ├── audio/                    # Player: io.Pipe-backed Write, post-buffer gain, drain-on-pause
│   │   ├── backend.go            #   sink interface; backend_oto.go (mac/win) · backend_alsa_linux.go (purego ALSA)
│   │   └── eq/                   #   10-band RBJ peaking-biquad cascade on the s16le path, presets, headroom trim
│   ├── auth/                     # OAuth PKCE flow, token store (OS keyring), local callback server on :8888
│   ├── cache/                    # librespot cache root; Usage() for the sidebar readout
│   ├── imgproxy/                 # /img cover-art proxy with an SSRF allowlist
│   ├── library/                  # Liked Songs, saved albums, followed artists (backend-owned paging)
│   ├── librespot/                # FFI binding to the cdylib (purego, no cgo)
│   │   ├── session.go            #   Session handle, Spirc transport, autoplay, lyrics, event trampoline
│   │   ├── pcm.go                #   PCM callback trampoline (realtime audio hot path)
│   │   ├── bindings.go           #   raw FFI symbol binding
│   │   ├── loader*.go            #   locate/dlopen: go:embed'd on linux/darwin (extracted to the cache dir),
│   │   │                         #   exe-adjacent DLL via LoadLibraryEx on windows; ARIA_LIBRESPOT_FFI override only
│   │   └── embedded/             #   staged cdylibs (.gitignored; task librespot:stage)
│   ├── localorigin/              # same-origin guard for /api + /ws
│   ├── lyrics/                   # color-lyrics fetch via spclient
│   ├── mpris/                    # MPRIS D-Bus service (linux; no-op stub elsewhere)
│   ├── nowplaying/               # macOS MPNowPlayingInfoCenter + MPRemoteCommandCenter (stub elsewhere)
│   ├── playback/                 # Connect device gating + play/queue helpers
│   ├── radio/                    # autoplay station resolve + endless paging / dedup
│   ├── search/                   # Web API search
│   ├── settings/                 # settings.json (volume, cache cap, EQ, hotkey hints, auto-update, What's New)
│   ├── store/                    # SQLite metadata cache (modernc, cgo-free) — warm library loads
│   ├── updater/                  # GitLab releases check + minisign-verified self-update; AppImage swap, NSIS relaunch
│   ├── webapi/                   # Spotify Web API client (typed; retry on 5xx/429; request log lines)
│   ├── webui/                    # go:embed of frontend/dist for -tags production
│   ├── whatsnew/                 # "What's New" bullets from docs/releases front-matter
│   └── wshub/                    # WebSocket fan-out hub
├── pkg/types/spotify.go          # Shared DTOs (Track, Album, PlaybackState, …) — mirrored in frontend types
├── frontend/
│   ├── src/
│   │   ├── App.tsx               # ROOT. Nav stack, event subscriptions, playback state, What's New, palette
│   │   ├── pages/                # Library, Search, Album, Artist, Playlist, Station, Lyrics
│   │   ├── components/           # NowPlayingBar, TrackRow, LibraryGrids, Sidebar, QueuePanel, CommandPalette,
│   │   │                         #   PreferencesModal, WhatsNew, ContextMenu, ShaderBackdrop, Toast, …
│   │   ├── lib/
│   │   │   ├── rpc.ts            #   POST /api/<Method> transport (JSON array of positional args)
│   │   │   ├── wsEvents.ts       #   /ws subscription; { event, data } frames; reconnects with backoff
│   │   │   ├── backend.ts        #   typed wrappers over rpc — the hand-written boundary
│   │   │   ├── nav.tsx           #   hand-rolled router (no URL bar)
│   │   │   ├── menus/            #   per-entity context-menu builders (track / album / artist / playlist)
│   │   │   ├── userContext.ts, entityCache.ts, imageCache.ts, librarySet.ts, radioState.ts, libraryFilter.tsx
│   │   │   └── motion.ts, palette.ts, hints.ts, platform.ts, spotifyURL.ts, …
│   │   └── types/spotify.ts      # hand-mirrored DTOs (must match pkg/types/spotify.go); ui.ts for nav routes
│   └── dist/                     # built assets: served from disk in dev, go:embed'd in production
├── electron/
│   ├── main.js                   # spawn sidecar, /health gate, BrowserWindow, IPC window controls, Wayland flags
│   ├── preload.js                # window.ariaShell bridge
│   ├── shell-guard.js            # fail-closed load decision (own sidecar only)
│   ├── sidecar-supervisor.js     # restart policy (attempt ceiling + backoff)
│   ├── sidecar-reclaim.js        # orphan reclaim on :34115
│   ├── sidecar-log.js            # rotated sidecar log file
│   └── package.json              # electron-builder config (AppImage / NSIS / dmg)
├── docs/releases/                # per-tag notes (Go package: releases.go embeds them for whatsnew)
├── packaging/                    # aur/PKGBUILD · rpm/aria-fm.spec (COPR) · flatpak/fm.aria.Client.yml
├── scripts/                      # package-electron.sh, fetch-librespot-ffi.sh, check-asar.sh, sign-release.sh,
│                                 #   bump-aur.sh, publish-aur.sh, publish-copr.sh, release-notes.sh, netcut.sh, …
├── Taskfile.yml                  # dev / build / test / lint / librespot:stage / frontend:*
├── librespot-ffi.version         # pinned prebuilt cdylib release (gitlab.com/cmdly/librespot-ffi)
├── librespot-ffi.sha256          # sha256 of each artifact at that release; the fetch refuses anything else
├── aria-fm-release.pub           # minisign public key the updater verifies against
└── go.mod, .gitlab-ci.yml, .copr/Makefile
```

## Entry points

- **`cmd/aria-server/main.go`** — process entry. Constructs `auth` (×2), `webapi`, `librespot`, `audio`, `cache`, `settings`, `wshub`, injects them into `app.New(...)` (which opens `store`), registers every exported `App` method as `POST /api/<Method>`, mounts `/ws`, `/img`, `/health` and the UI, and listens on `127.0.0.1:34115`. `App.Startup()` then kicks off the librespot session (if signed in), MPRIS / Now Playing, the 2s `emitLoop`, and an auto-update check.
- **`electron/main.js`** — desktop entry. Spawns the sidecar, gates on `/health`, opens the window.
- **`app/app.go`** — every `rpc("Method", args)` from the frontend lands here.
- **`frontend/src/App.tsx`** — UI root; subscribes to `playback:state`, `session:state`, `connect:*`, `player:*`, `radio:*`, `update:available`.
- **librespot-ffi `src/lib.rs`** (separate repo) — the C-ABI surface the Go `librespot` package dlopens.

## Critical hot paths

- **Realtime audio:** cdylib `CallbackSink` → `pcm.go::pcmTrampoline` → `audio/player.go::Write` → `eq` → backend.
- **Playback poll:** `app.go::emitLoop` (2s) → `webapi GetPlaybackState` → diff → `wshub.Broadcast`.
- **Library/album/playlist load:** page effect → `backend.Get*` → `rpc` → `app.go` → `library` / `webapi` (paged in Go, `singleflight` deduped) with `store` for warm loads.
