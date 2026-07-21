# aria.fm — Documentation Index

**Updated:** 2026-07-21

> Primary entry point for contributors. Start here.

## Project Overview

- **Type:** Monolith, multi-language (Go + Rust + React/TS), single repo
- **Primary language:** Go 1.26
- **Architecture:** Electron shell spawns a Go HTTP/WS server (`aria-server`) as a sidecar process. The Go server hosts the `app` surface and serves the React frontend. A Rust cdylib (librespot-ffi, loaded via purego/dlopen) provides the Spotify Connect session and audio decode loop.
- **What it is:** A native Spotify desktop client whose transport commands skip the Web API (FFI-first), so play/pause/seek land in tens of milliseconds.

## Quick reference

| | |
|---|---|
| **Entry point** | `cmd/aria-server/main.go` → Iris HTTP/WS server hosting `app/app.go` |
| **Frontend root** | `frontend/src/App.tsx` |
| **Playback engine** | `librespot-ffi` (Rust cdylib, librespot 0.8) — [separate repo](https://gitlab.com/cmdly/librespot-ffi) |
| **Shared DTOs** | `pkg/types/spotify.go` ↔ `frontend/src/types/spotify.ts` (hand-mirrored) |
| **Transport** | `POST /api/<Method>` (RPC) + `/ws` (WebSocket events) |
| **Build** | `task build` · **Dev:** `task dev` · **Test:** `task test` |

## Documentation

- [Architecture](./architecture.md) — component map, key flows, sidecar pattern
- [Development Guide](./development-guide.md) — setup, build/run/test, conventions
- [Performance Analysis](./performance-analysis.md) — ranked, code-level performance opportunities
- [Source Tree Analysis](./source-tree-analysis.md) — annotated directory tree, entry points, hot paths
- [Motion & Shaders Design](./motion-and-shaders.md) — UX motion language proposal
- [README](../README.md) — user-facing features, install, build
- [AGENTS.md](../AGENTS.md) — agent/contributor working notes

## Getting started

```bash
task librespot:stage          # Fetch prebuilt Rust cdylib
task frontend:install          # bun install
cd electron && npm install     # Electron deps
task dev                       # Build + start everything
```

See the [Development Guide](./development-guide.md) for prerequisites.

## Performance focus

See [performance-analysis.md](./performance-analysis.md) for the ranked list of opportunities and [perf-research-2026-07-13.md](./perf-research-2026-07-13.md) for the latest implementation plan covering artist-page latency and library load times.
