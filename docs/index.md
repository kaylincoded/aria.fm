# aria.fm — Documentation Index

**Generated:** 2026-05-26 · **Scan level:** exhaustive

> Primary entry point for AI-assisted development. Start here.

## Project Overview

- **Type:** Monolith, multi-language (Go + Rust + React/TS), single repo
- **Primary language:** Go 1.26
- **Architecture:** Wails v3 desktop app — Go service layer ↔ React WebView, with a runtime-loaded Rust (librespot) playback engine via purego/dlopen
- **What it is:** A native Spotify desktop client whose transport commands skip the Web API (FFI-first), so play/pause/seek land in tens of milliseconds

## Quick reference

| | |
|---|---|
| **Entry point** | `main.go` → `app/app.go` (Wails service layer) |
| **Frontend root** | `frontend/src/App.tsx` |
| **Playback engine** | `librespot-ffi/` (Rust cdylib, librespot 0.8) |
| **Shared DTOs** | `pkg/types/spotify.go` ↔ `frontend/src/types/spotify.ts` (hand-mirrored) |
| **Build** | `task build` · **Dev:** `task dev` · **Test:** `task test` |

## Generated documentation

- [Project Overview](./project-overview.md) — purpose, stack, design decisions
- [Architecture](./architecture.md) — component map, key flows, concurrency model
- [Source Tree Analysis](./source-tree-analysis.md) — annotated directory tree, entry points, hot paths
- [Development Guide](./development-guide.md) — setup, build/run/test, conventions
- **[Performance Analysis](./performance-analysis.md) — ⭐ ranked, code-level performance opportunities**

## Existing documentation

- [README.md](../README.md) — user-facing highlights, install, status
- [AGENTS.md](../AGENTS.md) — agent/contributor working notes
- `docs/adr/` — architecture decision records (directory present)

## Getting started

```bash
cd librespot-ffi && cargo build --release && cd ..
task librespot:stage
task frontend:install
task dev
```

See the [Development Guide](./development-guide.md) for prerequisites and the graceful-degradation notes (the UI comes up even without the cdylib).

## Performance focus

This documentation pass was run with a performance lens. The headline finding is a **compounding pair**: a backend N+1 (album pagination re-fetches the whole album every page — `app/app.go:1249`) amplified by a frontend eager-pagination cascade (`AlbumPage.tsx:111`, `PlaylistPage.tsx:144`). See [performance-analysis.md](./performance-analysis.md) for the full ranked list and suggested sequencing.
