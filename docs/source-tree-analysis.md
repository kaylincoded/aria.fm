# Source Tree Analysis — aria.fm

**Updated:** 2026-07-21

```
aria.fm/
├── cmd/
│   └── aria-server/main.go              # ENTRY POINT — Iris HTTP/WS server on 127.0.0.1:34115.
│                                        #   Constructs subsystems, creates App, serves frontend + API
├── app/
│   └── app.go                           # SERVICE LAYER (~2700 LOC). All frontend-callable methods;
│                                        #   session lifecycle state machine; emitLoop (2s playback poll);
│                                        #   MPRIS/macOS Now Playing bridge; reconnect backoff
│   ├── overview.go                      # Artist overview (pathfinder, singleflight-deduped)
│   ├── dj.go                            # BYODJ companion daemon lifecycle
│   └── dialogue.go                      # DJ dialogue trace store binding
├── internal/                            # Go subsystems (injected into App; several may be nil)
│   ├── audio/player.go                  # oto sink. io.Pipe-backed Write; SetVolume (post-buffer gain)
│   ├── auth/                            # OAuth PKCE flow, token store (OS keyring), local callback server
│   │   ├── auth.go, pkce.go, callback.go, store.go
│   ├── cache/cache.go                   # Resolves librespot cache root; Usage() walks audio dir
│   ├── imgproxy/                        # Cover-art proxy with SSRF allowlist + on-disk cache
│   ├── librespot/                       # FFI binding to external Rust cdylib (via purego, no cgo)
│   │   ├── session.go                   #   Session handle, Spirc transport methods, event trampoline
│   │   ├── pcm.go                       #   PCM callback trampoline (realtime audio hot path)
│   │   ├── bindings.go                  #   raw FFI symbol binding via purego
│   │   ├── loader*.go                   #   cdylib locate/dlopen (embed vs dev paths)
│   ├── localorigin/                     # CSRF/DNS-rebinding origin guard for /api + /ws
│   ├── lyrics/                          # color-lyrics fetch via spclient
│   ├── mpris/server.go                  # MPRIS D-Bus service (Linux — media keys, lockscreen, volume)
│   ├── nowplaying/                      # macOS Now Playing (MPNowPlayingInfoCenter + media keys)
│   ├── playback/                        # Connect device gating, play/queue helpers
│   ├── radio/                           # Endless radio station resolver + autoplay pagination
│   ├── search/                          # Web API search
│   ├── settings/settings.go             # settings.json store (volume, cache cap, auto-update)
│   ├── store/                           # SQLite metadata cache (pure-Go, no cgo, WAL mode)
│   │   ├── entities.go                  #   read-through cache for artists/albums/tracks/playlists
│   │   └── migrations/                  #   embedded SQL migrations
│   ├── updater/updater.go               # GitLab releases check + minisign-verified self-update
│   ├── webapi/client.go                 # Spotify Web API client. All catalog/library/playback endpoints
│   ├── webui/                           # Frontend asset serving (go:embed in production, disk in dev)
│   └── wshub/                           # WebSocket fan-out hub — pushes events to the UI
├── pkg/types/spotify.go                 # Shared DTOs (Track, Album, PlaybackState, ...)
│                                        #   hand-mirrored in frontend/src/types/spotify.ts
├── frontend/
│   ├── src/
│   │   ├── App.tsx                      # ROOT. Event subscriptions, playback state, keyboard shortcuts
│   │   ├── pages/                       # AlbumPage, PlaylistPage, ArtistPage, LibraryPage,
│   │   │                                #   SearchPage, StationPage, StationsPage, LyricsPage
│   │   ├── components/                  # NowPlayingBar, TrackRow, Sidebar, ContextMenu,
│   │   │                                #   PreferencesModal, QueuePanel, CommandPalette, ...
│   │   ├── lib/                         # backend.ts (typed RPC wrappers), rpc.ts (HTTP transport),
│   │   │                                #   wsEvents.ts (WebSocket events), nav.tsx (stack router),
│   │   │                                #   librarySet.ts, entityCache.ts, imageCache.ts, ...
│   │   └── types/spotify.ts             # hand-mirrored DTOs (must match pkg/types/spotify.go)
│   └── dist/                            # built assets, go:embed'd into the binary (production)
├── electron/                            # Electron shell
│   ├── main.js                          #   Sidecar spawn + watchdog, BrowserWindow, IPC, packaging
│   ├── preload.js                       #   contextBridge for window controls
│   ├── shell-guard.js                   #   Port-squatting prevention
│   └── sidecar-reclaim.js               #   Orphan sidecar cleanup on restart
├── packaging/aur/                       # AUR PKGBUILD (+ -bin)
├── scripts/                             # fetch-librespot-ffi.sh, package-electron.sh
├── Taskfile.yml                         # build/dev/test/lint tasks
├── go.mod                               # Go module + dependencies
├── librespot-ffi.version                # Pinned cdylib version (v0.1.3)
└── .gitlab-ci.yml                       # CI pipeline
```

## Entry points

- **`cmd/aria-server/main.go`** — process entry. Constructs `auth`, `webapi`, `librespot`, `audio`, `cache`, `settings`, injects them into `app.New(...)`, creates the Iris HTTP/WS server on `127.0.0.1:34115`, sets up the `wshub.Hub` as the Emitter, and serves the frontend + API.
- **`app/app.go`** — every `POST /api/<Method>` from the frontend lands here via reflective dispatch.
- **`frontend/src/App.tsx`** — UI root; subscribes to WebSocket events (`playback:state`, `session:state`, `connect:*`, `update:available`, `radio:*`).
- **`electron/main.js`** — Electron main process; spawns the sidecar, polls `/health`, creates the `BrowserWindow`.

## Critical hot paths

- **Realtime audio:** `librespot-ffi CallbackSink` → `pcm.go::pcmTrampoline` → `audio/player.go::Write` → oto.
- **Playback poll:** `app.go::emitLoop` (2s) → `webapi GetPlaybackState` → diff → `wshub` emit.
- **Library/album/playlist load:** frontend page effect → `backend.Get*` → `rpc("Method")` → `POST /api/<Method>` → `app.go` → `webapi/client.go`.
- **Image proxy:** frontend `<img src="/img?u=...">` → `imgproxy` fetch → disk cache → response.
