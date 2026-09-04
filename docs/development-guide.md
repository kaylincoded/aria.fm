# Development Guide — aria.fm

**Updated:** 2026-09-03 (against v0.7.0)

## Prerequisites

- **Go** 1.26.3+
- **[go-task](https://taskfile.dev)** — `Taskfile.yml` drives everything below
- **Bun** — frontend package manager / bundler (`frontend/`)
- **Node/npm** — Electron shell (`electron/`)
- **Audio:** on Linux, `libasound.so.2` (ALSA; PulseAudio/PipeWire are reached through the ALSA pulse plugin). macOS/Windows use CoreAudio/WASAPI through oto — nothing to install.
- **A keyring:** on Linux a Secret Service provider (gnome-keyring / kwallet) — the token store fails startup without one.
- A Spotify **Premium** account (Connect/playback requires Premium)

No Rust toolchain: the librespot cdylib is fetched prebuilt from
[librespot-ffi](https://gitlab.com/cmdly/librespot-ffi) at the version pinned
in `librespot-ffi.version`.

## First-time setup

```bash
task frontend:install        # bun install (frontend/)
(cd electron && npm install)
```

`task dev`, `task build` and `task test` stage the cdylib themselves; for a
bare `go build` run `task librespot:stage` first (`go:embed` needs the file
present at compile time).

> The app degrades gracefully without the cdylib (the `librespot` subsystem is
> `nil`) so the sign-in flow / UI can be iterated without it — but playback
> won't work.

## Run (development)

```bash
task dev          # frontend build → cdylib stage → dev go build → Electron shell (spawns aria-server)
task frontend:dev # vite dev server only; point it at a running sidecar with VITE_ARIA_API_BASE=http://127.0.0.1:34115
```

A dev (non `-tags production`) `aria-server` serves `frontend/dist` from
disk — rebuild the frontend (`task frontend:build`) and restart to pick up
UI changes. The shell will also attach to a sidecar you started yourself
(`go run ./cmd/aria-server` from the repo root) if one is already listening
on `:34115`; in a packaged build it refuses to (shell-guard).

Useful env vars: `ARIA_SERVER_BIN` (shell: sidecar path),
`ARIA_LIBRESPOT_FFI` (sidecar: local cdylib override, for FFI iteration),
`LIBRESPOT_FFI_LIB` (fetch script: stage a local artifact instead of
downloading).

## Build (production)

```bash
task build                       # current OS; dispatches to linux:build / darwin:build / windows:build
scripts/package-electron.sh      # production sidecar + electron-builder → AppImage + tarball (also: mac | win)
```

`linux:build` = `frontend:build` → `librespot:stage` → `go build -tags
production -ldflags="-s -w" -o build/bin/aria-server ./cmd/aria-server`.
`windows:build` adds `-H windowsgui` and copies `librespot_ffi.dll` beside
the exe (windows loads it exe-adjacent rather than embedding).

## Test & lint

```bash
task test                 # stages cdylib, then go test ./...
task lint                 # golangci-lint run ./...
task frontend:lint        # eslint, zero warnings
(cd electron && npm test) # node --test over the shell's pure modules
```

Manual smoke / probe binaries (run directly):

```bash
go run ./cmd/audio-smoke       # sink output sanity
go run ./cmd/auth-smoke        # OAuth PKCE flow
go run ./cmd/librespot-smoke   # FFI session bring-up
go run ./cmd/webapi-smoke      # Spotify Web API calls
go run ./cmd/phone-link-probe  # phone (QR) sign-in against a real phone, no Electron
go run ./cmd/radio-probe       # autoplay station resolve (also radio-verify, radio-autoplay)
```

`scripts/netcut.sh` blackholes Spotify's AP and API for a fixed window to
watch the app behave during an outage.

## Project conventions

- **Type boundary is hand-mirrored.** Any change to a DTO in `pkg/types/spotify.go` must be reflected by hand in `frontend/src/types/spotify.ts`. No codegen.
- **Frontend-callable methods** are exported methods on `app.App` (`app/app.go`); `cmd/aria-server` routes each as `POST /api/<Method>` with a JSON array of positional args and a trailing `error` → `{ error, code?, status? }`. Wrappers live in `frontend/src/lib/backend.ts` over `lib/rpc.ts`; events arrive via `lib/wsEvents.ts`.
- **Events** are `{ event, data }` frames from `wshub.Broadcast`; add the topic to `App.tsx`'s subscriptions. A new event also needs a snapshot getter (`GetSessionState`, `GetSignInState`): the hub has no replay, so the frontend fetches the current value on mount and on link recovery, and a frame dropped for a slow client (`wshub` drops on a full buffer) must not leave the UI in a state the backend never held. Prefer one snapshot event over several deltas for the same reason.
- **FFI callbacks must return fast** — they run on Rust threads. Hand heavy work to goroutines.
- **Subsystems may be nil** (`librespot`, `audio`, `store`) — always guard before use.
- **Attribute decisions to bead ids in comments**, never to people.
- **Release notes** go in `docs/releases/<tag>.md` before the tag (format in `docs/releases/README.md`); the README changelog entry is written alongside.
- **Task tracking** uses `bd` (beads), not markdown TODOs (see `AGENTS.md`).

## Common tasks

| Task | Where |
|------|-------|
| Add a Web API endpoint | `internal/webapi/client.go` → expose on `app/app.go` → wrapper in `frontend/src/lib/backend.ts` |
| Add an RPC | exported method on `app.App` (any `app/*.go`) — live at `POST /api/<Name>` with no wiring; `excludedMethods` in `cmd/aria-server/main.go` hides lifecycle methods; wrapper in `frontend/src/lib/backend.ts`; route case in `cmd/aria-server/main_test.go` |
| Change the sign-in stage | `app/signin.go` (snapshot, phase derivation, `SignIn`/`CancelSignIn`/`GetSignInState`/`OpenURL`), `app/signin_phone.go` (`StartPhoneLink`/`StopPhoneLink`/`RotatePhoneLink`), `internal/auth/phone.go` (LAN listener) **and** `frontend/src/types/ui.ts` (`SignInState` is hand-mirrored; `TestSignInStateJSONKeys` pins the keys) |
| Add a transport / FFI command | new export in librespot-ffi (separate repo, bump `librespot-ffi.version`) → `internal/librespot/bindings.go` + `session.go` → `app/app.go` |
| Change a DTO | `pkg/types/spotify.go` **and** `frontend/src/types/spotify.ts` |
| Adjust audio behavior | `internal/audio/player.go`, `backend_*.go`, `eq/` |
| Add a context-menu action | `frontend/src/lib/menus/` (shared by rows, heroes, tiles and the palette) |
| Tune playback poll cadence | `app/app.go` `emitLoop` ticker |
| Change shell behaviour | `electron/main.js`; keep policy in the pure `sidecar-*.js` / `shell-guard.js` modules with tests |
| Cut a release | `docs/releases/<tag>.md` + README changelog → tag → CI → `scripts/sign-release.sh` (maintainer, offline key) → `bump-aur.sh` / `publish-aur.sh` / `publish-copr.sh` |

## Performance work

[performance-analysis.md](./performance-analysis.md) is the 2026-05-26
audit; [perf-research-2026-07-13.md](./perf-research-2026-07-13.md) the
later plan. Before acting on either, capture a baseline (Go `pprof` for
backend/audio paths; React Profiler for render storms) — the rankings are
structural, not measured.
