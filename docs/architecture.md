# Architecture — aria.fm

**Updated:** 2026-12-19 (MyGo 1.0, aria.fm-gt8g; the native cut-over was aria.fm-i24e) · **Pattern:** one Go process: a native UI drawn with MyGo, calling the `app.App` service in-process, with a runtime-loaded Rust playback engine.

## Executive summary

aria.fm is one Go executable, `cmd/aria.fm`. Its whole UI, `internal/window`,
is drawn with MyGo's native `ui` package (`github.com/egoist/mygo`, v1.0.0-beta.20): no webview, no
HTTP server, no WebSocket, no Node or Bun. The UI calls `app.App` methods
directly and receives App's events, typed (`app/events.go`), through an
`app.Emitter` that hands each one to its listener on the window's main
thread (`internal/window/listeners.go`). `App` owns the subsystem handles, runs a
2-second playback poll loop and a reachability watchdog, and drives the
session-lifecycle state machine. Spotify playback itself runs inside a **Rust
cdylib** (librespot 0.8, from the separate `librespot-ffi` repo) loaded at
runtime through `purego`. Audio leaves librespot as raw PCM through a C
callback, crosses into Go, passes the EQ, and is written to a platform sink
(oto on mac/win, a purego ALSA backend on linux). The build is cgo-free on
every platform (purego for the cdylib, ALSA and GTK), so every target
cross-compiles from one Linux host.

Until the cut-over the same backend sat behind an Electron shell and a
React/TypeScript frontend talking to a loopback sidecar (`cmd/aria-server`).
The UI was ported from that TSX 1:1, and the release asset names still follow
the ones electron-builder gave them so installs in the field keep updating.

## At a glance

```mermaid
flowchart TB
    subgraph proc["aria.fm · one Go process"]
        ui["Native UI<br/>internal/window (MyGo ui)"]
        core["app.App<br/>transport · library · playlists<br/>lyrics · radio · settings"]
    end

    lib["librespot 0.8<br/>Rust cdylib, in-process"]
    ap["Spotify access point<br/>audio + Spirc"]
    api["Spotify Web API"]

    ui -->|"method calls"| core
    core -.->|"events, on the UI thread"| ui
    core -->|"purego FFI"| lib
    core -->|"HTTPS"| api
    lib <-->|"TLS"| ap
```

Which path a transport command takes is one decision:

```mermaid
flowchart LR
    cmd(["play · pause · seek<br/>next · prev · volume"]) --> gate{"app.localActive"}
    gate -->|"aria.fm owns playback"| spirc["Spirc command channel<br/>through the FFI shim"]
    gate -->|"a phone or another<br/>client owns it"| web["Spotify Web API<br/>/v1/me/player/*"]
    spirc --> fast(["tens of milliseconds"])
    web --> slow(["a network round-trip"])
```

## Component map

```
┌──────────────────────────────────────────────────────────────────────────┐
│ aria.fm (cmd/aria.fm + internal/window) — one process                     │
│ ┌──────────────────────────────────────────────────────────────────────┐ │
│ │ MyGo window, main thread                                               │ │
│ │   shell.view: sidebar · page stack (nav) · now-playing bar · panels    │ │
│ │   overlays · stages (sign-in / credential) · toasts · palette          │ │
│ │   state is main-thread only; s.update(fn) → win.Update is the way in   │ │
│ └───────▲───────────────────────────────────────────────┬──────────────┘ │
│         │ emitter.Emit → win.Update(fn)                  │ Backend calls   │
│         │ load(...) results → win.Update(fn)             │ off the main    │
│         │                                                │ thread (load,   │
│         │                                                ▼ s.run, s.do)    │
│ ┌───────┴──────────────────────────────────────────────────────────────┐ │
│ │ app.App (app/) — the service                                          │ │
│ │  • UI-callable methods  • emitLoop (2s beat)  • reachLoop             │ │
│ │  • session FSM, reconnect backoff / fastRestart  • radio + stations   │ │
│ │  • MPRIS / Now Playing bridge  • volume + settings persistence        │ │
│ └──┬────────┬─────────┬──────────────┬────────────┬───────┬──────────┬──┘ │
└────┼────────┼─────────┼──────────────┼────────────┼───────┼──────────┼────┘
     ▼        ▼         ▼              ▼            ▼       ▼          ▼
 provider/  webapi   librespot.Session audio.Player store   mpris /   updater,
 spotify    (Web API, (purego → cdylib) (eq → sink) (sqlite) nowplaying imgproxy,
 (PKCE ×2,   retries)       │                                (D-Bus /   settings,
  secrets                   ▼                                MPNowPlaying) cache …
  via sdk host)  librespot-ffi cdylib (Rust, librespot 0.8) — embedded on
                 linux/darwin and extracted to the cache dir, a .dll beside
                 the exe on windows · Spirc transport · autoplay · lyrics ·
                 CallbackSink → PCM callback → audio.Player
```

## Startup (`cmd/aria.fm/main.go`, `bootstrap.go`, `live.go`)

`main` does what must come before MyGo is ready (steps 1 and 2), then
hands `WhenReady` to `bootstrap` (`bootstrap.go`), which runs the rest as
named steps in order: `openLive` (or `openFixture` for `-fixture`),
`showWindow`, `startBackend` (aria.fm-supe.4). Read it to know what runs.

1. `mygo.App.RequestSingleInstanceLock()`: a second launch hands over to the
   first, which comes to the front (`OnSecondInstance`). The `-fixture` mode
   skips the lock and runs beside the real app on canned data, with no
   account or network.

   The lock is MyGo's, and it fails open: the call answers "only instance"
   whenever it cannot take the lock, and MyGo offers nothing to ask
   afterwards whether one is held, so the app cannot log it
   (aria.fm-i24e.33). For a report of two aria.fm windows or two Connect
   devices, these are the ways it happens.
   Read from MyGo v1.0.0-beta.20's `single_instance.go` (with
   `single_instance_unix.go` and `single_instance_windows.go`), which since
   v0.9.2 locks a file rather than a socket (aria.fm-c8do) and since the
   1.0 betas keeps both in a folder only the user can reach (aria.fm-gt8g):

   - The lock is the system's lock on `<12 hex>.lock`, beside the socket
     `<12 hex>.sock` that carries a later launch's command line to the
     holder. On Linux and macOS both live in a folder only the user can
     reach, made with mode 0700 if missing: `mygo` in `$XDG_RUNTIME_DIR`
     when that folder is the user's own and closed to others, else
     `mygo-<uid>` in the temp directory, then in `/tmp`, skipping any whose
     socket path would reach 100 bytes. Where none of them will do (one is
     another user's, a link, or open to others; nothing is writable), MyGo
     logs `mygo: … runs without the single instance lock` and no lock is
     held. Where the lock file cannot be opened or locked, no lock is held
     and nothing is logged.
   - On Windows the files keep their older names, `mygo--1-<12 hex>.lock`
     and `.sock` (`os.Getuid` is -1 there), in the first existing folder of
     `%TEMP%`, its 8.3 short path, `%LocalAppData%` and its short path where
     the socket's path stays under 100 bytes, so a long or non-ASCII user
     name falls back to a short path. Where none will do, MyGo logs
     `mygo: … runs without the single instance lock` and no lock is held.
   - Two launches that do not share that folder do not share a lock: the
     Flatpak and a host package on one machine (the sandbox has its own
     runtime directory), a second Windows session with its own temp folder,
     a launch under `sudo -E` (root does not own the user's
     `$XDG_RUNTIME_DIR`, so it falls through to its own `mygo-0`).
   - A packaged build and a `go build` one have different keys: the app's
     identifier is part of the key only when packaged.
   - An aria.fm built on an older MyGo (v0.9.2 to v0.11.1) locked
     `mygo-<uid>-<12 hex>.lock` directly in that first directory. Where
     that directory is closed to other users (a proper `$XDG_RUNTIME_DIR`),
     a newer launch hands its command line to the older one's socket when it
     answers, and otherwise also takes the older lock and keeps it as
     `oldLock` until it exits, listening on the older socket too, so the two
     exclude each other both ways; if it cannot open the older lock file it
     logs `mygo: an older version of … could run beside this one`. Where
     that directory is shared (`/tmp` with no runtime directory), the newer
     launch does not look there, and an older and a newer aria.fm run side
     by side. One built on MyGo before v0.9.2 takes no lock file: a newer
     launch hands over when it answers on the older socket, in a closed
     directory only, and runs beside it otherwise.
   - On Android and iOS the call takes no lock and answers "only instance":
     the system runs one instance and hands it later launches. aria.fm does
     not ship there.

   What no longer makes two: the lock is held until the process exits, so a
   first instance that does not answer within a second (starting, quitting
   as for a restart or an update, stopped in a debugger) keeps it, and a
   second launch waits for it to exit, logging `mygo: waiting for the other
   instance` after 10 seconds. On a Windows without Unix sockets (before 10
   1803) the lock still holds, but a second launch cannot hand over and
   waits the same way. On Linux, macOS and FreeBSD the holder refuses a
   command line from a process of another user, logging `mygo: refused a
   command line`.

   On Linux, `ls $XDG_RUNTIME_DIR/mygo/*.sock` (or
   `/tmp/mygo-$(id -u)/*.sock` without a runtime directory) shows whether a
   running instance takes command lines; the `.lock` file stays after it
   exits, so its presence says nothing. `aria.log` is shared, so two
   instances show as two `aria.fm: logging to` lines with no `aria.fm
   shutting down` between them.
2. `platform.SetupLogging()` (`internal/platform/applog*.go`) opens `aria.log` in MyGo's logs directory
   (`~/.config/aria.fm/logs` on Linux, `~/Library/Logs/aria.fm` on macOS),
   rotating it to `aria.log.1` at open once it passes 10 MB. With a terminal, the terminal keeps the output and the file gets every
   line and any crash, and goes on getting the lines when the terminal is
   closed. Without one the file takes over fds 1 and 2, which also catches
   the cdylib's own logger and Go crash reports; when stderr went to a pipe,
   a file or the journal, that still gets a copy of the log and any crash.
   On Unix a closed terminal's SIGHUP quits the app as SIGINT and SIGTERM do
   (`internal/platform/hangup_unix.go`), so the quit runs its listeners.
   Before anything else starts, on Windows and Linux, `electron.RetireApp`
   (`internal/migrate/electron`) looks for a 0.8.x Electron aria.fm still running on the
   same config directory, as after its own update or a package upgraded
   under it, asks it to close (its window on Windows; SIGTERM on Linux, to
   the process `SingletonLock` names, which Electron answers by quitting) and
   waits up to 10s for it to exit, so two players are not left on the
   account. It never ends a process.
3. `openLive`: `boot.Open()` (`internal/boot`) builds `app.App`: it registers the Spotify
   provider with the Providers SDK host (`aria.fm/sdk/host`, secrets in
   `internal/secretstore`), opens the librespot session and the audio player
   (either may fail and stay `nil`), resolves the cache root, opens `settings` through `settings.Open`, which
   always returns a store (a `settings.json` that does not load is moved
   aside and the app starts from the defaults, with a toast saying where the
   old file is), and calls `app.New`. If the backend cannot be built at all,
   an error dialog says so and names `aria.log` before the process exits
   (`internal/platform/bootfail.go`). Cover art goes through an in-process
   `imgproxy.Service` (disk cache, provider-declared host allowlist,
   background sweeper).
4. `showWindow`: the window is created (1280×800, min 360×480; on macOS a hidden title bar
   with inset traffic lights) and the app menu is set. Closing it quits,
   except on macOS, where the app stays in the Dock with the player running
   and the Dock icon opens a new window on the same shell (`window.go`). UI preferences
   (sidebar mode, zoom) load from `ui.json` in MyGo's user-data directory,
   beside `settings.json`. That directory was also the Electron releases'
   Chromium profile; the first launch removes what they left, by name, beside
   the main thread, and records it in `cutover.json` so it happens once
   (`internal/migrate/electron/electronprofile.go`). Its `Local Storage` (the sidebar mode and zoom)
   is removed too, not carried over (`aria.fm-i24e.6`). On Windows the same sweep
   takes the Electron sidecar's log, `%LOCALAPPDATA%\aria.fm\logs\aria-server.log`
   and its `.1`, which is outside that directory.
   On Windows the app also reads the uninstall entry of the per-machine
   0.8.x install, which the per-user installer leaves in place, and says
   once that it is still there and where to remove it (`oldinstall.go`).
5. `startBackend`: `a.SetEmitter(&emitter{...})`; on macOS `startNowPlaying` hands the app a
   presenter on MyGo's `NowPlaying` (Control Center's entry and the media
   keys: registered on the main thread, delivered by AppKit's loop, their
   commands calling the same transport methods as MPRIS); then
   `go a.Startup()` (librespot event and PCM callbacks, session start if
   signed in, saved volume and EQ, MPRIS on Linux, `emitLoop`, `reachLoop`,
   auto-update check), then
   `loadLive` seeds session, reachability, cache usage, queue, radio seed
   and the last playback snapshot from goroutines. `OnQuit` runs
   `a.Shutdown`.

   One-shot background work (a fetch whose answer updates the window, a
   retry, a menu or MPRIS command, a reconnect attempt) runs through
   `internal/work`: a panic in it is logged at ERROR with its stack, and the
   app goes on. The long-lived loops (`emitLoop`, `reachLoop`, the pollers)
   and `Startup` are started with a plain `go`: a panic in one ends the app,
   with the crash in `aria.log`, rather than leave a window over a dead loop
   (aria.fm-supe.4).

## UI layer (`internal/window`)

- **Views.** MyGo 1.0 is a reactive UI: a component function runs once, as
  it mounts, and what it shows afterward follows signals read inside
  bindings (a text's function, a style attribute's, `ui.Show`, `ui.For`,
  `ui.DynamicOn`). The Shell keeps its state as plain fields
  (`shellparts.go`), and one revision signal makes them reactive
  (`reactive.go`): every write goes through `s.update` or a handler wrapped
  in `s.act`, both of which bump it, and every binding that reads Shell
  state reads it first, through `bind`, `s.text`, `s.when` and `s.color`.
  Before each bump `housekeep` runs what the v0.11 root ran on every frame.
  Replacing the shim with signals of their own, hot paths first, is
  aria.fm-gt8g.14. Until MyGo 1.0 the UI was immediate-mode, rebuilt every
  frame.
- **Threading.** Everything the view reads belongs to the main thread.
  Anything that may block (every `Backend` call) runs beside it:
  `load(s, key, fn)`, called in a binding, fetches a value once and the
  revision its answer lands in wakes what asked; `s.run` / `s.do` fire an
  action (`do` toasts the failure). Results come back through `s.update`,
  which is the window's `Update` followed by a revision.
- **`Backend`** (`backend.go`) is the interface of every `app.App` method the
  UI calls, with App's own signatures, so the live app satisfies it and the
  fixture and tests stand in for it.
- **Events.** `emitter.Emit` (`listeners.go`) looks each of App's typed
  events up in one table, `listenAll`, by its type (or a player library
  event by name), and runs its listener inside `update`, with a revision
  after it. An event with no listener is logged at debug and dropped.
- **Structure.** `shell.go` is the signed-in layout; `nav.go` the route
  stack; pages register themselves (`registerPage`, `registerPanel`,
  `registerOverlay`) from their own files, each made once and showing
  itself as its state says; `stages.go` draws the signed-out and
  credential-less windows. The theme engine and palettes (`theme*.go`,
  `omarchy.go`), the album-art shader backdrop and frosted panels
  (`shader.go`, `frost.go`, `backdropblur.go`), motion, zoom, shortcuts,
  context menus and the command palette all live in this package. Fonts are
  `go:embed`ed from `internal/window/fonts`.
- **Provenance.** Each surface is a port of a TSX component of the 0.8.x
  app's React frontend, which is not in this tree: it is at tag `v0.8.2`. `internal/window/PORTING.md` is how the port was done, how a view is
  built on MyGo 1.0 and where new code goes; `internal/window/PARITY.md` is
  the per-file parity ledger against the old TSX, including deliberate
  deviations.

## Key flows

### Transport (play/pause/seek/next/prev)
FFI-first. `app.go` checks `localActive()` (is aria.fm the active Connect
device, per the last poll snapshot). If yes → `librespot.Session` Spirc call
(~tens of ms). On `ErrSessionNotReady` or if not active → Spotify Web API
(`webapi.Client`), which retries once on 5xx/429 and handles the "no active
device → transfer then retry" race. A 404 from a player endpoint during a
dealer reconnect is treated as a device race and retried (`play_recovery.go`),
not reported as missing content. In the UI, `playtoggle.go` keeps one
Resume/Pause call in flight and collapses clicks made meanwhile to the latest
intent.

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
`emitLoop` runs every 2s. Between polls it moves the last snapshot on to where
the player on this computer says it is, which costs no request. It polls
`/v1/me/player` when the player reports a change, and otherwise every 30s (15s
while another device plays), because a listener's own Client ID has a quota
(aria.fm-bgo2, `app/poll_pace.go`). It diffs against the last snapshot,
emits `playback:state` and pushes MPRIS / Now Playing state. Track changes
additionally refresh the queue out of band. Local FFI events
(`player:playing` / `player:paused` / `player:stopped`) reach the bar at
once, and for a short window the bar trusts them over the next polls.

### Reachability
`reachLoop` is a second connectivity axis beside the session lifecycle
(`app/reachability.go`): the librespot session can play from read-ahead and
the disk cache through an outage, so failed Web API polls are the timely
signal. It emits `reach:state` only on a change; the UI seeds it at startup.

### Session lifecycle
A state machine: `idle → connecting → connected`, with `reconnecting`
(backoff schedule `2s/5s/15s/60s`) → `disconnected` on drop. A `reconnectGen`
counter invalidates stale in-flight backoff goroutines. On reconnect, a
pre-drop snapshot (track URI + position) resumes playback from cached audio.
User-initiated restarts (Preferences Apply / Clear Cache) and
playback-ended events route through `fastRestart` instead of the backoff.

### Auth
OAuth PKCE, two grants, owned by the Spotify provider module
(`aria.fm/provider/spotify`, its `auth` package): one for the Web API, one
for the librespot session, each a browser handshake against a local callback
listener. Tokens are kept in the provider's secrets, which the SDK host
stores in the OS keyring (`internal/secretstore`, `go-keyring`), and handed
to `webapi.Client` and the librespot session. `app.ConnectSignIn` wires the
provider's sign-in service into App. A Spotify Free account is caught
pre-flight and shown a block screen rather than a mid-session librespot
crash.

### Radio
`internal/radio` resolves a station for any track / album / artist / playlist
through `lrs_get_autoplay_context` and pages the autoplay continuation with
cross-page de-duplication as the queue drains. `app/station_cache.go`
snapshots 100 tracks per seed so a station page is stable on revisit.

### Play log
`internal/history` is the listener's own record of what they played: one row
per finished stream in `history.db`, which lives in the user's data directory
(`$XDG_DATA_HOME/aria.fm` on Linux, the application support directory on
macOS and Windows) and never under the cache root, so "Clear cache" cannot
touch it. `boot.Open()` opens it and hands it to App (`app.ConnectHistory`);
`ARIA_HISTORY=off` records nothing and `ARIA_HISTORY=<file>` keeps the log in
that file, which is what a rig or a development run should use.

The playback poll shows every snapshot to `history.Tracker`
(`app/history.go`), which accumulates listening time while playing, and ends
a play when the track changes, starts over after playing through, or stops
(`blankPlayback`, `freezePlayback`, `Shutdown`). Streams under a second are
not recorded; everything else is, skips included. `settings.History.Off` is
the listener's switch: nothing is recorded while it is set, including the
track that was playing when it was set. Nothing in the play log leaves the
machine.

Stats are read from the log, never stored: `stats.go` has the totals, the top
lists, the clocks and the per-day series for any `Filter` (a range, and
optionally one track, artist or album), and applies the thirty-second rule
(`CountedMs`) when reading, so short streams stay in the log. `period.go` is a
calendar week, month or year on the listener's clock, and `recap.go` answers
what a summary of one asks beyond the totals: what was played for the first
time, how streams ended and where they were started from, and how long the
listening ran in one sitting. Days and periods are cut in Go, in the
listener's time zone; SQLite only knows the process's.

`browse.go` pages through the log newest first (`Find`), by a cursor of start
time and row id so plays that share a start are never lost between pages, and
narrows a page by text matched against track, artist and album names with
case and accents folded. `export.go` writes the whole log as JSON Lines under
a versioned header, or as CSV for a spreadsheet, and `Import` reads the JSON
Lines back: checked whole before anything is stored, and adding only the plays
the log does not have, so a history can move between machines. A provider's
own export format is not read here.

The UI reads stats through App, never the store: `App.StatsOverview`
(`app/stats.go`) answers the Stats page's Overview with one
`history.Overview` (totals beside the range before, the top of each list,
the clocks and the days). The stats are readable while recording is switched
off, and `app.ErrNoHistory` says no log is connected at all.
`App.StatsRecents` pages through the plays themselves, newest first, with
what each of their days came to, and `App.RemoveFromHistory` takes one play
out of aria.fm's copy (`history.Recents`, `history.Delete`).

The Recents tab (`internal/window/page_stats_recents.go`) reads that feed a
page at a time as its end comes into view, lists the plays that count, and
reads everything again after a play is removed.

`App.StatsRecap` is one week, month or year in one call (`history.Recap`):
its totals beside those of the range it is compared with
(`history.Period.Compared`: the whole period before for one that is over, as
much of it as has passed for one still running), what was played for the
first time, the top of each list, and every day of it. The Recap tab
(`internal/window/page_stats_recap.go`) draws it.

The Stats page (`internal/window/page_stats.go`) draws that one answer and
asks again on each visit, so a play recorded meanwhile is counted. The
fixture answers from a real play log held in memory
(`internal/window/fixture_stats.go`), so tests and `-fixture` run the same
queries the live app does.

### Self-update
`internal/updater` checks the GitLab releases API, picks the asset for this
platform and architecture, and verifies its minisign signature against
`aria-fm-release.pub` before applying. Linux replaces the running binary in place, or, under an AppImage, the
image file (effective on next launch). `$APPIMAGE` names that file only when
the running executable is inside `$APPDIR`, the runtime's mount
(`internal/updater/appimage.go`): a program started from another AppImage
inherits both variables, and that program's file is never replaced. An
AppImage moved or renamed while it runs is refused with an
`AppImageMovedError` saying so, since nothing tells the process where it went;
an install that cannot locate its own executable is reported as one that
can't update itself. macOS swaps the whole `.app` from the release zip;
Windows downloads and launches the NSIS installer. "Restart now" is MyGo's
`App.Relaunch`, and under an AppImage it quits and starts the updated image
file instead (`internal/platform/relaunch.go`).

## Concurrency model

- MyGo's main thread owns all UI state; other goroutines reach it only
  through `s.update`, which hands the change to `win.Update` and bumps the
  UI's revision after it.
- One audio context per process (enforced by `sync.Once`).
- `app.App` guards shared state (`lastState`, session fields, device ID,
  volume timer) with a single `sync.RWMutex`.
- FFI callbacks (`eventTrampoline`, `pcmTrampoline`) run on Rust threads
  crossed into Go; they must return quickly and hand heavy work to goroutines.
- Background goroutines: `emitLoop`, `reachLoop`, `autoCheckUpdates`,
  per-reconnect backoff timers, queue refresh, radio top-up, the imgproxy
  sweeper, the UI's 30-second cache-usage refresh, and every `load` / `run`.

## Degradation contract

`librespot` is `nil` when the cdylib can't be loaded; `audio` is `nil` when
no device opens; `store` is `nil` when `metadata.db` can't be opened. Every
method in `app.go` guards these so the UI surface shrinks but never crashes.

## Testing strategy

Go tests live beside their packages; `go test ./...` at the root runs them
all (`task test` stages the cdylib first). `internal/window` carries the bulk:
layout tests that draw real frames through MyGo's `ui.Tester` and a harness
(`harness_test.go`; each frame moves the tester's clock 16 ms, and every
test fails on a view that reads state it will not follow; set
`ARIA_SHOTS=<dir>` to write PNGs of what they draw),
end-to-end tests against a fake backend, and parity tests against the old
TSX behavior. They take about 7 minutes, and on Linux they need Pango and
fontconfig for real text layout (CI installs `libpangocairo-1.0-0`,
`libpangoft2-1.0-0` and `fonts-dejavu-core`). The `cmd/*-smoke` and
`cmd/*-probe` programs are manual diagnostics. CI also runs the behavior
gates listed in `AGENTS.md` and cross-compiles darwin amd64/arm64 and windows
amd64.

## Build & packaging

```mermaid
flowchart LR
    ffi["librespot-ffi cdylib<br/>pinned in librespot-ffi.version"] --> build
    src["cmd/aria.fm + app + internal"] --> build["mygo build<br/>(scripts/package-native.sh)"]

    build --> tar["tar.gz"]
    build --> appimage["AppImage"]
    build --> deb[".deb"]
    build --> nsis["NSIS .exe"]
    build --> dmg["dmg + zip<br/>(signed, notarized)"]

    tar --> aur["AUR"]
    tar --> copr["RPM · COPR"]
    tar --> flatpak["Flatpak"]
    deb --> apt["aria.fm/apt"]
```

`task dev` stages the cdylib, builds `build/bin/aria.fm` from `./cmd/aria.fm`
and runs it (`task dev VERSION=v0.7.4` links a version in). Releases are
built by `scripts/package-native.sh [VERSION] [linux|mac|win]`, which stamps
the version into `mygo.json` (name `aria.fm`, slug `aria-fm`, identifier
`fm.aria.desktop`, out `dist/native`), links `aria.fm/app.version`, runs
`mygo build`, and renames the outputs to the release asset names:

- **linux**: `aria-fm-<tag>-linux-<x86_64|aarch64>.tar.gz`,
  `aria.fm-<ver>[-arm64].AppImage` (appimagetool and the static type2
  runtime, both sha256-pinned; no libfuse2 needed), and
  `aria-fm_<ver>_<amd64|arm64>.deb` (installs `/opt/aria-fm`,
  `/usr/bin/aria-fm`; finished by `cmd/finish-deb`, which adds the
  postinst, the desktop entry's keys, `Section: sound`, a `Homepage` and the
  copyright file). `TARGET_ARCH=aarch64` cross-builds.
- **win**: `aria-fm-setup-<tag>.exe`, MyGo's NSIS installer (needs
  `makensis`), a per-user install under `%LOCALAPPDATA%\Programs\aria.fm`,
  with `librespot_ffi.dll` beside `aria.fm.exe`. Unsigned.
- **mac** (on a Mac only): `dist/mac/aria-fm-<tag>-mac-{arm64,universal}.{dmg,zip}`,
  signed with the Developer ID, notarized and stapled by
  `scripts/mac-notarize.sh`, then checked by `scripts/verify-mac-signature.sh`.
  The universal app embeds a lipo'd dylib.

A release-tag build refuses to run from a commit other than the one the
remote tag points at. CI is GitLab (`.gitlab-ci.yml`: check → build →
release; `build`, `build:linux-arm64` and `build:windows` run on
`golang:1.27-trixie` plus nsis, each uploading to the generic package
registry). There is no mac CI job: the dmgs are cut on a Mac and uploaded by
hand. Distribution: AUR `aria-fm-bin`, COPR `cmdly/aria-fm`, apt, a Flatpak
manifest on `org.gnome.Platform`, a Homebrew cask, and the release assets;
see `packaging/README.md` and `docs/RELEASING.md`. Releases are signed with
minisign (`aria-fm-release.pub`); the updater verifies before applying.
