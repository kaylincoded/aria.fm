# aria-shell (Electron)

Electron desktop shell for aria.fm, replacing the old Wails runtime. The shell
spawns the Go HTTP server as a sidecar, waits for it to become healthy, then
opens a window pointed at the server-hosted UI.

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

If you run the Go server yourself (e.g. `go run .`), the shell will log that the
sidecar binary is missing but still connect to whatever is already listening on
`http://127.0.0.1:34115`. No extra config needed.

### Environment variables

| Variable          | Default                        | Purpose                          |
| ----------------- | ------------------------------ | -------------------------------- |
| `ARIA_SERVER_BIN` | `../build/bin/aria-server`     | Path to the Go server binary.    |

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

## What's stubbed / later work

- **Custom window chrome** — currently a normal OS-decorated window. Frameless
  titlebar parity with the old Wails chrome is a later chunk; the
  `window.ariaShell` controls are already wired for it.
- **Packaging** — `electron-builder` is not yet configured. `package.json` notes
  it can be added later to produce distributables.
- **Sidecar binary name** — defaults to `aria-server`; override with
  `ARIA_SERVER_BIN` until the Go build settles on a final name.
