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
in `librespot-ffi.version`. The fetch refuses any artifact whose sha256 isn't
the one pinned in `librespot-ffi.sha256`.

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

**API credential (aria.fm-hl3n.6).** Every `/api` call and the `/ws` event
socket must carry a per-launch credential; without it the server answers 401.
`task dev` handles this for you: the shell mints one, gives it to the sidecar
it spawns, and hands it to the UI over IPC.

- **Server started by hand, UI in a browser:** the server mints its own and
  prints `open the UI at http://127.0.0.1:34115/#credential=…`. Open that
  link. The credential lives in the fragment (never sent to a server) and moves
  into session storage, so reloads keep working.
- **Server started by hand, Electron attaching to it:** both must hold the same
  credential. Export one in the terminal you start both from. The shell uses a
  well-formed `ARIA_API_CREDENTIAL` from its environment instead of minting:

  ```bash
  export ARIA_API_CREDENTIAL="$(head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n')"
  ```

- **Tooling** (`scripts/probe-surface.sh`, `scripts/signin-proof-run.sh`) mints
  one per run and passes it to every process it starts.

A window without a valid credential shows "This window isn't connected to
aria.fm." instead of the sign-in stage, which couldn't work anyway.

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
go run ./cmd/radio-probe       # autoplay station resolve (also radio-verify, radio-autoplay)
```

`scripts/netcut.sh` blackholes Spotify's AP and API for a fixed window to
watch the app behave during an outage.

## Project conventions

- **Type boundary is hand-mirrored.** Any change to a DTO in `pkg/types/spotify.go` must be reflected by hand in `frontend/src/types/spotify.ts`. No codegen.
- **Frontend-callable methods** are exported methods on `app.App` (`app/app.go`); `cmd/aria-server` routes each as `POST /api/<Method>` with a JSON array of positional args and a trailing `error` → `{ error, code?, status? }`. Wrappers live in `frontend/src/lib/backend.ts` over `lib/rpc.ts`; events arrive via `lib/wsEvents.ts`.
- **Events** are `{ event, data }` frames from `wshub.Broadcast`; add the topic to `App.tsx`'s subscriptions.
- **FFI callbacks must return fast** — they run on Rust threads. Hand heavy work to goroutines.
- **Subsystems may be nil** (`librespot`, `audio`, `store`) — always guard before use.
- **Attribute decisions to bead ids in comments**, never to people.
- **Release notes** go in `docs/releases/<tag>.md` before the tag (format in `docs/releases/README.md`); the README changelog entry is written alongside.
- **Task tracking** uses `bd` (beads), not markdown TODOs (see `AGENTS.md`).

## Common tasks

| Task | Where |
|------|-------|
| Add a Web API endpoint | `internal/webapi/client.go` → expose on `app/app.go` → wrapper in `frontend/src/lib/backend.ts` |
| Add a transport / FFI command | new export in librespot-ffi (separate repo, bump `librespot-ffi.version`, then run `scripts/pin-librespot-ffi.sh` in the same commit) → `internal/librespot/bindings.go` + `session.go` → `app/app.go` |
| Change a DTO | `pkg/types/spotify.go` **and** `frontend/src/types/spotify.ts` |
| Adjust audio behavior | `internal/audio/player.go`, `backend_*.go`, `eq/` |
| Add a context-menu action | `frontend/src/lib/menus/` (shared by rows, heroes, tiles and the palette) |
| Tune playback poll cadence | `app/app.go` `emitLoop` ticker |
| Change shell behavior | `electron/main.js`; keep policy in the pure `sidecar-*.js` / `shell-guard.js` modules with tests |
| Cut a release | `docs/releases/<tag>.md` + README changelog → tag → CI → `scripts/sign-release.sh` (maintainer, offline key) → `bump-aur.sh` / `publish-aur.sh` / `publish-copr.sh` |

## Performance work

[performance-analysis.md](./performance-analysis.md) is the 2026-05-26
audit; [perf-research-2026-07-13.md](./perf-research-2026-07-13.md) the
later plan. Before acting on either, capture a baseline (Go `pprof` for
backend/audio paths; React Profiler for render storms) — the rankings are
structural, not measured.
