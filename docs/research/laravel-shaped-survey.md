# Laravel-shaped aria.fm: survey

Bead aria.fm-supe.1, for epic aria.fm-supe. The baseline is main a66bdce (2026-11-16).

The epic copies the structure of Laravel for Go into aria.fm. It does not add the framework as a dependency (aria.fm-brsm explains why). The structure means: one services struct per app, everything that runs listed in a single bootstrap, typed events with registered listeners, named recurring jobs, one error-report hook, and slog with a log level per area.

This note records what the code holds today and proposes the shape of the code each later bead builds. It changes no code.

## The headline

The epic was filed with the 133 package-level variables as its main target. They are not the problem. They are mostly constants, and the state that matters sits in two oversized structs, plus an event bus that passes strings and untyped payloads:

| Seam | Today | Why it hurts |
|---|---|---|
| `shell` (cmd/aria.fm/shell.go) | 55 fields: the backend, artwork, the relaunch hook, prefs and the rig probe; session, playback, queue and radio state; about 20 open/closed flags for the UI; values that last one frame | Services, app state and UI state are mixed in one struct, so nothing tells you who owns a field or which thread may write it |
| `app.App` (app/app.go) | 63 fields under one `sync.RWMutex`, locked at 66 sites: playback, queue, radio, reach, session, volume and reconnect | One lock covers unrelated state, and a reader can't tell which fields go together |
| Events | `Emitter.Emit(event string, data any)`; 26 event names; `live.go` switches on 12 of them | The payload has no type, a typo compiles, and the other 14 names are dropped without a trace |
| Wiring | `main`'s `WhenReady` closure, about 75 lines, builds the backend, shell, rig, relaunch, prefs, notices, MPRIS, Now Playing, the emitter, startup and live loading | Nothing lists what runs, so the only way to find out is to read the whole closure |
| Logging | 33 `log.*` calls in cmd/aria.fm and 132 in app/; one `slog.Default` | No levels and no areas: you can't turn up playback without the rest |
| Goroutines | cmd/aria.fm: 10 `background(...)` calls and 5 bare `go func`, 2 of them `time.Tick` loops; app/: 36 goroutines and 3 ticker loops | Panics are not recovered or reported, and the 30-second cache `time.Tick` in `loadLive` never stops |

## The package-level variables (all 133)

Classified from the declarations and every write site (`grep` for `=`, `[...] =` and `append` outside the declaration):

| Class | Count (approx.) | Examples | Plan |
|---|---|---|---|
| Constants written as `var`: easing curves, animations, text sizes, colors, regexps, tables, sentinel errors | ~85 | `motion.go`, `textsize.go`, `theme.go` `ariaTokens`, `themederive.go`, `searchKinds`, `errElectronRunning` | Keep |
| Fixtures (the `--fixture` app and tests) | ~25 | `fixture*.go` | Keep. Moved by aria.fm-supe.8 if fixtures get their own package |
| Lines inside the shader source string (not Go variables) | 9 | `shader.go` `Time`, `Audio`, `ColorA`… | Not variables |
| Registries filled in `init` | 5 | `pages`, `panels`, `overlays`, `overlayOrder`, `libraryTabs` | Keep. This is Laravel's "a file registers itself" pattern, and they are only read after `init` |
| UI-thread caches | 5 | `strokedIcons`, `monograms`, `prefsLabelFloors`, `signInLight`/`signInLightKey`; `fontsOnce` | Keep, documented as UI-thread only. Moving them buys nothing |
| UI state that crosses pages | 1 | `focusTrack` (album.go: the palette sets it, the album page reads it once) | Move into the navigation state (aria.fm-supe.3) |
| Test seams (a func var that tests swap) | 9 | `background`, `artAfter`, `accelerated`, `fieldPaint`, `fieldAccelerated`, `openNotices`, `profileHeldOpen`, `machineUninstallEntry`, `failureLog` | Move to `services` (aria.fm-supe.3) so tests swap a field and not a global. Swapping a global stops tests from running in parallel |

So about 10 variables move and the rest stay. aria.fm-supe.3's real work is splitting `shell` and `App`, not chasing globals.

## Proposed shape

### Services (aria.fm-supe.3)

Laravel's rule is that services are built once, safe across goroutines, and hold no values that belong to one request, event or frame. In aria.fm that splits `shell` into three parts:

```go
// services: built once in bootstrap, read-only after; safe from any goroutine.
type services struct {
	backend    Backend
	art        *artwork
	prefs      *uiPrefs
	relaunch   func()
	rig        *rigProbe
	clock      func() time.Time
	background func(func())            // today's package var
	after      func(time.Duration, func()) // today's artAfter
	report     func(error)              // aria.fm-supe.4
}

// shell: the window's state, written only on the UI thread (update).
type shell struct {
	svc      *services
	session  sessionState  // acct, conn, wasSignedIn, epoch, profileAsked, avatarWarmed
	playback playbackState // st, queued, radioOn/radioSeed, pendingPlay*, playTog, wheel*
	chrome   chromeState   // sidebarMode, *Open flags, confirmSignOut, creditsFor, newPlaylist*
	frame    frameState    // now, frame, asker, lights*, stripOn, barNow, spacePressed, …
	nav      nav
	// caches: cache, pageStates, gutters, lib, toasts, menu
}
```

The split is mechanical: one group per commit, with field access rewritten as `s.playback.queued` and so on. Each group's doc comment names the thread that writes it. `frameState` is reset every frame, and its type makes that visible.

`app.App` gets the same treatment, by area: `playbackState`, `queueState`, `radioState`, `reachState`, `sessionState` and `volumeState`, each with its own lock where the 66 lock sites allow. That is the riskiest slice of the epic. It needs a race run on app/ before and after (`task test:race`, or `go test -race -timeout 30m ./app/...`); the race run over all of cmd/aria.fm takes over an hour.

**As built (aria.fm-supe.3):** `shell` and `App` each embed one struct per owner, with the doc comments above. Go 1.27 allows promoted fields in struct literals, so `s.st`, `a.lastState` and the 90 `&App{...}` test literals read as they did.

- `shell` (`cmd/aria.fm/shellparts.go`) embeds `shellServices`, `sessionView`, `playingView`, `contentView`, `chromeView` and `frameView`.
- `App` (`app/appstate.go`) keeps its dependencies as direct fields under headings, then `mu`, then `accountState`, `volumeState`, `playbackTrack`, `queueTrack`, `radioTrack`, `sessionTrack` and `reachTrack`.
- `focusTrack` moved onto `contentView`.

Two things were deferred:
- **App's lock.** `mu` still guards every part that says "Guarded by mu". Giving each area its own lock waits until a measurement shows contention, because it is the riskiest change here and grouping already shows who owns what.
- **The test-seam variables.** `background`, `artAfter` and the rest move with the test harness (aria.fm-supe.7), which is what needs them per instance.

### Bootstrap and errors (aria.fm-supe.4)

`main` shrinks to: parse the arguments, take the single-instance lock, set up logging, then `bootstrap(args)`. `bootstrap.go` lists, in order:

- the services
- the listeners (aria.fm-supe.5)
- the ticks (aria.fm-supe.6)
- the quit hooks: `a.Shutdown`, the Now Playing teardown and the profile sweep

`services.report(err)` is the one place errors go. It logs with an area and, under the rig, writes to the rig log. `services.background` recovers a panic and reports it instead of letting it take the process down. The 3 bare `go func`s that aren't tick loops and app/'s 36 goroutines either move to it or get a comment saying why not. hangup_unix.go's signal loop is one that legitimately stays.

### Events (aria.fm-supe.5)

Replace `Emit(string, any)` with typed events from one package that both sides import:

```go
type PlaybackState struct{ Snapshot *types.PlaybackState }
type PlayerChanged struct{ Playing bool; URI string } // player:paused|playing|stopped
type RadioStarted  struct{ Seed string }
// … one struct per name in today's 26

type Listener[E any] func(ctx context.Context, e E) error
```

The 12 cases in `live.go` become 12 listeners registered in bootstrap. Each listener runs on the UI thread through `update`, as the `emitter` does today. The rig log and the event capture (`withEventCapture`) become one listener for every event, which keeps the string names in the rig log. The other 14 event names each get a decision recorded in the bead: either a listener that should exist, or "no UI consumer", which is then logged at debug and not silently dropped.

**As built (aria.fm-supe.5):** `app/events.go` has one type per event, and `Emitter.Emit(Event)` replaces `Emit(string, any)`. Each type keeps its wire name and payload (`EventName`, `Payload`), so the rig log and the sign-in capture record exactly what they did, and `WireEvent` maps a recorded pair back to its type. The player library's pass-through events are one type, `PlayerReported`, keyed by name.

The window's `listenAll` (`cmd/aria.fm/listeners.go`) is the list. The rig log and the event capture stay as decorators around the emitter rather than listeners, because they must see every event, in order, before the window does.

The 12 player-library names with no window listener are App's own business, and the window hears the outcome from the event App emits after: `player:unavailable`, `player:track-changed`, `player:other`, `player:end-of-track`, `connect:session-disconnected`, `connect:playing`, `connect:initialized`, `connect:ended`, `connect:discovery-started`, `connect:discovery-stopped`, `connect:credentials` and `connect:credentials-stored`. Each is logged at debug as "no window listener", not dropped silently.

### Ticks (aria.fm-supe.6)

The cache readout (every 30s), the rig sampler, and app/'s 3 ticker loops (the reach poll, the playback poll and the volume persist timer still need checking) become declared ticks:

```go
type tick struct {
	name        string
	every       time.Duration
	jitter      time.Duration
	immediately bool
	run         func(ctx context.Context) error
}
```

Each tick has a name, never overlaps itself, logs under `tick=<name>` and stops on quit, which today's `time.Tick` never does. Tests run a tick by name and don't wait for the timer.

**As built (aria.fm-supe.6):** `internal/tick` runs each repeating job, declared as `tick.Tick{Name, Every, Immediately, Run}`. Runs never overlap, the job stops when its context ends, and the log says when it starts and stops. The four jobs are `emitLoop` (2s), `reachLoop` (1s), the window's `cache readout` (30s) and the rig's `rig sample`. The window's two stop on quit through a context `bootstrap` cancels in `OnQuit`; before this they ran until the process ended.

Jitter is left out because nothing needs it yet. The tests still call `pollPlayback` and `evaluateReach` directly, which is the "run a tick by name" the plan asked for. imgproxy's sweeper is outside the epic's scope (`internal/`) and keeps its own loop.

### Logging (aria.fm-supe.2)

Keep applog's per-platform file and pipe behavior, and put a slog handler in front of it. `ARIA_LOG=info,playback=debug,reach=debug` sets a level per area, in the shape of Laravel's `LOG_LEVEL`. Areas come from the package, plus an explicit `area` attribute for cmd/aria.fm until aria.fm-supe.8 splits it. `failureLog`'s quiet logger becomes a handler option and not a `log.Printf` wrapper.

### Test harness (aria.fm-supe.7)

The `newShell(newFixture(), update)` plus `loadFixture` pair and the `harness_test.go` helpers become `newTestApp(t, opts...)`. It builds through the same `bootstrap` with fakes on `services`: the backend, the clock, `background`, `after` and `report`. Because `services` replaces the swapped globals, tests can use `t.Parallel()`.

### Package split (aria.fm-supe.8)

Decide once 2 through 7 land. Today's split points: pages (registered in `init`, one file each), the theme (`theme*.go`, about 10 files with no UI-thread state), shaders, fixtures, and the Electron migration (`electron*.go`, `oldinstall*.go`, which can go after the last 0.8.x upgrade path). Leaving `package main` mostly means exporting `shell`'s methods or passing a narrow interface. That is the cost aria.fm-supe.8 has to weigh.

## Changes to the epic

- Scope is cmd/aria.fm **and app/**. app/ has 132 of the 165 log calls, 36 goroutines and the 63-field `App`.
- aria.fm-supe.3 is now "split `shell` and `App` by ownership" and no longer "retire globals". About 10 variables move.
- aria.fm-supe.3's `App` slice needs a `-race` run on app/ before and after.
