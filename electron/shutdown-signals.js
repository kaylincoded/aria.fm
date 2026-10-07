'use strict';
// Termination signals → a normal quit (aria.fm-noqj).
//
// Without handlers, SIGINT/SIGTERM/SIGHUP kill the Electron main process
// outright: no 'before-quit', no stopServer, no pid-file cleanup. Outside a
// flatpak that went unnoticed, because Ctrl+C reaches every process in the
// terminal's group and the renderers die alongside the main process. Under
// zypak the renderer and GPU processes are spawned through the Flatpak portal,
// outside that group, so they outlive the main process and leave a frozen
// window behind until the compositor offers to kill it.
//
// Routing the signals through app.quit() lets Chromium tear down its own
// children and runs the normal quit handlers. A second signal forces the exit,
// so a quit that hangs (a modal dialog blocking shutdown, say) can still be
// interrupted from the terminal.

const SHUTDOWN_SIGNALS = ['SIGINT', 'SIGTERM', 'SIGHUP'];

/**
 * Install handlers that turn termination signals into a graceful quit.
 *
 * @param {object} deps
 * @param {{on: Function}} deps.proc     the process to listen on
 * @param {(signal: string) => void} deps.quit      begin a normal quit
 * @param {(signal: string) => void} deps.forceExit exit now, on a repeat signal
 * @param {(msg: string) => void} [deps.log]
 */
function installShutdownSignals({ proc, quit, forceExit, log = () => {} }) {
  let received = false;
  for (const signal of SHUTDOWN_SIGNALS) {
    proc.on(signal, () => {
      if (received) {
        log(`[aria-shell] ${signal} again; exiting without waiting for quit.`);
        forceExit(signal);
        return;
      }
      received = true;
      log(`[aria-shell] ${signal} received; quitting.`);
      quit(signal);
    });
  }
}

module.exports = { SHUTDOWN_SIGNALS, installShutdownSignals };
