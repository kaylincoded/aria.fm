# Development Guide — aria.fm

**Updated:** 2026-10-31 (the native cut-over, aria.fm-i24e)

aria.fm is one Go executable, `cmd/aria.fm`: a native UI (`internal/window`)
drawn with MyGo's `ui` package (github.com/egoist/mygo) calling `app.App` in-process. There is no
webview, no local HTTP server and no Node, Bun or npm anywhere in the build.

## Prerequisites

- **Go** 1.27.3+ (`go.mod`)
- **[go-task](https://taskfile.dev)** — `Taskfile.yml` drives everything below
- **Linux runtime libraries:** GTK 3 (MyGo's window, loaded through purego)
  and `libasound.so.2` (ALSA; PulseAudio/PipeWire are reached through the ALSA
  pulse plugin). macOS and Windows use CoreAudio/WASAPI through oto — nothing to
  install. `go run github.com/egoist/mygo/cmd/mygo doctor` checks the host.
- **Tests on Linux** also need Pango and fontconfig for real text layout
  (CI installs `libpangocairo-1.0-0 libpangoft2-1.0-0 fonts-dejavu-core`).
- **A keyring:** on Linux a Secret Service provider (gnome-keyring / KWallet) —
  the token store fails startup without one.
- **Packaging only:** `makensis` for the Windows installer (`apt install
  nsis`); the macOS dmgs need a Mac with the Developer ID identity.
- A Spotify **Premium** account (Connect/playback requires Premium)

No cgo and no Rust toolchain: the librespot cdylib is fetched prebuilt from
[librespot-ffi](https://gitlab.com/cmdly/librespot-ffi) at the version pinned
in `librespot-ffi.version`. The fetch refuses any artifact whose sha256 isn't
the one pinned in `librespot-ffi.sha256`.

## First-time setup

Nothing to install beyond the prerequisites. `task dev` and `task test` stage
the cdylib themselves, and a fresh worktree made with `wt switch -c` stages it
in its pre-start hook (`.config/wt.toml`). For a bare `go build` or
`go test` in any other checkout, run `task librespot:stage` first (`go:embed`
needs the file present at compile time).

> The app degrades gracefully without a loadable cdylib (the `librespot`
> subsystem is `nil`), so the sign-in flow and UI can be iterated without it —
> but playback won't work.

## Run (development)

```bash
task dev                          # stage cdylib → go build -o build/bin/aria.fm ./cmd/aria.fm → run it
task dev VERSION=v0.7.4           # report that version (previews What's New for an unreleased tag)
go run ./cmd/aria.fm -fixture     # canned data: no account, no network, runs beside the real app
```

`task dev` links the version into `aria.fm/app.version` the same way
`scripts/package-native.sh` does; without `VERSION` it is `0.0.0-dev`. Keep the
leading `v`. The What's New modal fires only when the version differs from
`last_seen_version` in `~/.config/aria.fm/settings.json`; dismissing it writes
that field.

aria.fm holds a single-instance lock: a second launch hands over to the first
and brings it to the front. Quit any other running aria.fm before a dev run:
they share the lock and the Connect device. The `-fixture` mode takes no lock
and opens no device, so it runs beside the real app.

**Where things land at runtime:**

- **Log:** `aria.log` in MyGo's logs directory (`~/.config/aria.fm/logs` on
  Linux, `~/Library/Logs/aria.fm` on macOS), rotated to `aria.log.1` past
  10 MB. Launched without a terminal, the file also takes stdout/stderr, so it
  gets the cdylib's output and Go crash reports, and when stderr was a pipe, a
  file or the journal that still gets a copy. From a terminal, the terminal
  shows the log and the file keeps getting it after the terminal closes.
- **Settings:** `settings.json`, with UI-only prefs (sidebar mode, zoom) in
  `ui.json` beside it. `cutover.json` in the same directory records the
  one-time removal of the Electron releases' Chromium profile (`Cache`,
  `GPUCache`, `Cookies` and the rest, by exact name; `internal/migrate/electron`),
  with what was removed. Delete it to have the next launch look again. A
  `settings.json` that does not load is moved aside to
  `settings.unreadable-<UTC time>.json` beside it, never deleted, and the app
  starts from the defaults and says so.

Useful env vars: `ARIA_LIBRESPOT_FFI` (load a local cdylib instead of the
embedded one, for FFI iteration), `LIBRESPOT_FFI_LIB` (fetch script: stage a
local artifact instead of downloading), `ARIA_SHOTS` (UI tests write their
screenshots to this directory when set), `ARIA_ART_LOG` (the app logs what
its artwork cache holds, drops and loads again, for tuning `artCacheLimit`;
`internal/window/artlog.go`), `ARIA_RIG_LOG` (the app appends its rig log to this
file: every emitted event, narrowed, the transport and settings calls the
window makes, and twice a second what the last frame drew; the live proof
rigs read it, `scripts/live-proof-run.sh`, `internal/window/rig.go`).

### The log

`aria.log` (in the logs directory above) has one line per event, in this
form: time, level, area, message, then fields.

```
2026-12-03 14:05:09.123 WARN  playback  local Pause failed, falling back to Web API  err="device not ready"
```

`ARIA_LOG` sets the level per area, in the shape of Laravel's `LOG_LEVEL`:
an optional default, then `area=level` pairs. The levels are `debug`, `info`,
`warn` and `error`, and the default is `info`. Examples:

```bash
ARIA_LOG=info,playback=debug aria-fm      # playback in detail, the rest as usual
ARIA_LOG=warn,reach=debug,session=debug   # only trouble, except connectivity and sign-in
```

The areas are `app`, `session`, `playback`, `queue`, `radio`, `reach`,
`cache`, `update`, `mpris`, `settings`, `ui`, `art`, `migrate` (the Electron
clean-up), `rig`, `engine`, `webapi`, `nowplaying` and `provider`. A
package's area is declared with `logx.Area` (`internal/logx`), in its
`logarea.go` (`logareas.go` where a package has several; `internal/librespot`
keeps its one in `loader.go`). A spec that
doesn't parse keeps `info` everywhere, and the log says why. Code that
still calls the standard `log` package writes at `info` with no area.

## Build (packages)

```bash
task build                                  # current OS → linux:build / darwin:build / windows:build
scripts/package-native.sh v0.9.0 linux      # tarball + AppImage + .deb under dist/
TARGET_ARCH=aarch64 scripts/package-native.sh v0.9.0 linux   # arm64 cross-build
scripts/package-native.sh v0.9.0 win        # dist/aria-fm-setup-v0.9.0.exe (needs makensis)
scripts/package-native.sh v0.9.0 mac        # on a Mac: signed, notarized dmgs + zips under dist/mac/
```

`package-native.sh` stamps the version into `mygo.json`, links it via
`MYGO_LDFLAGS`, runs `go run github.com/egoist/mygo/cmd/mygo build -platform
...` (output in `dist/native`), then renames the results to the release asset
names the updater and the packaging repos expect. `mygo.json` at the repo root
holds the app's name, slug (`aria-fm`), identifier (`fm.aria.desktop`), icons
and Linux desktop metadata.

- **Every package** carries `LICENSE` and `THIRD-PARTY-NOTICES.txt` as files:
  the script stages both into `resources/`, which mygo ships beside the
  executable (the deb's `/opt/aria-fm`, the Windows install folder) and in the
  macOS bundle's `Contents/Resources`, and copies them into the tarball and
  the AppImage. The notices are also embedded in the executable (`notices.go`
  at the root), which is what Preferences ▸ About opens. They are a committed,
  generated file: after changing a dependency, a font,
  `docs/THEME-CREDITS.md` or the pinned librespot-ffi version, run
  `go test . -run TestNoticesAreCurrent -update`; the same test fails while the
  file is stale.
- **Linux:** the tarball holds `aria-fm`, `aria-fm.desktop`, `aria-fm.png`,
  `fm.aria.Client.metainfo.xml`, `LICENSE` and `THIRD-PARTY-NOTICES.txt`. The
  AppImage is built with appimagetool 1.9.1 and the static type2 runtime, both
  sha256-pinned, so it needs no libfuse2. The `.deb` installs to
  `/opt/aria-fm` with `/usr/bin/aria-fm`.
- **Windows:** MyGo's NSIS installer, per-user into
  `%LOCALAPPDATA%\Programs\aria.fm`, with `librespot_ffi.dll` beside
  `aria.fm.exe`. Unsigned.
- **macOS:** mygo signs with `ARIA_SIGNING_IDENTITY` (the keychain unlocked by
  `scripts/mac-signing-keychain.sh`), then `scripts/mac-notarize.sh` notarizes
  and staples (`ARIA_MAC_OUT`, default `dist/mac`), then
  `scripts/verify-mac-signature.sh` must pass. `ARIA_SKIP_NOTARIZE=1` skips
  notarization, and verification then refuses. The universal app embeds a
  lipo'd dylib. There is no mac CI job; dmgs are cut on a Mac and uploaded by
  hand (see [RELEASING.md](./RELEASING.md)).

## Test & lint

```bash
task test                 # stages cdylib, then go test ./...
go test ./internal/window     # the UI tests alone (~7 min)
task test:race            # go test -race -count=1 -timeout 60m ./... (~30 min)
task lint                 # a pinned golangci-lint, four targets, zero findings (below)
```

Under the race detector `internal/window` alone takes about 28 minutes, so a
`-race` run always carries a `-timeout`: `go test`'s default is 10 minutes a
package, and a run that hits it ends in a goroutine dump and `FAIL` that looks
like a broken test. `go test -race -timeout 60m ./internal/window` for the UI
package by itself. It is not a CI gate.

`task lint` is a CI gate at zero findings (aria.fm-i24e.29): the `lint` job
beside `check` runs the same pinned release and fails the pipeline on any
finding. Both lint four targets, because a file built for one GOOS is seen
only under it (the updater's swap and bundle code, the Windows process
checks): linux/amd64, darwin/amd64, darwin/arm64 and windows/amd64, with
`CGO_ENABLED=0` and an empty `librespot_ffi.dylib` (or `.so`) stand-in for
the loader that is not the host's, as the cross gates use.

`task lint` needs a golangci-lint built with a Go at least as new as the
`go` line in `go.mod` (1.27.3 now), so it does not use an installed one. It
builds

```bash
GOBIN="$PWD/build/tools" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0
```

with the toolchain `go.mod` selects (the first run downloads it and takes a
few minutes; later ones use the build cache), for the host whatever GOOS it
then lints (a `go run` under `GOOS=darwin` builds a binary this machine
cannot execute), and adds nothing to `go.mod`. An installed linter built
with an older Go stops before linting anything: "the Go language version
(go1.26) used to build golangci-lint is lower than the targeted Go version
(1.27.3)", exit 3. v2.14.0 is the first release that lints this module: 2.13
announces Go 1.27 support but its `golang.org/x/tools` (0.49) cannot read
go1.27.3's export data, and every package fails in `typecheck`. When the
`go` line moves to a new Go minor, expect to move this pin with it, in the
Taskfile and `.gitlab-ci.yml` together (`internal/repocheck/lint_test.go`
fails when they differ).

`.golangci.yml` runs the default linters (errcheck, govet, ineffassign,
staticcheck, unused) and excludes nothing. The tree was taken to zero from
157 findings on linux (errcheck 121, staticcheck 28, unused 6, ineffassign
2; 96 of them in test files), plus 11 seen only on darwin or windows. The
conventions that came out of it:

- An error that is right to ignore (a `Close` after reading, a cleanup on a
  path that already failed, a warm-up `load` whose error the reading view
  surfaces) is discarded at the call with `_ =`, or
  `defer func() { _ = f.Close() }()`, so a reader sees it was a decision.
- One that matters (a write, the close of a written file, a save) is
  handled: returned, logged once in the style around it, or surfaced.
- In tests, a setup step whose failure would make the test meaningless
  (`tt.Click`, writing a fixture file) fails it with `t.Fatal`.
- A deliberate staticcheck pattern keeps a `//nolint:staticcheck // reason`
  on its line, and only where changing the code would be worse. There are
  two: oto's deprecated `Player.Reset` (`internal/audio/backend_oto.go`) and
  the windows-only always-true swap check (`internal/updater/updater.go`).

The UI tests in `internal/window` drive the real views against a fixture
`Backend`; many are parity tests against the old interface (see
`internal/window/PARITY.md`). Set `ARIA_SHOTS=/some/dir` to have them write
screenshots for a visual check.

CI's check job adds `go vet ./...` for linux (the whole of vet; `go test` runs
a subset) and the repo gates, all runnable locally:
`scripts/check-librespot-events.sh`, `scripts/check-coverage.sh` (floors in
`scripts/coverage-floors.txt`), `scripts/check-provider-boundary.sh` (the
Spotify-specific line count in `app internal pkg cmd`, which may only go down),
`scripts/proof-gate.sh`, the `*.test.sh`
fixture tests beside them, and the darwin/windows cross gates
(`GOOS=… CGO_ENABLED=0 go build ./...`, then `go vet ./...` for the same
target, which type-checks its test files). `scripts/ci-local.sh` runs the check
job here, in the CI image (needs docker). The pre-push hook also runs
`scripts/check-close-proof.sh` against the issue database, which CI cannot
see: a push stops while any close lacks its proof token.

Manual smoke / probe binaries (run directly):

```bash
go run ./cmd/audio-smoke       # sink output sanity
go run ./cmd/auth-smoke        # OAuth PKCE flow
go run ./cmd/ffi-smoke         # cdylib locate → dlopen → symbols → version pin, no network
go run ./cmd/librespot-smoke   # FFI session bring-up
go run ./cmd/webapi-smoke      # Spotify Web API calls
go run ./cmd/radio-probe       # autoplay station resolve (also radio-verify, radio-autoplay)
go run ./cmd/update-probe      # a self-update run, reported
```

`scripts/netcut.sh` blackholes Spotify's AP and API for a fixed window to
watch the app behave during an outage.

## Project conventions

- **UI work ports, it doesn't design.** `internal/window/PORTING.md` is the rule
  book (geometry, breakpoints, copy and states carried over 1:1);
  `internal/window/PARITY.md` is the ledger, including each deliberate deviation.
- **UI-callable methods** are exported methods on `app.App` (`app/app.go`),
  listed in the `Backend` interface in `internal/window/backend.go`. Calls that may
  block on the network run off the main thread.
- **Events** are typed (`app/events.go`): one struct per kind, each with its
  wire name (`playback:state`) and payload for the rig log. App emits them
  through `app.Emitter`. The window acts on them in `internal/window/listeners.go`,
  one listener per type in `listenAll`, each run on the UI thread. For a new
  event, add its type and `WireEvent` case in `app/events.go`, then its
  listener in `listenAll` (aria.fm-supe.5).
- **DTOs** live in `pkg/types` and are shared by both sides; there is nothing
  to mirror by hand.
- **Provider coupling only shrinks.** Spotify-specific code belongs in
  `aria.fm/provider/spotify`, not here (ADR 0001); the boundary gate counts it.
- **FFI callbacks must return fast** — they run on Rust threads. Hand heavy work to goroutines.
- **Subsystems may be nil** (`librespot`, `audio`, `store`) — always guard before use.
- **Attribute decisions to bead ids in comments**, never to people.
- **Release notes** go in `docs/releases/<tag>.md` before the tag (format in `docs/releases/README.md`).
- **Task tracking** uses `bd` (beads), not markdown TODOs (see `AGENTS.md`).

## Common tasks

| Task | Where |
|------|-------|
| Add a Web API endpoint | `internal/webapi/client.go` → expose on `app/app.go` → add it to `Backend` in `internal/window/backend.go` (and the fixture) |
| Add a transport / FFI command | new export in librespot-ffi (separate repo, bump `librespot-ffi.version`, then run `scripts/pin-librespot-ffi.sh` in the same commit) → `internal/librespot/bindings.go` + `session.go` → `app/app.go` |
| Change a DTO | `pkg/types/` |
| Adjust audio behavior | `internal/audio/player.go`, `backend_*.go`, `eq/` |
| Add a context-menu action | `internal/window/component_menus.go` (shared by rows, heroes, tiles and the palette) |
| Change a theme | `internal/theme/themecatalog.go`, `themederive.go`, `themevalidate.go` ([theming.md](./theming.md)) |
| Tune playback poll cadence | `app/app.go` `emitLoop`, `app/playback_poll.go` |
| Change packaging | `mygo.json`, `scripts/package-native.sh`, `packaging/` |
| Cut a release | `docs/releases/<tag>.md` → tag → CI → `scripts/sign-release.sh` (maintainer, offline key) → `bump-aur.sh` / `publish-aur.sh` / `publish-copr.sh`; full order in [RELEASING.md](./RELEASING.md) |

## Performance work

[performance-analysis.md](./performance-analysis.md) is the 2026-05-26
audit; [perf-research-2026-07-13.md](./perf-research-2026-07-13.md) the
later plan. Both predate the native UI, so their frontend findings describe
the old React app. Before acting on either, capture a baseline (Go `pprof`).
The perf gate was rebuilt in-process (aria.fm-i24e.8): `scripts/perf-harness.sh`
drives `cmd/perf-harness` against the signed-in account; its header says how
to run it and what it compares.
