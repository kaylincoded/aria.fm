# Source Tree Analysis — aria.fm

**Updated:** 2026-12-03 (the package split, aria.fm-supe.8)

```
aria.fm/
├── cmd/
│   ├── aria.fm/                  # ENTRY POINT — main() and bootstrap: what starts, in order (aria.fm-supe.8)
│   │   ├── main.go               #   arguments, single-instance lock, logging, the Electron hand-over, then MyGo
│   │   └── bootstrap.go          #   the steps once MyGo is ready: open the backend and shell, show the window, start
│   ├── finish-deb/               # finishes mygo's deb: postinst, desktop keys, control fields, copyright file
│   ├── perf-harness/             # the in-process perf gate (scripts/perf-harness.sh)
│   ├── signin-proof/             # the C-2 sign-in recording rig's Go half (keyring presence, redaction, verdict)
│   └── *-smoke, *-probe, radio-*  # standalone diagnostics: audio, auth, ffi, librespot, webapi, credits, frost,
│                                 #   keymaster(-webapi), spclient, update, autoplay-session, radio-autoplay/-probe/-verify
├── app/                          # THE SERVICE. app.go: App, Emitter, startup/shutdown, emitLoop (2s poll), transport
│   ├── session.go                #   session lifecycle FSM, reconnect backoff, fastRestart
│   ├── reachability.go           #   reachLoop: Web API reachability as a second connectivity axis
│   ├── library.go, catalog.go, queue.go, radio.go, autoplay.go, overview.go, preferences.go, updates.go, …
│   ├── librespot_events.go       #   FFI event → topic mapping (player:*, connect:*)
│   ├── mpris_bridge.go, mpris_state.go   # MPRIS / Now Playing state
│   ├── play_recovery.go          #   device-race 404 retry during dealer reconnect
│   └── station_cache.go          #   100-track snapshot per radio seed
├── internal/                     # Go subsystems (injected into App; librespot/audio/store may be nil)
│   ├── boot/                     # boot.Open: provider registry, librespot, audio, cache, settings, imgproxy → app.New
│   ├── repocheck/                # tests only: checks over the repository's own files (docs, gofmt, product name, …)
│   ├── audio/                    # Player: io.Pipe-backed Write, post-buffer gain, drain-on-pause
│   │   ├── backend.go            #   sink interface; backend_oto.go (mac/win) · backend_alsa_linux.go (purego ALSA)
│   │   └── eq/                   #   10-band RBJ peaking-biquad cascade on the s16le path, presets, headroom trim
│   ├── cache/                    # cache root and layout; Usage() for the sidebar readout
│   ├── imgproxy/                 # cover-art disk cache with a provider-declared host allowlist, frost images, sweeper
│   ├── librespot/                # FFI binding to the cdylib (purego, no cgo)
│   │   ├── session.go            #   Session handle, Spirc transport, autoplay, lyrics, event trampoline
│   │   ├── pcm.go                #   PCM callback trampoline (realtime audio hot path)
│   │   ├── bindings.go           #   raw FFI symbol binding
│   │   ├── loader*.go            #   go:embed'd on linux/darwin (extracted to the cache dir), exe-adjacent DLL on
│   │   │                         #   windows; ARIA_LIBRESPOT_FFI is the only override
│   │   └── embedded/             #   staged cdylibs (.gitignored; scripts/fetch-librespot-ffi.sh)
│   ├── mpris/                    # MPRIS D-Bus service (linux; no-op stub elsewhere)
│   ├── nowplaying/               # what macOS Now Playing shows and when (pure Go; the system side is MyGo's, in internal/window)
│   ├── radio/                    # autoplay station resolve + endless paging / dedup
│   ├── secretstore/              # OS keyring for provider secrets (go-keyring)
│   ├── settings/                 # settings.json (volume, cache cap, EQ, playback, auto-update, What's New)
│   ├── signinproof/              # the sign-in rig's redaction and verdict logic
│   ├── migrate/electron/         # one-time hand-over from 0.8.x: ask a running Electron app to close, sweep its profile
│   ├── platform/                 # before and around the window: args, aria.log (rotated at 10 MB, per-OS terminal
│   │                             #   detection), program name, SIGHUP quit, relaunch, app menu, boot-failure dialog
│   ├── store/                    # SQLite metadata cache (modernc, cgo-free) — warm library loads; migrations/
│   ├── theme/                    # color system: tokens, catalog, derive, validate (draws nothing); testdata/themeschema/
│   ├── updater/                  # GitLab releases check, release manifest, minisign verify; AppImage/binary swap,
│   │                             #   .app swap on macOS, NSIS installer on windows
│   ├── upstream/                 # time spent waiting on remote services
│   ├── window/                   # the native UI: the shell, its pages and panels, the fixture and UI tests
│   │   ├── open.go, live.go      #   the startup steps bootstrap runs; loadLive (startup seeds)
│   │   ├── listeners.go          #   App's typed events → the window, one listener per event type
│   │   ├── backend.go            #   Backend: every app.App method the UI calls (the live app, the fixture and tests satisfy it)
│   │   ├── shell.go, nav.go      #   signed-in layout, route stack, run/do (backend calls off the main thread)
│   │   ├── load.go, libset.go    #   fetch-once values that redraw when they land; saved / followed state
│   │   ├── state.go, bar.go      #   now-playing state and the bar
│   │   ├── stages.go, signout.go #   signed-out / credential-less windows, account-blocked prompt
│   │   ├── album.go, artist.go, playlist.go, station.go, library*.go, search*.go, lyrics.go, queue.go, …
│   │   │                         #   one file per page or panel, each registering itself (registerPage / Panel / Overlay)
│   │   ├── themepref.go, themefade.go, omarchy.go #   picking and applying a theme (the engine is internal/theme)
│   │   ├── shader.go, frost.go, backdropblur.go, hero*.go, motion.go, zoom.go, …
│   │   ├── uiprefs.go            #   ui.json: sidebar mode, zoom, notices already shown
│   │   ├── oldinstall*.go        #   name a per-machine 0.8.x Windows install left behind
│   │   ├── nowplaying*.go        #   macOS Now Playing and media keys on MyGo's NowPlaying (internal/nowplaying decides)
│   │   ├── fixture*.go           #   canned data for -fixture and the tests
│   │   ├── *_test.go             #   harness_test.go draws real frames (ARIA_SHOTS=<dir> saves PNGs); e2e and parity tests
│   │   ├── icons_gen.go          #   generated lucide glyphs (tools/icons.txt → genicons.py)
│   │   ├── fonts/                #   Creato Display + Louis George Café, go:embed'ed, with their licenses
│   │   ├── testdata/             #   vibrant/: palette-extraction fixtures (themeschema/ is in internal/theme/testdata)
│   │   ├── tools/                #   genicons.py and the parity_*.py checkers
│   │   ├── PORTING.md            #   how the TSX was ported and where new UI code goes
│   │   └── PARITY.md             #   per-file parity ledger against the deleted TSX, deliberate deviations included
│   ├── webapi/                   # Spotify Web API client (typed; retry on 5xx/429; credits, lyrics)
│   └── whatsnew/                 # "What's New" bullets from docs/releases front matter
├── pkg/types/spotify.go          # shared DTOs (Track, Album, PlaybackState, …)
├── docs/
│   ├── releases/                 # per-tag notes (Go package: releases.go embeds them for whatsnew)
│   ├── adr/                      # 0001-providers-sdk.md
│   └── …                         # architecture, theming, motion, RELEASING, development guide; verification/,
│                                 #   planning-artifacts/, research/ are historical records
├── packaging/                    # aur/ (PKGBUILD, .SRCINFO) · rpm/aria-fm.spec (COPR) · flatpak/ (manifest, .desktop,
│                                 #   metainfo) · homebrew/aria-fm.rb · icon/ (png, icns) · screenshots/ · README.md
├── scripts/                      # package-native.sh, fetch-librespot-ffi.sh, pin-librespot-ffi.sh, the CI gates,
│                                 #   release (release-manifest, release-notes, sign-release, verify-release-signatures,
│                                 #   bump-aur, publish-aur/apt/copr), mac signing (mac-notarize,
│                                 #   mac-signing-keychain, verify-mac-signature), ci-local, install-hooks, c4/, …
├── mygo.json                     # app description for `mygo build`: name, slug aria-fm, identifier, icons, main ./cmd/aria.fm
├── Taskfile.yml                  # dev / build / test / lint / librespot:stage
├── librespot-ffi.version         # pinned prebuilt cdylib release (gitlab.com/cmdly/librespot-ffi)
├── librespot-ffi.sha256          # sha256 of each artifact at that release; the fetch refuses anything else
├── aria-fm-release.pub           # minisign public key the updater verifies against
├── .config/wt.toml               # worktree pre-start hook: stages the cdylib
├── .githooks/pre-push            # bd hooks, then scripts/ci-local.sh
├── resources/                    # empty in git: package-native.sh stages LICENSE and the notices here for mygo to ship
├── notices.go, THIRD-PARTY-NOTICES.txt   # the generated notices, embedded for Preferences ▸ About
└── go.mod, go.sum, .gitlab-ci.yml, .golangci.yml, .copr/Makefile, .gitlab/issue_templates/, README.md, AGENTS.md, LICENSE
```

The Spotify provider (`aria.fm/provider/spotify`, including the OAuth PKCE
`auth` package) and the Providers SDK (`aria.fm/sdk`) are separate Go modules
required from `go.mod`, not directories in this tree.

## Entry points

- **`cmd/aria.fm/main.go`** — process entry. Takes the single-instance lock,
  sets up logging and fonts, and in `WhenReady` calls `boot.Open()`
  (`internal/boot`), which registers the Spotify provider with the SDK host, opens
  `librespot`, `audio`, `cache` and `settings`, and calls `app.New(...)`
  (which opens `store`). It then creates the window, installs the `emitter`,
  starts `App.Startup()` (librespot session if signed in, MPRIS / Now
  Playing, `emitLoop`, `reachLoop`, an auto-update check) and seeds the UI
  with `loadLive`.
- **`app/app.go`** — every `Backend` call from the UI lands on an `App`
  method here or in a sibling file.
- **`internal/window/shell.go`** — UI root: `shell.view` draws the signed-in
  layout, or a stage when signed out.
- **librespot-ffi `src/lib.rs`** (separate repo) — the C-ABI surface the Go
  `librespot` package dlopens.

## Critical hot paths

- **Realtime audio:** cdylib `CallbackSink` → `pcm.go::pcmTrampoline` → `audio/player.go::Write` → `eq` → backend.
- **Playback poll:** `app.go::emitLoop` (2s) → `webapi GetPlaybackState` → diff → `emitter.Emit("playback:state")` → `win.Update`.
- **Library/album/playlist load:** page `load(s, key, …)` → `Backend.Get*` (off the main thread) → `app` → `webapi` (paged in Go, `singleflight` deduped) with `store` for warm loads → redraw.
