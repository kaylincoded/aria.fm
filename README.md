# aria.fm

Native Go + Wails3 Spotify client. Phase-1 goal: full feature parity with
[Spotix](https://github.com/skyline69/spotix) (itself a fork of
[psst](https://github.com/jpochyla/psst)), implemented from scratch in Go.

**Status**: scaffolding. No code yet. See `bd ready` and beads-tracked
epic `aria.fm-m9v` for current state.

## Project shape

- Project name: `aria.fm`
- Display name: Aria
- Binary name: `aria`
- Go module / vanity import path: `aria.fm`
- Repo: `gitlab.com/cmdly/aria.fm`

## Phase 1 — Spotix parity (current scope)

Premium-only. Tri-platform (Linux + macOS + Windows). Offline cache parity
is a must-have. System Now Playing is in MVP scope; library choice
deferred. See bead `aria.fm-m9v` for the full epic and child surveys.

## Phase 2 — BYODJ integration (out of scope here)

Aria will eventually integrate with [BYODJ](../byodj/) (Bring Your Own DJ),
a local-first Spotify DJ companion. That work lives in BYODJ's tracker
(`byodj-9jo`); Phase 1 is design-clean of BYODJ.

## Tracker

Beads. Run `bd prime` after a fresh session, `bd ready` to find work,
`bd show <id>` to inspect.
