# aria.fm — Documentation Index

**Updated:** 2026-10-31 (the native cut-over, aria.fm-i24e). First generated
2026-05-26 by a BMAD document-project pass, in the Wails era;
`performance-analysis.md` is kept as a dated snapshot.

> Primary entry point for AI-assisted development. Start here.

## Project overview

- **Type:** Monolith, one Go module (plus a prebuilt Rust cdylib), single repo
- **Primary language:** Go 1.27
- **Architecture:** One native executable. `cmd/aria.fm` starts it and `internal/window` draws the UI with MyGo's `ui` package and calls the `app.App` service in-process, with librespot running in the same process through a purego-loaded Rust cdylib. No webview, no local server, no cgo anywhere.
- **What it is:** A native Spotify desktop client whose transport commands skip the Web API (FFI-first), so play/pause/seek land in tens of milliseconds

## Quick reference

| | |
|---|---|
| **Entry point** | `cmd/aria.fm/main.go` → `bootstrap.go` (the steps, in order) → `internal/boot` (`boot.Open` wires the subsystems) → `app/app.go` (the service) |
| **UI** | `internal/window`: `shell.go` (layout, breakpoints), `open.go` (the startup steps), `backend.go` (the `Backend` interface over `app.App`), one file per surface; `PORTING.md` and `PARITY.md` beside them |
| **Playback engine** | [gitlab.com/cmdly/librespot-ffi](https://gitlab.com/cmdly/librespot-ffi) (Rust cdylib, librespot 0.8), pinned in `librespot-ffi.version`, fetched prebuilt and `go:embed`'d |
| **Shared DTOs** | `pkg/types/` (Go on both sides) |
| **Packaging** | `mygo.json` + `scripts/package-native.sh [VERSION] [linux\|win\|mac]` |
| **Build** | `task build` · **Dev:** `task dev` · **Test:** `task test` · **Lint:** `task lint` |

## Documentation

- [Features](./features.md) — everything the app does, in detail
- [Install](./install.md) — every platform and package, and checking a download
- [Project Overview](./project-overview.md) — purpose, stack, design decisions
- [Architecture](./architecture.md) — component map, key flows, concurrency model
- [Source Tree Analysis](./source-tree-analysis.md) — annotated directory tree, entry points, hot paths
- [Development Guide](./development-guide.md) — setup, build/run/test, packaging, conventions
- [Release notes](./releases/) — one file per tag; front-matter feeds the in-app What's New
- [Releasing](./RELEASING.md) — the ordered release sequence: signing, the signature sweep, per-platform verification
- [Motion and shaders](./motion-and-shaders.md) — the ambient backdrop and transition conventions
- [Theming](./theming.md) — the theme engine: token contract, derivation, the catalog and its licenses, Omarchy
- [ADR 0001 — Providers SDK](./adr/0001-providers-sdk.md) — the provider boundary and the `aria.fm/sdk` contract
- [Performance Analysis](./performance-analysis.md) — **2026-05-26 snapshot**, Wails era; see its banner
- [Performance research 2026-07-13](./perf-research-2026-07-13.md) — home-page and artist-page latency plan
- `research/` — the WebKitGTK measurement and the Wails → Iris + Electron migration scope that led to 0.3.0 (historical)
- `planning-artifacts/` — macOS support plan, providers SDK plan, UX designs
- [External Live Queues PRD](./planning-artifacts/prds/prd-aria.fm-2026-10-09/prd.md) — play into a Discord voice channel via the embeddable.music bot; addendum, decision log, reviews and interactive mock alongside
- [External Live Queues UX spec](./planning-artifacts/ux-designs/ux-aria-fm-2026-10-10/EXPERIENCE.md) — DESIGN.md + EXPERIENCE.md, interactive mock and key screens in `mockups/`

## Elsewhere in the repo

- [README.md](../README.md) — the short introduction
- [AGENTS.md](../AGENTS.md) — agent/contributor working notes (beads, session protocol)
- [packaging/README.md](../packaging/README.md) — AUR / RPM + COPR / Flatpak invariants
- [internal/window/PORTING.md](../internal/window/PORTING.md) — how the UI was ported to MyGo and the rules UI changes follow
- [internal/window/PARITY.md](../internal/window/PARITY.md) — parity ledger against the earlier interface, deliberate deviations included

## Getting started

```bash
task dev                       # cdylib stage → go build ./cmd/aria.fm → run it
go run ./cmd/aria.fm -fixture  # the UI with canned data, no account or network
task test                      # go test ./...
```

See the [Development Guide](./development-guide.md) for prerequisites (GTK 3
and ALSA on Linux, a Secret Service keyring) and the degradation notes (the UI
comes up without the cdylib; playback does not).
