# Development Guide — aria.fm

**Generated:** 2026-05-26

## Prerequisites

- **Go** 1.26.3+
- **Rust** toolchain (cargo) — to build the librespot FFI cdylib
- **Bun** — frontend package manager / dev server (`frontend/`)
- **Wails v3 CLI** — `wails3` (alpha)
- **Linux system libs** — GTK4, WebKitGTK, libsoup dev packages (see `.gitlab-ci.yml` for the canonical trixie set)
- **PulseAudio** (or PipeWire-pulse) for audio output
- A Spotify **Premium** account (Connect/playback requires Premium)

## First-time setup

```bash
# 1. Build the Rust FFI cdylib
cd librespot-ffi && cargo build --release && cd ..

# 2. Stage the cdylib into the Go embed dir
task librespot:stage     # copies target/release/liblibrespot_ffi.so → internal/librespot/embedded/

# 3. Install frontend deps
task frontend:install     # bun install (in frontend/)
```

> The app degrades gracefully without the cdylib (librespot subsystem becomes `nil`) so the sign-in flow / UI can be iterated without the Rust build — but playback won't work.

## Run (development)

```bash
task dev          # wails3 dev — hot-reloads Go + frontend
# or, frontend only:
task frontend:dev # bun run dev
```

## Build (production)

```bash
task build        # current OS; dispatches to {OS}:build
# linux:build = frontend:build → librespot:stage → go build -tags production -ldflags="-s -w" -o build/bin/aria .
```

## Test & lint

```bash
task test          # stages cdylib, then go test ./...
task lint          # golangci-lint run ./...
task frontend:lint # bun run lint
```

Manual smoke binaries (run directly):

```bash
go run ./cmd/audio-smoke       # oto output sanity
go run ./cmd/auth-smoke        # OAuth PKCE flow
go run ./cmd/librespot-smoke   # FFI session bring-up
go run ./cmd/webapi-smoke      # Spotify Web API calls
```

## Project conventions

- **Type boundary is hand-mirrored.** Any change to a DTO in `pkg/types/spotify.go` must be reflected by hand in `frontend/src/types/spotify.ts`. Nothing relies on reflection/codegen.
- **Frontend-callable methods** live on `app.App` (`app/app.go`) and are invoked via `Call.ByName("aria.fm/app.App.Method", …)`; the wrappers are in `frontend/src/lib/backend.ts`.
- **FFI callbacks must return fast** — they run on Rust threads. Hand heavy work to goroutines.
- **Subsystems may be nil** (`librespot`, `audio`) — always guard before use.
- **Task tracking** uses `bd` (beads), not markdown TODOs (see `AGENTS.md`).

## Common tasks

| Task | Where |
|------|-------|
| Add a Web API endpoint | `internal/webapi/client.go` + expose on `app/app.go` + wrapper in `frontend/src/lib/backend.ts` |
| Add a transport command | `internal/librespot/session.go` (FFI) + `librespot-ffi/src/lib.rs` (Rust) + `app/app.go` |
| Change a DTO | `pkg/types/spotify.go` **and** `frontend/src/types/spotify.ts` |
| Adjust audio behavior | `internal/audio/player.go` + `librespot-ffi/src/callback_sink.rs` |
| Tune playback poll cadence | `app/app.go` `emitLoop` ticker |

## Performance work

See [performance-analysis.md](./performance-analysis.md) for ranked, code-level opportunities. Before acting on any item, capture a baseline (Go `pprof` for backend/audio paths; React Profiler for page-load render storms) — the rankings are structural, not measured.
