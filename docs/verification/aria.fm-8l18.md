# Per-platform C-4 update run

`aria.fm-8l18`. The contract: an install at N-1 updates itself to N.

## Linux AppImage — DONE, 2026-09-13

`ARIA_C4_RUN=1 go test -run TestC4 -v -timeout 20m ./internal/updater/`

A real run against the live registry. Nothing stubbed: it fetches the published
v0.7.3 AppImage, presents itself as that install, and lets the updater do the
rest.

```
N-1 in place:  aria.fm.AppImage  sha256 52f15f2f1303ee7b…
check:         available=true version=v0.7.4 status=available method=swap
applying:      .../v0.7.4/downloads/aria.fm-0.7.4.AppImage
N-1 → N:       now the published v0.7.4  sha256 d70a314e36ac4e8d…
PASS (65.16s)
```

That exercises the signed manifest fetch and its minisign verification, artifact
selection for this install shape, the download, the artifact's own signature
check, and the atomic swap. The result is identified **by hash against the
published v0.7.4**, not by "the file changed".

Red-proved twice:

| mutation | result |
|---|---|
| tell the updater it is already at 9.9.9 | fails — `no update offered … status up_to_date` |
| point `APPIMAGE` at a decoy so the swap misses | fails — `replaced "…/decoy.AppImage", but this install is "…/aria.fm.AppImage"` |

**What it does not prove:** that the swapped AppImage *runs*. Executing it needs
FUSE and a display, and "the bytes are in place" is a different claim from "the
app launches". Launching it is a human step.

## macOS — BLOCKED on a release carrying zips

The apply path exists and is tested (`aria.fm-qcdr`), and
`scripts/package-electron.sh mac` produces notarized dmgs and zips. But no
PUBLISHED release carries a mac `.zip` yet: v0.7.4's manifest has dmgs only,
both `applyable=false`. So a darwin install correctly reports `no_asset` and
there is nothing to update N-1 → N from.

This needs one release published with zips. Then the same shape of run applies:
start from the published N-1 `.app`, let the updater fetch and swap, and
identify the result by hash.

## Windows — BLOCKED on hardware

The installer lane hands off to the NSIS installer, which cannot be driven from
here, and no Windows machine is part of this workflow. This is human-owned in
the same way the macOS hardware steps were before the MacBook was wired in.
