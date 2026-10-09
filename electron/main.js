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

// Electron's default uncaught-exception dialog does not render under some
// Wayland compositors, leaving a hung window-less process (aria.fm-ox7,
// aria.fm-n4z). Log to stderr and the crash log instead, then exit nonzero.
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

// server-bin.js explains why app.isPackaged alone cannot decide this
// (aria.fm-67cq).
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
// supervised respawn is still recognizably ours (aria.fm-36u).
const shellSecret = makeSecret();

// This launch's API credential (aria.fm-hl3n.6), required on every /api call
// and the event socket. Independent of shellSecret on purpose; see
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
    // stdin is a pipe we hold and never write: the server's watchdog
    // (aria.fm-9zr) exits on EOF, which the OS delivers however this shell
    // dies (SIGKILL included), so the sidecar can't orphan on :34115.
    // stdout/stderr are pipes, not 'inherit' (aria.fm-zj0k): launched from a
    // desktop entry, the shell's own fds 1/2 are /dev/null.
    stdio: ['pipe', 'pipe', 'pipe'],
    // Inherit env so the server can read its own configuration; the
    // watchdog flag tells it our stdin pipe is a lifeline, not a terminal.
    // ARIA_SHELL_SECRET (aria.fm-36u) and ARIA_API_CREDENTIAL go in the
    // environment, never argv: argv is world-readable through `ps` and /proc.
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
  });

  serverProcess.on('error', (err) => {
    console.error(`[aria-shell] Failed to spawn sidecar: ${err.message}`);
    serverProcess = null;
  });

  captureSidecarOutput(serverProcess);
  sidecarStartedAt = Date.now();
  sidecarLog?.note(`sidecar spawned: ${SERVER_BIN} (pid ${serverProcess.pid})`);

  // Bind the handler to THIS child: 'exit' is async, so a replaced child can
  // report its death after its successor is running, when the module-level
  // state describes the successor. Only the child we still own drives
  // supervision.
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

    // Keep the tail of the sidecar's output next to the exit record, in the
    // one file we ask users for.
    const tail = sidecarLog?.tail() || '(no output captured)';
    appendCrashLog(`[aria-shell] ${record}\n--- last sidecar output ---\n${tail}\n---\n`);

    // A death during startup is the startup path's to handle; we only take over
    // once a window is up and the app looked healthy to the user.
    if (!superviseEnabled) return;
    // The window is left alone (aria.fm-ry1t): the renderer already saw its
    // event socket drop and shows its own down-state.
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
 * The renderer is not touched (aria.fm-ry1t). Its only live link was the
 * event WebSocket, which lib/wsEvents reconnects once a successor answers;
 * reloading would only lose scroll position, the active tab and loaded pages.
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
        // Answering /health is not proof the responder is ours (aria.fm-36u).
        // Recovery is the easiest moment to squat the port: if something else
        // binds first, our successor exits EADDRINUSE while the probe succeeds
        // against the squatter. Challenge it.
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
        // The renderer reconnects by itself, unless the window left our page
        // (e.g. Chromium's error page after hitting the dead port). Only then
        // navigate back.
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
// A sidecar that outlives an unclean shell death keeps port 34115 bound, and
// the next launch's load guard then fails closed (aria.fm-9d8). We hold the
// single-instance lock, so any aria-server on the port is an orphan of a
// previous run: SIGKILL it if its executable is our binary. Anything we can't
// confirm is ours is left alone.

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
    // The UI paints solid black, so this kills the white first-paint flash.
    backgroundColor: '#000000',
    // Linux/Windows keep the native frame. macOS gets a hidden inset titlebar;
    // preload.js injects its 50px drag strip.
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

// Restart into a just-applied update (aria.fm-qcdr). A macOS update replaces
// the .app bundle under the running process, which keeps running the old
// version until restarted. app.relaunch() spawns from process.execPath, which
// now resolves to the new binary; quitting stops the old sidecar.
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

// Links and navigation (aria.fm-hl3n.4), for every web contents: a new-window
// request never becomes an app window, which would carry the preload bridge to
// the page it loaded. https goes to the system browser, anything else is
// refused, and no window leaves the sidecar's origin. See navigation.js.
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

// Only a frame on the sidecar's own origin gets the credential: the preload
// also runs on any page the window is navigated to.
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
      // Drop Electron's auto-generated menu: on Linux it renders inside the
      // window under the native frame.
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
      // Second layer (aria.fm-36u): decideLoad cannot tell our child from a
      // squatter that took the port, so the responder must prove it holds
      // this launch's secret before anything renders in the trusted window.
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

// Quit when all windows are closed, except on macOS. There the sidecar stays
// up too: 'activate' only recreates the window, so killing the server would
// leave a reopened window on a dead :34115 and free the port for a squatter
// (aria.fm-9d8, aria.fm-tkl). The quit handlers below reap it on real exit.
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
app.on('quit', () => {
  sidecarLog?.note('shell exiting');
  sidecarLog?.close();
  sidecarLog = null;
});
