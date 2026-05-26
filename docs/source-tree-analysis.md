# Source Tree Analysis — aria.fm

**Generated:** 2026-05-26

```
aria.fm/
├── main.go                       # ENTRY POINT — wires subsystems, creates Wails app + window, registers App service
├── app/
│   └── app.go                    # Wails SERVICE LAYER (~1800 LOC). All frontend-callable methods; session lifecycle
│                                 #   state machine; emitLoop (2s playback poll); MPRIS bridge; reconnect backoff
├── internal/                     # Go subsystems (injected into App from main.go; several may be nil)
│   ├── audio/player.go           # oto sink. io.Pipe-backed Write; SetVolume (post-buffer gain); Drain on pause  ⚠ perf B5
│   ├── auth/                     # OAuth PKCE flow, token store (OS keyring), local callback server
│   │   ├── auth.go, pkce.go, callback.go, store.go, defaults.go
│   ├── cache/cache.go            # Resolves librespot cache root; Usage() walks audio dir for sidebar readout    ⚠ perf B3
│   ├── librespot/                # FFI binding to the Rust cdylib (via purego, no cgo)
│   │   ├── session.go            # Session handle, Spirc transport methods, event trampoline
│   │   ├── pcm.go                # PCM callback trampoline (realtime audio hot path)                             ⚠ perf B4
│   │   ├── bindings.go           # raw FFI symbol binding
│   │   ├── loader*.go            # cdylib locate/dlopen (embedded vs dev paths)
│   ├── lyrics/                   # lyrics parsing helpers
│   ├── mpris/server.go           # MPRIS D-Bus service (media keys, lockscreen, volume slider)
│   ├── nowplaying/, playback/, library/, search/, settings/, updater/
│   │   └── settings/settings.go  # settings.json store (volume, cache cap, auto-update)
│   │   └── updater/updater.go    # GitLab releases check + self-update (disabled on managed installs)
│   └── webapi/client.go          # Spotify Web API client (~1000 LOC). All catalog/library/playback endpoints   ⚠ perf B1,B2,B6
├── pkg/types/spotify.go          # Shared DTOs (Track, Album, PlaybackState, …) — mirrored in frontend types
├── librespot-ffi/                # RUST cdylib
│   └── src/
│       ├── lib.rs                # FFI surface (lrs_init, lrs_start_with_token, transport, get_lyrics)
│       ├── playback.rs           # librespot Player wiring
│       ├── callback_sink.rs      # Sink impl → C callback per PCM packet; realtime pacing fallback
│       └── events.rs             # event emitter → Go trampoline
├── frontend/
│   ├── src/
│   │   ├── App.tsx               # ROOT. Event subscriptions, playback state, 30s cache poll                     ⚠ perf F3 callbacks
│   │   ├── pages/                # AlbumPage, PlaylistPage, ArtistPage, LibraryPage, SearchPage, LyricsPage       ⚠ perf F1,F5,F6,F7
│   │   ├── components/           # NowPlayingBar, TrackRow, LibraryGrids, Sidebar, ContextMenu, PreferencesModal  ⚠ perf F3,F4,F7
│   │   ├── lib/                  # backend.ts (Wails wrappers) + caches:
│   │   │   ├── userContext.ts    #   saved tracks/albums/artists; paged loaders                                  ⚠ perf F2
│   │   │   ├── entityCache.ts    #   warm-queue for album/artist prefetch (batched)
│   │   │   ├── imageCache.ts     #   blob-URL LRU                                                                ⚠ perf F8
│   │   │   ├── idbCache.ts, librarySet.ts, nav.tsx, contextMenu.tsx, playlistOps.tsx
│   │   └── types/spotify.ts      # hand-mirrored DTOs (must match pkg/types/spotify.go)
│   └── dist/                     # built assets, //go:embed'd into the binary
├── cmd/                          # standalone smoke binaries (audio-smoke, auth-smoke, librespot-smoke, webapi-smoke)
├── packaging/aur/                # AUR PKGBUILD (+ -bin)
├── scripts/                      # package-linux.sh, AUR version-bump helper
├── Taskfile.yml                  # build/dev/test/lint tasks
├── wails.json, go.mod, .gitlab-ci.yml
```

## Entry points

- **`main.go`** — process entry. Constructs `auth`, `webapi`, `librespot`, `audio`, `cache`, `settings`, injects them into `app.New(...)`, registers the `App` service with Wails, and starts the window. `App.Startup()` then kicks off the librespot session (if signed in), MPRIS, the 2s `emitLoop`, and an auto-update check.
- **`app/app.go`** — every `Call.ByName("aria.fm/app.App.Method", …)` from the frontend lands here.
- **`frontend/src/App.tsx`** — UI root; subscribes to Wails events (`playback:state`, `queue:state`, `session:state`, `connect:*`, `volume:local`, `update:available`).
- **`librespot-ffi/src/lib.rs`** — the C-ABI surface the Go `librespot` package dlopens.

## Critical hot paths (see performance-analysis.md)

- **Realtime audio:** `callback_sink.rs::write_bytes` → `pcm.go::pcmTrampoline` → `audio/player.go::Write` → oto.
- **Playback poll:** `app.go::emitLoop` (2s) → `webapi GetPlaybackState` → `stateChanged` → emit.
- **Library/album/playlist load:** frontend page effect → `backend.Get*Tracks` → `app.go` → `webapi/client.go`.
