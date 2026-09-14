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

## Windows — DONE, 2026-09-14

Real Windows 11 (NT 10.0.26200.0) in a local VM, not Wine. `scripts/c4/windows-c4-run.ps1`
installs the published N-1 silently, runs `cmd/update-probe`, and reads the
installed version from the uninstall registry before and after.

```
installing N-1 (v0.7.3) silently
installed version BEFORE: 0.7.3
asking aria.fm updater to find and apply N
probe: {"os":"windows","arch":"amd64","from":"0.7.3","available":true,
        "version":"v0.7.4","status":"available","method":"installer",
        "download_url":".../v0.7.4/downloads/aria-fm-setup-v0.7.4.exe",
        "applied":true,"result":"…\Temp\aria-fm-setup-2217644637.exe"}
waiting for the NSIS handoff to finish
installed version AFTER:  0.7.4
PASS: C-4 on windows -- 0.7.3 -> 0.7.4
```

**The version is read from the registry, not from the updater.** On Windows
`applyViaInstaller` hands off to NSIS and returns immediately, so `"applied":
true` only means the installer was launched — the updater cannot witness its own
handoff. The `BEFORE`/`AFTER` pair is the actual evidence, and the app then
launched showing v0.7.4 in its own window.

Two bugs in the harness, both mine, both worth recording because both produced a
confident-looking nothing:

- The first script had an **em dash** in a log string. PowerShell read the file
  as ANSI, the character became mojibake, that broke the surrounding quoting,
  and `Set-Content` failed on the first line — after which everything ran
  against a half-initialised state and no result file was ever written. The
  script is now ASCII-only and checked for it before deployment.
- Driving the VM through the noVNC console, synthetic canvas clicks move the
  pointer but do not take window focus, so a `Ctrl+V` intended for PowerShell
  went to the OS and opened a settings flyout. Keyboard reaches the guest
  reliably; mouse focus does not. A real command channel (OpenSSH in the guest,
  reached via `docker exec` since only 3389/8006 are forwarded) would remove
  the GUI from this loop entirely.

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
