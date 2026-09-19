'use strict';

const test = require('node:test');
const assert = require('node:assert');
const path = require('path');

const { resolveServerBin } = require('./server-bin');

const APP_DIR = '/home/u/src/aria.fm/electron';
const DEV_BIN = path.resolve(APP_DIR, '..', 'build', 'bin', 'aria-server');
const RESOURCES = '/usr/lib/electron44/resources';

test('the explicit override outranks everything', () => {
  assert.strictEqual(
    resolveServerBin({
      env: { ARIA_SERVER_BIN: '/tmp/custom-server' },
      isPackaged: true,
      defaultApp: false,
      resourcesPath: RESOURCES,
      appDir: APP_DIR,
    }),
    '/tmp/custom-server',
  );
});

test('a real packaged run reads from resourcesPath', () => {
  // electron-builder output: no app path argument, so defaultApp is unset.
  assert.strictEqual(
    resolveServerBin({
      isPackaged: true,
      defaultApp: undefined,
      resourcesPath: RESOURCES,
      appDir: APP_DIR,
    }),
    path.join(RESOURCES, 'aria-server'),
  );
});

test('a source checkout with its own electron reads from the tree', () => {
  assert.strictEqual(
    resolveServerBin({
      isPackaged: false,
      defaultApp: true,
      resourcesPath: RESOURCES,
      appDir: APP_DIR,
    }),
    DEV_BIN,
  );
});

// The regression. Arch's /usr/bin/electron44 exports
// ELECTRON_FORCE_IS_PACKAGED=true, so a checkout without a local electron dist
// gets isPackaged=true while still being a source tree. Before aria.fm-67cq
// this resolved to resourcesPath and `task dev` died on a missing sidecar.
test('a source checkout on distro electron still reads from the tree', () => {
  assert.strictEqual(
    resolveServerBin({
      isPackaged: true, // forced by the launcher, not by reality
      defaultApp: true, // launched as `electron .` — the tell
      resourcesPath: RESOURCES,
      appDir: APP_DIR,
    }),
    DEV_BIN,
  );
});

// ELECTRON_FORCE_IS_PACKAGED is a presence check inside Electron: "" and
// "false" both still read as packaged. Anything that tried to fix this by
// setting the variable rather than unsetting it would look right and change
// nothing, so the resolution must not depend on the variable's value at all.
test('the decision ignores the forcing variable itself', () => {
  for (const forced of ['true', 'false', '']) {
    assert.strictEqual(
      resolveServerBin({
        env: { ELECTRON_FORCE_IS_PACKAGED: forced },
        isPackaged: true,
        defaultApp: true,
        resourcesPath: RESOURCES,
        appDir: APP_DIR,
      }),
      DEV_BIN,
      `forced=${JSON.stringify(forced)}`,
    );
  }
});

test('windows carries the .exe suffix through both paths', () => {
  assert.strictEqual(
    resolveServerBin({
      isPackaged: true,
      defaultApp: undefined,
      resourcesPath: RESOURCES,
      appDir: APP_DIR,
      binName: 'aria-server.exe',
    }),
    path.join(RESOURCES, 'aria-server.exe'),
  );
  assert.strictEqual(
    resolveServerBin({
      isPackaged: true,
      defaultApp: true,
      resourcesPath: RESOURCES,
      appDir: APP_DIR,
      binName: 'aria-server.exe',
    }),
    path.resolve(APP_DIR, '..', 'build', 'bin', 'aria-server.exe'),
  );
});
