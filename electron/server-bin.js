'use strict';

const path = require('path');

// Where the Go sidecar lives, decided from the environment rather than from
// app.isPackaged alone.
//
// THE TRAP, because the obvious check is wrong on a normal Linux desktop.
// Distro Electron packages ship a launcher that exports
// ELECTRON_FORCE_IS_PACKAGED=true — Arch's /usr/bin/electron44 does, to stop
// system Electron behaving like a dev harness. Electron reads that variable as
// a PRESENCE check, so "false" and "" both still mean packaged; only unsetting
// it clears the flag. Any checkout without its own electron dist falls through
// to that launcher, so `npm start` declared itself packaged and hunted the
// sidecar under /usr/lib/electron44/resources while the binary it had just
// built sat in ./build/bin (aria.fm-67cq).
//
// process.defaultApp is the signal that survives the force: Electron sets it
// when launched with an app path (`electron .`), which is exactly what dev
// does and what a packaged build never does. Requiring BOTH — isPackaged and
// not defaultApp — keeps a real packaged run reading from resourcesPath while
// a source checkout reads from the tree, on any distro, with no env fixup in
// the start script (`env -u` would not survive a Windows dev host).
function resolveServerBin({
  env = {},
  isPackaged = false,
  defaultApp = false,
  resourcesPath = '',
  appDir = '',
  binName = 'aria-server',
} = {}) {
  // The documented escape hatch outranks every inference below.
  if (env.ARIA_SERVER_BIN) return env.ARIA_SERVER_BIN;

  const packagedRun = Boolean(isPackaged) && !defaultApp;
  return packagedRun
    ? path.join(resourcesPath, binName)
    : path.resolve(appDir, '..', 'build', 'bin', binName);
}

module.exports = { resolveServerBin };
