# aria-shell (Electron)

Electron desktop shell for aria.fm (the app moved here from Wails in 0.3.0).
The shell spawns the Go HTTP server as a sidecar, waits for it to become
healthy, then opens a window pointed at the server-hosted UI — and keeps that
sidecar alive, logged, and its own for the life of the window.

```
Electron main process
  ├─ spawns sidecar:  ../build/bin/aria-server  (or $ARIA_SERVER_BIN)
  ├─ polls health:    http://127.0.0.1:34115/health  (until 200, ~15s timeout)
  └─ BrowserWindow →  http://127.0.0.1:34115
```

## Running

The shell does not build the Go server or the frontend; do those first.

1. **Build the Go server** so the sidecar binary exists at `../build/bin/`.
   (Or point `ARIA_SERVER_BIN` at an existing binary — see below.)

2. **Build the frontend** so the server has assets to serve at
   `http://127.0.0.1:34115`.

3. **Install and start the shell:**

   ```bash
   cd electron
   npm install
   npm start
   ```

### Dev: server started manually

If you run the Go server yourself (`go run ./cmd/aria-server` from the repo
root), the shell will log that the sidecar binary is missing but still connect
to whatever is already listening on `http://127.0.0.1:34115`. Dev builds only:
a packaged shell fails closed unless it launched the sidecar itself
(`shell-guard.js`).

### Environment variables

| Variable          | Default                        | Purpose                          |
| ----------------- | ------------------------------ | -------------------------------- |
| `ARIA_SERVER_BIN` | `../build/bin/aria-server`     | Path to the Go server binary.    |

The shell sets `ARIA_SHELL_WATCHDOG=1` in the sidecar's environment so the
sidecar treats its stdin pipe as a lifeline and exits when the shell goes away.

## Modules

| File                    | Role                                                                 |
| ----------------------- | -------------------------------------------------------------------- |
| `main.js`               | spawn, `/health` gate, `BrowserWindow`, IPC window controls, Wayland flags |
| `preload.js`            | `window.ariaShell` bridge; macOS titlebar drag strip                 |
| `shell-guard.js`        | fail-closed load decision: packaged builds load only their own sidecar |
| `sidecar-supervisor.js` | restart policy after a sidecar death (attempt ceiling + backoff)     |
| `sidecar-reclaim.js`    | kill an orphaned `aria-server` still holding `:34115` after an unclean exit |
| `sidecar-log.js`        | tee the sidecar's stdout/stderr into a rotated log file              |

The `sidecar-*` and `shell-guard` modules hold policy as pure functions with
`node --test` suites (`npm test`); `scripts/check-asar.sh` refuses to ship an
`app.asar` that is missing any of them.

## Window controls API

The preload script exposes `window.ariaShell` to the renderer:

| Method                          | IPC channel      | Effect                       |
| ------------------------------- | ---------------- | ---------------------------- |
| `ariaShell.minimize()`          | `win:minimize`   | Minimize the window          |
| `ariaShell.maximize()`          | `win:maximize`   | Toggle maximize / unmaximize |
| `ariaShell.close()`             | `win:close`      | Close the window             |
| `ariaShell.toggleFullscreen()`  | `win:fullscreen` | Toggle fullscreen            |

## Wayland / Linux

`main.js` sets `--ozone-platform-hint=auto` (native Wayland with X11 fallback)
and enables `WaylandWindowDecorations`. Vulkan is intentionally **not** forced —
the ozone+Vulkan combination currently warns and can break rendering.

## Window chrome

Linux/Windows keep the native frame (`frame: true`); on Hyprland a window rule
can strip the border. macOS uses `titleBarStyle: 'hiddenInset'` with a
draggable strip injected by `preload.js`. The `window.ariaShell` controls are
wired for a frameless variant if one is ever wanted.

## Packaging

`electron-builder` is configured in `package.json` (`build`): AppImage + dir
on Linux, NSIS on Windows, dmg (universal + arm64) on macOS, with the sidecar
under `extraResources`. Drive it through `scripts/package-electron.sh`, not
`npm run dist` directly — the script builds the production sidecar first.
