// Electron main process for the aria.fm shell.
//
// Responsibilities:
//   1. Spawn the Go server binary as a sidecar child process.
//   2. Wait for the server to report healthy on /health before showing a window.
//   3. Create the BrowserWindow and load the server-hosted UI.
//   4. Tear down the sidecar on quit.
//   5. Provide IPC handlers for window controls (used by future custom chrome).
//
// CommonJS module (no ESM) for broad Electron compatibility.

const { app, BrowserWindow, ipcMain, Menu, dialog, shell } = require('electron');
const { spawn, spawnSync } = require('node:child_process');
const path = require('node:path');
const fs = require('node:fs');
const http = require('node:http');
const net = require('node:net');

// Startup crashes must be visible. Electron's default uncaught-exception
// dialog does not render under some Wayland compositors, so a main-process
// crash left a hung window-less process (aria.fm-ox7 — how the aria.fm-n4z
// packaging bug presented). Registering a listener suppresses that dialog;
// write the error to stderr and a crash log instead, then exit nonzero.
// Must be registered before any require that can throw (e.g. shell-guard).
/**
 * Append to the shell's crash log, best-effort. Shared by the main-process
 * uncaught-exception handler below and the sidecar's unexpected-exit reporter
 * (aria.fm-zj0k), so there is one file to ask for after any crash.
 */
function appendCrashLog(msg) {
  try {
    const dir = app.getPath('logs');
    fs.mkdirSync(dir, { recursive: true });
    fs.appendFileSync(path.join(dir, 'crash.log'), `${new Date().toISOString()} ${msg}`);
  } catch {
    // Callers have already written to stderr; never throw from a crash path.
  }
}

process.on('uncaughtException', (err) => {
  const msg = `[aria-shell] fatal: ${(err && err.stack) || err}\n`;
  process.stderr.write(msg);
  appendCrashLog(msg);
  process.exit(1);
});

const { decideLoad } = require('./shell-guard');
const {
  makeSecret,
  makeNonce,
  verifyProof,
  decideIdentity,
} = require('./server-identity');
const {
  listeningInodesForPort,
  exeIsOurSidecar,
  pidsFromLsof,
  pidsFromNetstat,
} = require('./sidecar-reclaim');
const { openSidecarLog } = require('./sidecar-log');
const { installShutdownSignals } = require('./shutdown-signals');
const { decideRespawn, isFreshEpisode, rendererNeedsReload } = require('./sidecar-supervisor');
const { resolveServerBin } = require('./server-bin');
const { resolveCredential, mayReceiveCredential } = require('./api-credential');
const { newWindowDecision, mayNavigate } = require('./navigation');

// ---------------------------------------------------------------------------
// Configuration
// ---------------------------------------------------------------------------

const SERVER_HOST = '127.0.0.1';
const SERVER_PORT = 34115;
const SERVER_ORIGIN = `http://${SERVER_HOST}:${SERVER_PORT}`;
const HEALTH_URL = `${SERVER_ORIGIN}/health`;

// Platform-correct sidecar filename (Windows needs the .exe suffix).
const SERVER_BIN_NAME = process.platform === 'win32' ? 'aria-server.exe' : 'aria-server';

// Resolve the sidecar binary. The rules, and why app.isPackaged cannot decide
// this alone, live in server-bin.js — distro Electron launchers force
// isPackaged true, which sent `npm start` looking under resourcesPath for a
// binary sitting in the source tree (aria.fm-67cq).
const SERVER_BIN = resolveServerBin({
  env: process.env,
  isPackaged: app.isPackaged,
  defaultApp: process.defaultApp,
  resourcesPath: process.resourcesPath,
  appDir: __dirname,
  binName: SERVER_BIN_NAME,
});

// Health poll tuning.
const HEALTH_TIMEOUT_MS = 15_000;
const HEALTH_INTERVAL_MS = 300;

// ---------------------------------------------------------------------------
// Wayland / Linux rendering flags
// ---------------------------------------------------------------------------
//
// Prefer the Wayland ozone backend so the app renders natively on
// Hyprland / wlroots compositors (sharp scaling, no XWayland blur).
// 'auto' falls back to X11 when no Wayland display is present, so this is
// safe on X11 sessions too.
//
// We deliberately do NOT force the Vulkan backend: the ozone-platform=wayland
// + --use-vulkan combination currently emits compositor warnings and can break
// rendering, so we leave GL/ANGLE defaults in place.
app.commandLine.appendSwitch('ozone-platform-hint', 'auto');
// Enable Wayland-specific Chromium features (per-window decorations, etc.).
app.commandLine.appendSwitch('enable-features', 'WaylandWindowDecorations');

// ---------------------------------------------------------------------------
// Sidecar management
// ---------------------------------------------------------------------------

/** @type {import('node:child_process').ChildProcess | null} */
let serverProcess = null;

// --- supervision state (aria.fm-zj0k) ---

/** Rotated capture of the sidecar's stdout/stderr; null if it could not open. */
let sidecarLog = null;

/** Wall-clock ms at which the live sidecar was spawned, for uptime accounting. */
let sidecarStartedAt = 0;

/** True while stopServer's kill is in flight, so its exit isn't seen as a crash. */
let intentionalStop = false;

/** True once the app has begun shutting down; suppresses all respawning. */
let quitting = false;

/** Respawns already attempted in the current crash episode. */
let respawnAttempt = 0;

/** True while superviseRespawn is running, so nested exits don't re-enter it. */
let respawning = false;

// Supervision is armed only after the startup sequence has settled. During
// startup the health gate and decideLoad already own the "sidecar won't come up"
// case (aria.fm-9d8) — a background respawn racing them would mutate the state
// decideLoad inspects and burn the crash budget on a startup failure that is
// meant to fail closed, not retry.
let superviseEnabled = false;

// This launch's identity secret, handed to every sidecar WE spawn and to
// nobody else. Minted once at module load rather than per spawn, so a
// supervised respawn is still recognisably ours (aria.fm-36u).
const shellSecret = makeSecret();

// This launch's API credential (aria.fm-hl3n.6): every /api call and the
// event socket must carry it, so a local process that can reach the port
// can no longer drive the app. Independent of shellSecret on purpose — see
// api-credential.js.
const apiCredential = resolveCredential(process.env);

/**
 * Spawn the Go server as a sidecar. If the binary is missing we log a clear
 * error but do NOT abort: in dev the server is frequently started by hand, and
 * the health poll below will still connect to it. (Packaged builds refuse to
 * load in that case — see decideLoad / aria.fm-9d8.)
 *
 * @returns {boolean} true if we launched our own sidecar process.
 */
function startServer() {
  if (!fs.existsSync(SERVER_BIN)) {
    console.error(
      `[aria-shell] Server binary not found at: ${SERVER_BIN}\n` +
        `[aria-shell] Set ARIA_SERVER_BIN or build the Go server first.\n` +
        `[aria-shell] In dev, will still try to connect to ${SERVER_ORIGIN} in case it is already running.`,
    );
    return false;
  }

  console.log(`[aria-shell] Starting sidecar: ${SERVER_BIN}`);
  serverProcess = spawn(SERVER_BIN, [], {
    // stdin is a PIPE we deliberately hold and never write: the server's
    // watchdog (aria.fm-9zr) reads it and force-exits on EOF, which the OS
    // delivers when this shell dies by ANY means — including SIGKILL and
    // Ctrl+C'd `task dev`, where the graceful quit handler below never runs
    // and the sidecar would otherwise orphan and squat on :34115.
    // stdout/stderr are PIPES, not 'inherit' (aria.fm-zj0k). Launched from a
    // desktop entry the shell's own fds 1/2 are /dev/null, so inheriting threw
    // away every sidecar log line — including the panic that would have
    // explained two silent deaths. We tee the pipes to our streams (dev keeps
    // its console output) and to a rotated file under userData/logs.
    stdio: ['pipe', 'pipe', 'pipe'],
    // Inherit env so the server can read its own configuration; the
    // watchdog flag tells it our stdin pipe is a lifeline, not a terminal.
    // ARIA_SHELL_SECRET is this launch's identity secret (aria.fm-36u).
    // In the child's ENVIRONMENT, never on its command line: argv is
    // world-readable through `ps` and /proc, which would hand the secret
    // to the very processes this defends against.
    // ARIA_API_CREDENTIAL travels the same way, for the same reason.
    env: {
      ...process.env,
      ARIA_SHELL_WATCHDOG: '1',
      ARIA_SHELL_SECRET: shellSecret,
      ARIA_API_CREDENTIAL: apiCredential,
    },
    // Dev (non -tags production) servers resolve frontend/dist relative to
    // their working directory; `npm start` runs with cwd=electron/, so pin
    // the sidecar to the repo root or the UI 404s (aria.fm-0df). Packaged
    // builds embed the frontend and don't care about cwd.
    cwd: app.isPackaged ? undefined : path.resolve(__dirname, '..'),
    // Don't pop a console window on Windows. Release sidecars are built with
    // -H windowsgui (no console subsystem), but a dev `go build` is a console
    // binary — this keeps that case windowless too.
    windowsHide: true,
    // Own process group on POSIX (aria.fm-noqj), so a Ctrl+C in the launching
    // terminal reaches only this shell. The shell then quits normally and
    // stops the sidecar itself, instead of the sidecar dying first and being
    // read as a crash. Never unref'd: the stdin lifeline above still ends it
    // if the shell dies. On win32 'detached' means a new console, so leave it.
    detached: process.platform !== 'win32',
  });

  serverProcess.on('error', (err) => {
    console.error(`[aria-shell] Failed to spawn sidecar: ${err.message}`);
    serverProcess = null;
  });

  captureSidecarOutput(serverProcess);
  sidecarStartedAt = Date.now();
  sidecarLog?.note(`sidecar spawned: ${SERVER_BIN} (pid ${serverProcess.pid})`);

  // Bind the handler to THIS child. 'exit' is delivered asynchronously, so a
  // child we already reaped and replaced can report its death after its
  // successor is running — at which point the module-level state (uptime,
  // intentionalStop) describes the successor, not the corpse. Only the child we
  // still own gets to drive supervision.
  const child = serverProcess;
  child.on('exit', (code, signal) => {
    if (serverProcess !== child) return; // superseded; stopServer already logged it
    const uptimeMs = Date.now() - sidecarStartedAt;
    const record = `sidecar exited (code=${code}, signal=${signal}) after ${uptimeMs}ms`;
    console.log(`[aria-shell] ${record}`);
    sidecarLog?.note(record);
    serverProcess = null;

    // Deaths we asked for need no further handling.
    if (intentionalStop || quitting) return;

    // Preserve the tail of the sidecar's own output next to the exit record, in
    // the one file we ask users for. Without this the evidence lives only in the
    // rotated sidecar log, which nobody thinks to look at.
    const tail = sidecarLog?.tail() || '(no output captured)';
    appendCrashLog(`[aria-shell] ${record}\n--- last sidecar output ---\n${tail}\n---\n`);

    // A death during startup is the startup path's to handle; we only take over
    // once a window is up and the app looked healthy to the user.
    if (!superviseEnabled) return;
    // The window is left exactly where it is (aria.fm-ry1t): the renderer's
    // event socket was served by the process that just died, so it has
    // already seen the drop and is showing its own down-state. Navigating it
    // anywhere would destroy scroll position, the active tab and every
    // loaded page for no gain.
    void superviseRespawn(uptimeMs);
  });

  // Record the PID so the NEXT launch can reclaim this exact process if we die
  // uncleanly and it outlives us (see reclaimOrphanSidecar). Written under
  // userData with user-only perms — only our shell reads it, and we verify the
  // recorded PID is actually our binary before killing it.
  if (serverProcess.pid !== undefined) writeRecordedSidecarPid(serverProcess.pid);

  return serverProcess.pid !== undefined;
}

/** True if we spawned a sidecar that is still running. */
function ownsLiveSidecar() {
  return serverProcess !== null && !serverProcess.killed && serverProcess.exitCode === null;
}

/**
 * Kill the sidecar if we own it. Idempotent.
 *
 * The Go server runs Iris with WithoutInterruptHandler and deliberately ignores
 * graceful termination, so a soft kill leaves a zombie holding port 34115 and
 * the audio device — we terminate hard. On win32, taskkill /T reaps the whole
 * process tree (kill() only reaches the direct child); elsewhere SIGKILL.
 */
function stopServer() {
  // Tell the 'exit' handler this death is ours, so it neither reports a crash
  // nor respawns (aria.fm-zj0k). Stays set until the next deliberate spawn.
  intentionalStop = true;
  if (serverProcess && !serverProcess.killed) {
    if (process.platform === 'win32') {
      console.log('[aria-shell] Stopping sidecar (taskkill /T /F).');
      const res = spawnSync('taskkill', ['/pid', String(serverProcess.pid), '/T', '/F']);
      if (res.error || res.status !== 0) serverProcess.kill('SIGKILL');
    } else {
      console.log('[aria-shell] Stopping sidecar (SIGKILL — server ignores SIGTERM).');
      serverProcess.kill('SIGKILL');
    }
    serverProcess = null;
  }
  // We reaped it cleanly; the recorded PID is stale — drop it so the next
  // launch doesn't try to reclaim a dead (or since-recycled) PID.
  clearRecordedSidecarPid();
}

// ---------------------------------------------------------------------------
// Sidecar output capture + supervision (aria.fm-zj0k)
// ---------------------------------------------------------------------------

/** Open the rotated sidecar log once per app run. Best-effort. */
function ensureSidecarLog() {
  if (sidecarLog) return sidecarLog;
  try {
    sidecarLog = openSidecarLog({ dir: app.getPath('logs') });
  } catch {
    sidecarLog = null;
  }
  return sidecarLog;
}

/**
 * Tee the sidecar's piped stdout/stderr to our own streams and to the rotated
 * log. Attaching a reader is not optional: with 'pipe' stdio and nobody
 * draining, a chatty sidecar would eventually block on a full pipe buffer.
 */
function captureSidecarOutput(child) {
  const log = ensureSidecarLog();
  for (const [stream, mirror] of [
    [child.stdout, process.stdout],
    [child.stderr, process.stderr],
  ]) {
    if (!stream) continue;
    stream.setEncoding('utf8');
    stream.on('data', (text) => {
      try {
        mirror.write(text);
      } catch {
        // Our own stdio may be /dev/null or a closed pipe — the log is the point.
      }
      log?.write(text);
    });
    // A pipe error (EPIPE on teardown) must not become an unhandled 'error'.
    stream.on('error', () => {});
  }
}

/**
 * Restart the sidecar after an unexpected exit and re-run the health gate.
 *
 * The renderer is not touched (aria.fm-ry1t). Its document was served by the
 * dead sidecar, but a document does not need its server once loaded: the
 * only live link was the event WebSocket, which dropped with the process and
 * which lib/wsEvents reconnects on its own once a successor answers. The
 * renderer drives its own down-state off that socket, freezes the transport,
 * and re-syncs on reconnect — while scroll position, the active tab, loaded
 * library pages and filter text stay exactly as they were. The playback
 * state that an earlier version of this comment called reason enough to
 * reload lived in the sidecar either way; the renderer keeps the last
 * snapshot as a parked "press play to restart" bar rather than losing it.
 *
 * @param {number} lastUptimeMs how long the sidecar that just died had been up
 */
async function superviseRespawn(lastUptimeMs) {
  if (respawning) return;
  respawning = true;

  // A sidecar that had been up for a while was a one-off crash, not a startup
  // failure: give its successor a full attempt budget.
  if (isFreshEpisode(lastUptimeMs)) respawnAttempt = 0;

  try {
    for (;;) {
      const decision = decideRespawn({ attempt: respawnAttempt, quitting });
      if (!decision.respawn) {
        reportBackendDown(decision.reason);
        return;
      }

      respawnAttempt += 1;
      const note = `respawning sidecar in ${decision.delayMs}ms (${decision.reason})`;
      console.warn(`[aria-shell] ${note}`);
      sidecarLog?.note(note);
      await new Promise((r) => setTimeout(r, decision.delayMs));
      if (quitting) return;

      // The dead process released the port, but give a lingering bind a moment
      // rather than racing our own successor into an EADDRINUSE exit.
      await waitForPortFree(3_000);

      intentionalStop = false;
      if (!startServer()) continue; // spawn failed; back off and retry

      if (await waitForServer()) {
        // "We spawned it and it answered /health" is NOT proof that the
        // responder is ours, which is the whole finding behind aria.fm-36u.
        // Recovery is in fact the easiest moment to squat the port: our
        // sidecar has just died and released it, and if something else binds
        // it first, our successor exits with EADDRINUSE while this health
        // probe happily succeeds against the squatter. Challenge it.
        const { verified, error } = await challengeServer();
        const identity = decideIdentity({
          packaged: app.isPackaged,
          spawnedOwnSidecar: true,
          verified,
          error,
        });
        if (!identity.load) {
          console.error(`[aria-shell] Refusing the recovered responder: ${identity.reason}`);
          sidecarLog?.note(`recovery rejected: ${identity.reason}`);
          // Our own process, if it is even alive, is not the one answering.
          // Kill it and take another attempt rather than navigating into
          // whatever is there.
          stopServer();
          continue;
        }

        console.log('[aria-shell] Sidecar healthy again.');
        sidecarLog?.note(`sidecar recovered after ${respawnAttempt} attempt(s)`);
        // Normally nothing more to do: the renderer reconnects by itself (see
        // the doc comment above). The one exception is a window that is no
        // longer on our page at all — Chromium's own error page after a
        // navigation that hit the dead port, say — where nothing is left to
        // reconnect. Only then navigate back.
        if (
          mainWindow &&
          !mainWindow.isDestroyed() &&
          rendererNeedsReload(mainWindow.webContents.getURL(), SERVER_ORIGIN)
        ) {
          console.log('[aria-shell] Window had left the app page; loading it again.');
          // A rejection here is a superseded navigation (ERR_ABORTED), e.g. the
          // user quit mid-load — not something to crash the main process over.
          void mainWindow.loadURL(SERVER_ORIGIN).catch((err) => {
            console.warn(`[aria-shell] Reload after recovery failed: ${err.message}`);
          });
        }
        return;
      }

      // Came up but never answered /health: kill it before the next attempt so
      // we don't leave a half-alive process squatting the port.
      console.warn('[aria-shell] Respawned sidecar never became healthy.');
      stopServer();
    }
  } finally {
    respawning = false;
  }
}

/**
 * Last resort: the sidecar will not stay up. Say so in plain language and offer
 * a relaunch, instead of leaving the user with a live-looking window whose every
 * click fails with 'Failed to fetch'.
 */
function reportBackendDown(reason) {
  console.error(`[aria-shell] Giving up on the sidecar: ${reason}`);
  sidecarLog?.note(`giving up: ${reason}`);

  const logHint = sidecarLog ? `\n\nDiagnostics: ${sidecarLog.file}` : '';
  const opts = {
    type: 'error',
    title: 'aria.fm',
    message: 'The aria.fm background service stopped and could not be restarted.',
    detail:
      'Playback and your library are unavailable until the app is restarted.' +
      `\n\nDetails: ${reason}${logHint}`,
    buttons: ['Restart aria.fm', 'Quit'],
    defaultId: 0,
    cancelId: 1,
    noLink: true,
  };
  // Parent the dialog to the window when there is one, using the one-arg
  // overload otherwise — passing an explicit undefined window throws.
  const alive = mainWindow && !mainWindow.isDestroyed();
  const choice = alive
    ? dialog.showMessageBoxSync(mainWindow, opts)
    : dialog.showMessageBoxSync(opts);

  if (choice === 0) app.relaunch();
  app.quit();
}

// ---------------------------------------------------------------------------
// Orphan reclaim
// ---------------------------------------------------------------------------
//
// If the shell dies uncleanly (crash, OOM, SIGKILL, power loss) its Go sidecar
// can outlive it and keep port 34115 bound. On the next launch our fresh
// sidecar then can't bind, exits, and the load guard fails closed (aria.fm-9d8)
// — bricking the app until the orphan is killed by hand. Because we hold the
// single-instance lock, any aria-server on the port is provably an orphan of a
// previous run, so we reclaim it: identify the holder, and if its executable is
// our sidecar binary, SIGKILL it and start fresh. Anything we can't confirm is
// ours is left alone — the load guard still refuses to render its page.

/** userData path of the file recording our live sidecar's PID. */
function sidecarPidfile() {
  return path.join(app.getPath('userData'), 'sidecar.pid');
}

function readRecordedSidecarPid() {
  try {
    const pid = Number(fs.readFileSync(sidecarPidfile(), 'utf8').trim());
    return Number.isInteger(pid) && pid > 0 ? pid : null;
  } catch {
    return null;
  }
}

function writeRecordedSidecarPid(pid) {
  try {
    fs.mkdirSync(app.getPath('userData'), { recursive: true });
    fs.writeFileSync(sidecarPidfile(), String(pid), { mode: 0o600 });
  } catch (err) {
    console.warn(`[aria-shell] could not write sidecar pidfile: ${err.message}`);
  }
}

function clearRecordedSidecarPid() {
  try {
    fs.rmSync(sidecarPidfile(), { force: true });
  } catch {
    // best-effort — a stale pidfile is harmless (its PID is re-verified as ours
    // before we ever kill it).
  }
}

/** True if `pid` names a live process (EPERM = exists but not ours to signal). */
function isProcessAlive(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch (err) {
    return err.code === 'EPERM';
  }
}

/** Resolve `pid`'s executable path, or null if it can't be determined. */
function processExe(pid) {
  if (process.platform === 'linux') {
    try {
      return fs.readlinkSync(`/proc/${pid}/exe`);
    } catch {
      return null;
    }
  }
  if (process.platform === 'darwin') {
    const res = spawnSync('ps', ['-p', String(pid), '-o', 'comm='], { encoding: 'utf8' });
    return res.status === 0 ? res.stdout.trim() || null : null;
  }
  if (process.platform === 'win32') {
    const res = spawnSync('tasklist', ['/FI', `PID eq ${pid}`, '/NH', '/FO', 'CSV'], {
      encoding: 'utf8',
    });
    if (res.status !== 0) return null;
    const m = (res.stdout.trim().split('\n')[0] || '').match(/^"([^"]+)"/);
    return m ? m[1] : null; // image name, e.g. aria-server.exe
  }
  return null;
}

/** PIDs currently listening on `port`, discovered from the kernel/OS tools. */
function discoverPortHolders(port) {
  if (process.platform === 'linux') {
    const inodes = new Set();
    for (const f of ['/proc/net/tcp', '/proc/net/tcp6']) {
      try {
        for (const ino of listeningInodesForPort(fs.readFileSync(f, 'utf8'), port)) inodes.add(ino);
      } catch {
        // interface may be absent (e.g. no IPv6) — ignore.
      }
    }
    if (inodes.size === 0) return [];
    const targets = new Set([...inodes].map((ino) => `socket:[${ino}]`));
    const pids = new Set();
    let procPids;
    try {
      procPids = fs.readdirSync('/proc').filter((n) => /^\d+$/.test(n));
    } catch {
      return [];
    }
    for (const pid of procPids) {
      let fds;
      try {
        fds = fs.readdirSync(`/proc/${pid}/fd`);
      } catch {
        continue; // not ours to read / gone — skip
      }
      for (const fd of fds) {
        let link;
        try {
          link = fs.readlinkSync(`/proc/${pid}/fd/${fd}`);
        } catch {
          continue;
        }
        if (targets.has(link)) {
          pids.add(Number(pid));
          break;
        }
      }
    }
    return [...pids];
  }
  if (process.platform === 'darwin') {
    const res = spawnSync('lsof', ['-nP', `-iTCP:${port}`, '-sTCP:LISTEN', '-t'], {
      encoding: 'utf8',
    });
    return res.status === 0 ? pidsFromLsof(res.stdout) : [];
  }
  if (process.platform === 'win32') {
    const res = spawnSync('netstat', ['-ano', '-p', 'tcp'], { encoding: 'utf8' });
    return res.status === 0 ? pidsFromNetstat(res.stdout, port) : [];
  }
  return [];
}

/** Resolve true once nothing accepts a connection on the port (or timeout). */
function portIsFree() {
  return new Promise((resolve) => {
    const socket = net.connect({ port: SERVER_PORT, host: SERVER_HOST });
    socket.once('connect', () => {
      socket.destroy();
      resolve(false);
    });
    socket.once('error', () => {
      socket.destroy();
      resolve(true); // connection refused == port free
    });
    socket.setTimeout(200, () => {
      socket.destroy();
      resolve(true);
    });
  });
}

async function waitForPortFree(timeoutMs) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    if (await portIsFree()) return true;
    await new Promise((r) => setTimeout(r, 100));
  }
  return false;
}

/**
 * Reclaim an orphaned sidecar holding our port before we spawn ours. No-op in
 * dev (servers are hand-started there and the load path is already permissive,
 * so reclaiming would kill a server the developer launched).
 */
async function reclaimOrphanSidecar() {
  if (!app.isPackaged) return;

  const candidates = new Set();
  const recorded = readRecordedSidecarPid();
  if (recorded) candidates.add(recorded);
  for (const pid of discoverPortHolders(SERVER_PORT)) candidates.add(pid);

  let killed = false;
  for (const pid of candidates) {
    if (!pid || pid === process.pid || !isProcessAlive(pid)) continue;
    const exe = processExe(pid);
    if (!exeIsOurSidecar(exe, SERVER_BIN_NAME)) {
      console.warn(
        `[aria-shell] port ${SERVER_PORT} held by pid ${pid} (${exe || 'unknown'}), ` +
          'not our sidecar — leaving it; the load guard will fail closed if it answers.',
      );
      continue;
    }
    console.log(`[aria-shell] reclaiming orphaned sidecar pid ${pid} (${exe}).`);
    try {
      process.kill(pid, 'SIGKILL');
      killed = true;
    } catch (err) {
      console.warn(`[aria-shell] could not kill orphan pid ${pid}: ${err.message}`);
    }
  }

  clearRecordedSidecarPid();
  if (killed) await waitForPortFree(3_000);
}

// ---------------------------------------------------------------------------
// Health polling
// ---------------------------------------------------------------------------

/** Resolve true if /health returns HTTP 200, false otherwise (never rejects). */
function checkHealthOnce() {
  return new Promise((resolve) => {
    const req = http.get(HEALTH_URL, (res) => {
      // Drain so the socket can be reused / freed.
      res.resume();
      resolve(res.statusCode === 200);
    });
    req.on('error', () => resolve(false));
    req.setTimeout(HEALTH_INTERVAL_MS, () => {
      req.destroy();
      resolve(false);
    });
  });
}

/**
 * Challenge the responder on the port to prove it is the sidecar we spawned
 * (aria.fm-36u). Resolves {verified, error} — never throws, because a load
 * decision must not turn into an unhandled rejection on the startup path.
 *
 * The nonce is fresh per call, so a proof captured from an earlier exchange
 * cannot be replayed.
 */
function challengeServer() {
  return new Promise((resolve) => {
    const nonce = makeNonce();
    const req = http.get(`${HEALTH_URL}?nonce=${nonce}`, (res) => {
      let body = '';
      res.setEncoding('utf8');
      // A hostile responder can stream forever; cap what we are willing to
      // read. A real answer is well under 200 bytes.
      res.on('data', (chunk) => {
        body += chunk;
        if (body.length > 4096) {
          req.destroy();
          resolve({ verified: false, error: 'health response too large' });
        }
      });
      res.on('end', () => {
        if (res.statusCode !== 200) {
          resolve({ verified: false, error: `health status ${res.statusCode}` });
          return;
        }
        let parsed;
        try {
          parsed = JSON.parse(body);
        } catch {
          resolve({ verified: false, error: 'health response is not JSON' });
          return;
        }
        if (!parsed || typeof parsed.proof !== 'string') {
          resolve({ verified: false, error: 'no proof in the health response' });
          return;
        }
        resolve({
          verified: verifyProof(shellSecret, nonce, parsed.proof),
          error: 'proof did not match',
        });
      });
    });
    req.on('error', (err) => resolve({ verified: false, error: `health request failed: ${err.message}` }));
    req.setTimeout(HEALTH_TIMEOUT_MS, () => {
      req.destroy();
      resolve({ verified: false, error: 'health request timed out' });
    });
  });
}

/** Poll /health until 200 or timeout. Resolves true on success. */
async function waitForServer() {
  const deadline = Date.now() + HEALTH_TIMEOUT_MS;
  while (Date.now() < deadline) {
    if (await checkHealthOnce()) return true;
    await new Promise((r) => setTimeout(r, HEALTH_INTERVAL_MS));
  }
  return false;
}

// ---------------------------------------------------------------------------
// Window
// ---------------------------------------------------------------------------

/** @type {BrowserWindow | null} */
let mainWindow = null;

function createWindow() {
  const isMac = process.platform === 'darwin';

  mainWindow = new BrowserWindow({
    width: 1280,
    height: 800,
    // Window/taskbar title on every OS. The loaded page's <title> is also
    // "aria.fm", so this just makes the pre-load window read correctly too.
    title: 'aria.fm',
    // Opaque black, mirroring the old Wails BackgroundColour RGBA(0,0,0,255):
    // the UI paints solid black, so this kills the white first-paint flash.
    backgroundColor: '#000000',
    // Window-chrome parity with the old Wails app:
    //   Linux/Windows — native window frame. Wails set no Frameless option, so
    //     it used the compositor's native decorations; we keep frame:true
    //     (Electron default). On Hyprland a window rule can strip the border.
    //   macOS — hidden inset titlebar with inset traffic lights, matching
    //     Wails MacTitleBarHiddenInset. The 50px draggable strip that mirrors
    //     InvisibleTitleBarHeight:50 is injected by preload.js.
    ...(isMac ? { titleBarStyle: 'hiddenInset' } : {}),
    webPreferences: {
      preload: path.join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      // Chromium's spellchecker fetches Hunspell dictionaries from a Google
      // CDN on Linux/Windows. The app has no prose inputs, and the privacy
      // policy promises no network traffic beyond Spotify + the update
      // check — keep this false so that stays true (aria.fm-hj7).
      spellcheck: false,
    },
  });

  mainWindow.loadURL(SERVER_ORIGIN);

  mainWindow.on('closed', () => {
    mainWindow = null;
  });
}

// ---------------------------------------------------------------------------
// IPC: window controls
// ---------------------------------------------------------------------------
//
// Channels (also mirrored by preload.js -> window.ariaShell):
//   win:minimize    -> minimize the window
//   win:maximize    -> toggle maximize/unmaximize
//   win:close       -> close the window
//   win:fullscreen  -> toggle fullscreen
//   win:zoom        -> set the window's zoom factor (display scale)

/** Best-effort target window: the one that sent the event, else the main one. */
function resolveWindow(event) {
  return BrowserWindow.fromWebContents(event.sender) || mainWindow;
}

// Restart into a just-applied update (aria.fm-qcdr).
//
// macOS updates replace the whole .app bundle while the app is running, so the
// process is executing from an inode that no longer has a name. Nothing about
// the running instance picks up the new version — only a restart does, and
// leaving that to the user means an update that silently is not in effect.
//
// app.relaunch() spawns from process.execPath, which is the SAME path inside
// the bundle and now resolves to the new binary. The sidecar is not carried
// over: quitting runs stopServer(), and the fresh instance spawns the new
// sidecar from the new bundle.
ipcMain.handle('app:restart', () => {
  console.log('[aria-shell] Restarting to finish an update.');
  // Let the reply reach the renderer before the process goes away, or the
  // caller sees a dropped IPC rather than a restart.
  setTimeout(() => {
    app.relaunch();
    app.quit();
  }, 250);
  return true;
});

// The renderer asks for the API credential once and attaches it to every call.
// Only a frame on the sidecar's own origin gets it: the preload also runs on
// any page the window is navigated to, and that page must get nothing.
// Links and navigation (aria.fm-hl3n.4), for every web contents the app ever
// creates: a new-window request never becomes an app window (it would carry
// the preload bridge to the page it loaded) — https goes to the system
// browser, anything else is refused — and no window navigates or redirects
// away from the sidecar's origin. See navigation.js.
function hand(url) {
  if (newWindowDecision(url) === 'open-external') {
    void shell.openExternal(url);
  } else {
    console.error(`[aria-shell] refused to open ${url}`);
  }
}

app.on('web-contents-created', (_event, contents) => {
  contents.setWindowOpenHandler(({ url }) => {
    hand(url);
    return { action: 'deny' };
  });
  const keepOnOrigin = (event, url) => {
    if (mayNavigate(url, SERVER_ORIGIN)) return;
    event.preventDefault();
    hand(url);
  };
  contents.on('will-navigate', keepOnOrigin);
  contents.on('will-redirect', keepOnOrigin);
});

ipcMain.handle('api:credential', (event) => {
  const url = event.senderFrame ? event.senderFrame.url : '';
  if (!mayReceiveCredential(url, SERVER_ORIGIN)) {
    console.error(`[aria-shell] refused api credential to ${url || 'an unknown frame'}`);
    return null;
  }
  return apiCredential;
});

ipcMain.handle('win:minimize', (event) => {
  resolveWindow(event)?.minimize();
});

ipcMain.handle('win:maximize', (event) => {
  const win = resolveWindow(event);
  if (!win) return;
  if (win.isMaximized()) win.unmaximize();
  else win.maximize();
});

ipcMain.handle('win:close', (event) => {
  resolveWindow(event)?.close();
});

ipcMain.handle('win:fullscreen', (event) => {
  const win = resolveWindow(event);
  if (!win) return;
  win.setFullScreen(!win.isFullScreen());
});

// Display scale (aria.fm-js84). Clamped here as well as in the renderer:
// this is an IPC surface, and a zoom factor of 0 is an unrecoverable window
// — no UI left to zoom back with.
ipcMain.handle('win:zoom', (event, factor) => {
  const f = Number(factor);
  if (!Number.isFinite(f)) return;
  event.sender.setZoomFactor(Math.min(3, Math.max(0.5, f)));
});

// ---------------------------------------------------------------------------
// App lifecycle
// ---------------------------------------------------------------------------

// Single-instance lock: a second aria.fm launch must not race the first for
// port 34115 (which would confuse which server the shell connects to). The
// second instance quits immediately; we focus the existing window instead.
if (!app.requestSingleInstanceLock()) {
  app.quit();
} else {
  app.on('second-instance', () => {
    if (!mainWindow) return;
    if (mainWindow.isMinimized()) mainWindow.restore();
    mainWindow.focus();
  });

  app.whenReady().then(async () => {
    // macOS needs a real application menu: without one there are no Cmd-Q /
    // clipboard accelerators and the app breaks basic mac conventions
    // (aria.fm-tkl). Keep it minimal — app, Edit, Window; standard roles only.
    if (process.platform === 'darwin') {
      // About panel contents (aria.fm-air): project attribution, not the
      // packager's identity. FOSS — no copyright line, just license + site.
      app.setAboutPanelOptions({
        applicationName: 'aria.fm',
        applicationVersion: app.getVersion(),
        version: '', // suppress the redundant "(build)" parenthetical
        credits: 'https://aria.fm',
        copyright: 'Cmdly — MIT License',
      });
      Menu.setApplicationMenu(
        Menu.buildFromTemplate([
          {
            label: app.name,
            submenu: [
              { role: 'about' },
              {
                label: 'aria.fm Website',
                click: () => shell.openExternal('https://aria.fm'),
              },
              { type: 'separator' },
              { role: 'hide' },
              { role: 'hideOthers' },
              { role: 'unhide' },
              { type: 'separator' },
              { role: 'quit' }, // Cmd-Q
            ],
          },
          {
            label: 'Edit',
            submenu: [
              { role: 'undo' },
              { role: 'redo' },
              { type: 'separator' },
              { role: 'cut' },
              { role: 'copy' },
              { role: 'paste' },
              { role: 'selectAll' },
            ],
          },
          {
            label: 'Window',
            submenu: [
              { role: 'minimize' },
              { role: 'close' },
              { type: 'separator' },
              { role: 'front' },
            ],
          },
        ]),
      );
    } else {
      // Drop Electron's auto-generated File/Edit/View/Window/Help menu — the
      // old Wails app had no application menu, and on Linux it renders inside
      // the window under the native frame. null removes it globally.
      Menu.setApplicationMenu(null);
    }

    // Kill any orphaned sidecar squatting our port from a previous unclean
    // exit, so our own sidecar can bind cleanly instead of the app failing
    // closed (aria.fm-9d8). Safe under the single-instance lock — see
    // reclaimOrphanSidecar.
    await reclaimOrphanSidecar();

    const spawnedOwnSidecar = startServer();

    const healthy = await waitForServer();
    if (!healthy) {
      console.error(
        `[aria-shell] Server did not become healthy at ${HEALTH_URL} within ` +
          `${HEALTH_TIMEOUT_MS}ms.`,
      );
    }

    // Fail closed in packaged builds if we don't own the server on the port,
    // so a port-squatter's page can't render in our trusted window
    // (aria.fm-9d8). Dev stays permissive for hand-started servers.
    const decision = decideLoad({
      packaged: app.isPackaged,
      spawnedOwnSidecar,
      sidecarAlive: ownsLiveSidecar(),
    });
    if (decision.load) {
      // Second layer (aria.fm-36u): decideLoad knows we spawned A sidecar and
      // that it is alive, which is bookkeeping about our own process. It
      // cannot tell our child from a squatter that took the port. Require the
      // responder to prove it holds this launch's secret before anything is
      // rendered into the trusted window.
      const { verified, error } = spawnedOwnSidecar
        ? await challengeServer()
        : { verified: false, error: 'no sidecar of ours' };
      const identity = decideIdentity({
        packaged: app.isPackaged,
        spawnedOwnSidecar,
        verified,
        error,
      });
      console.log(`[aria-shell] Server identity: ${identity.reason}`);
      if (!identity.load) {
        decision.load = false;
        decision.reason = identity.reason;
      }
    }
    if (!decision.load) {
      console.error(`[aria-shell] Refusing to load: ${decision.reason}`);
      dialog.showErrorBox(
        'aria.fm',
        'The aria.fm background service could not be started safely, so the app ' +
          'will not open.\n\n' +
          `Details: ${decision.reason}`,
      );
      app.quit();
      return;
    }

    createWindow();

    // The startup gate is done deciding; from here a sidecar death is a crash to
    // recover from rather than a launch failure (aria.fm-zj0k).
    superviseEnabled = true;

    // macOS convention: re-create a window when the dock icon is clicked and
    // there are none open. (This shell targets Linux primarily, but it's cheap.)
    app.on('activate', () => {
      if (BrowserWindow.getAllWindows().length === 0) createWindow();
    });
  });
}

// Quit when all windows are closed, except on macOS where apps typically stay
// active until the user explicitly quits. On darwin the sidecar must stay up
// too: 'activate' only recreates the window (it never restarts the server or
// re-runs the decideLoad guard), so killing the server here would leave every
// dock-reopened window connecting to a dead :34115 — and free the port for a
// squatter to render in the trusted window (aria.fm-9d8 class, aria.fm-tkl).
// The before-quit/quit handlers below still reap it on real exit.
app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') {
    stopServer();
    app.quit();
  }
});

// Always reap the sidecar before the process exits. `quitting` is latched FIRST
// so the sidecar's exit is read as shutdown, not as a crash to respawn from
// (aria.fm-zj0k) — Electron runs 'before-quit' listeners in registration order.
app.on('before-quit', () => {
  quitting = true;
});
app.on('before-quit', stopServer);
app.on('quit', stopServer);

// Ctrl+C, a kill, or a closed terminal quits through the handlers above
// rather than killing the main process out from under its window
// (aria.fm-noqj). 128 + SIGINT is the conventional status for the forced case.
installShutdownSignals({
  proc: process,
  quit: () => app.quit(),
  forceExit: () => {
    stopServer();
    app.exit(130);
  },
  log: (msg) => console.log(msg),
});
app.on('quit', () => {
  sidecarLog?.note('shell exiting');
  sidecarLog?.close();
  sidecarLog = null;
});
