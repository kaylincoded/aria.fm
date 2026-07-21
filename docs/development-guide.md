# Development Guide — aria.fm

**Updated:** 2026-07-21

## Prerequisites

- **Go** 1.26.3+
- **Bun** — frontend package manager / build tool (`frontend/`)
- **Node/npm** — Electron shell (`electron/`)
- **PulseAudio** (or PipeWire-pulse) on Linux for audio output
- A Spotify **Premium** account (Connect/playback requires Premium)

## First-time setup

```bash
# 1. Fetch the pinned prebuilt librespot-ffi cdylib into the Go embed dir
task librespot:stage     # scripts/fetch-librespot-ffi.sh → internal/librespot/embedded/

# 2. Install frontend deps
task frontend:install     # bun install (in frontend/)

# 3. Install Electron shell deps
cd electron && npm install && cd ..
```

> The app degrades gracefully without the cdylib (librespot subsystem becomes `nil`) so the sign-in flow / UI can be iterated without the Rust build — but playback won't work.

## Run (development)

```bash
task dev          # frontend build + dev go build + Electron shell (spawns aria-server sidecar)
# or, manually:
# scripts/fetch-librespot-ffi.sh
# cd frontend && bun install && bun run build && cd ..
# go build -o build/bin/aria-server ./cmd/aria-server
# cd electron && npm start

# A dev (non -tags production) aria-server serves frontend/dist from disk —
# rebuild the frontend and restart the app to pick up UI changes.
```

For frontend-only work, the Vite dev server runs on port 9246:

```bash
task frontend:dev     # bun run dev (in frontend/)
```

## Build (production)

```bash
task build             # current OS; dispatches to {OS}:build
# linux:build = frontend:build → librespot:stage → go build -tags production ...
# darwin:build, windows:build work similarly
```

A `-tags production` build `go:embed`s the frontend into the binary, producing a single self-contained sidecar. The librespot cdylib is similarly embedded and extracted at runtime.

## Package

```bash
cd electron && npm run dist[:linux|mac|win]
```

Uses electron-builder 26. Produces AppImage + tarball (Linux), DMG (macOS), NSIS installer (Windows).

## Test & lint

```bash
task test          # stages cdylib, then go test ./...
task lint          # golangci-lint run ./...
task frontend:lint # bun run lint
```

## Project conventions

- **Type boundary is hand-mirrored.** Any change to a DTO in `pkg/types/spotify.go` must be reflected by hand in `frontend/src/types/spotify.ts`. Nothing relies on reflection or codegen.
- **Frontend-callable methods** live on `app.App` (`app/app.go`) and are invoked via `POST /api/<MethodName>` with JSON positional args. The typed wrappers are in `frontend/src/lib/backend.ts` and route through `frontend/src/lib/rpc.ts`.
- **Events** stream from the Go server to the frontend over a WebSocket at `/ws`. The frontend subscribes via `frontend/src/lib/wsEvents.ts` (topic-based pub/sub).
- **FFI callbacks must return fast** — they run on Rust threads. Hand heavy work to goroutines.
- **Subsystems may be nil** (`librespot`, `audio`) — always guard before use.
- **Task tracking** uses `bd` (beads), not markdown TODOs (see `AGENTS.md`).

## Common tasks

| Task | Where |
|------|-------|
| Add a Web API endpoint | `internal/webapi/client.go` + expose on `app/app.go` + wrapper in `frontend/src/lib/backend.ts` |
| Add a transport command | `internal/librespot/session.go` (FFI) + upstream `librespot-ffi` crate (Rust) + `app/app.go` |
| Change a DTO | `pkg/types/spotify.go` **and** `frontend/src/types/spotify.ts` |
| Adjust audio behavior | `internal/audio/player.go` |
| Add a UI page | New file in `frontend/src/pages/` + register route in `frontend/src/lib/nav.tsx` |
| Add a UI component | New file in `frontend/src/components/` |
| Tune playback poll cadence | `app/app.go` `emitLoop` ticker |

## Performance work

See [performance-analysis.md](./performance-analysis.md) for ranked, code-level opportunities and [perf-research-2026-07-13.md](./perf-research-2026-07-13.md) for the latest implementation plan. Before acting on any item, capture a baseline — the rankings are structural, not measured.
