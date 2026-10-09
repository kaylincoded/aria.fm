'use strict';

const path = require('path');

// Where the Go sidecar lives. app.isPackaged alone is wrong on Linux: distro
// Electron launchers (Arch's /usr/bin/electron44) export
// ELECTRON_FORCE_IS_PACKAGED=true, which Electron reads as a presence check,
// so a source checkout reports itself packaged (aria.fm-67cq).
//
// process.defaultApp survives the force: Electron sets it when launched with
// an app path (`electron .`), which dev does and a packaged build never does.
// Requiring isPackaged and not defaultApp needs no env fixup in the start
// script (`env -u` would not survive a Windows dev host).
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
