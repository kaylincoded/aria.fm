# aria.fm — Documentation Index

**Updated:** 2026-09-03 (against v0.7.0). First generated 2026-05-26 by a BMAD
document-project pass, in the Wails era; the Wails-specific content has been
rewritten, and `performance-analysis.md` is kept as a dated snapshot.

> Primary entry point for AI-assisted development. Start here.

## Project overview

- **Type:** Monolith, multi-language (Go + React/TS, plus a prebuilt Rust cdylib), single repo
- **Primary language:** Go 1.26
- **Architecture:** Electron (Chromium) shell that spawns and supervises a Go sidecar (`aria-server`: Iris HTTP/WS on `127.0.0.1:34115`). The sidecar hosts the `app.App` service, serves the React UI, and runs librespot in-process through a purego-loaded Rust cdylib (no cgo anywhere).
- **What it is:** A native Spotify desktop client whose transport commands skip the Web API (FFI-first), so play/pause/seek land in tens of milliseconds

## Quick reference

| | |
|---|---|
| **Entry point** | `cmd/aria-server/main.go` → `app/app.go` (the service; every exported method is `POST /api/<Method>`) |
| **Shell** | `electron/main.js` (sidecar spawn, `/health` gate, shell-guard, supervisor, log capture) |
| **Frontend root** | `frontend/src/App.tsx`; transport in `lib/rpc.ts` + `lib/wsEvents.ts`, typed wrappers in `lib/backend.ts` |
| **Playback engine** | [gitlab.com/cmdly/librespot-ffi](https://gitlab.com/cmdly/librespot-ffi) (Rust cdylib, librespot 0.8), pinned in `librespot-ffi.version`, fetched prebuilt and `go:embed`'d |
| **Shared DTOs** | `pkg/types/spotify.go` ↔ `frontend/src/types/spotify.ts` (hand-mirrored) |
| **Build** | `task build` · **Dev:** `task dev` · **Test:** `task test` · **Lint:** `task lint` |

## Documentation

- [Project Overview](./project-overview.md) — purpose, stack, design decisions
- [Architecture](./architecture.md) — component map, key flows, concurrency model
- [Source Tree Analysis](./source-tree-analysis.md) — annotated directory tree, entry points, hot paths
- [Development Guide](./development-guide.md) — setup, build/run/test, conventions
- [Release notes](./releases/) — one file per tag; front-matter feeds the in-app What's New
- [Releasing](./RELEASING.md) — the ordered release sequence: signing, the signature sweep, per-platform verification
- [Motion and shaders](./motion-and-shaders.md) — the ambient backdrop and transition conventions
- [Theming](./theming.md) — the theme engine: token contract, derivation, the catalog and its licences, Omarchy
- [Performance Analysis](./performance-analysis.md) — **2026-05-26 snapshot**, Wails era; see its banner
- [Performance research 2026-07-13](./perf-research-2026-07-13.md) — home-page and artist-page latency plan
- `research/` — the WebKitGTK measurement and the Wails → Iris + Electron migration scope that led to 0.3.0
- `planning-artifacts/` — macOS support plan, UX designs
- [External Live Queues PRD](./planning-artifacts/prds/prd-aria.fm-2026-10-09/prd.md) — play into a Discord voice channel via the embeddable.music bot; addendum, decision log, reviews and interactive mock alongside
- [External Live Queues UX spec](./planning-artifacts/ux-designs/ux-aria-fm-2026-10-10/EXPERIENCE.md) — DESIGN.md + EXPERIENCE.md, interactive mock and key screens in `mockups/`

## Elsewhere in the repo

- [README.md](../README.md) — user-facing highlights, install, changelog
- [AGENTS.md](../AGENTS.md) — agent/contributor working notes (beads, session protocol)
- [packaging/README.md](../packaging/README.md) — AUR / RPM + COPR / Flatpak invariants
- [electron/README.md](../electron/README.md) — the shell and its sidecar lifecycle

## Getting started

```bash
task frontend:install        # bun install
(cd electron && npm install)
task dev                     # frontend build → cdylib stage → dev sidecar → Electron
```

See the [Development Guide](./development-guide.md) for prerequisites and the
degradation notes (the UI comes up without the cdylib; playback does not).
