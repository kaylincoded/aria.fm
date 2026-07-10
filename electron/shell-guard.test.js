'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');

const { decideLoad } = require('./shell-guard');

test('packaged build loads only when it owns a live sidecar', () => {
  assert.equal(
    decideLoad({ packaged: true, spawnedOwnSidecar: true, sidecarAlive: true }).load,
    true,
  );
});

test('packaged build refuses when no sidecar was launched (binary missing / spawn failed)', () => {
  const d = decideLoad({ packaged: true, spawnedOwnSidecar: false, sidecarAlive: false });
  assert.equal(d.load, false);
  assert.match(d.reason, /pre-existing listener|no sidecar|did not launch/i);
});

test('packaged build refuses when our sidecar died before load (port responder is not ours)', () => {
  const d = decideLoad({ packaged: true, spawnedOwnSidecar: true, sidecarAlive: false });
  assert.equal(d.load, false);
  assert.match(d.reason, /not ours|exited|died/i);
});

test('dev build stays permissive (hand-started server), even with no owned sidecar', () => {
  assert.equal(
    decideLoad({ packaged: false, spawnedOwnSidecar: false, sidecarAlive: false }).load,
    true,
  );
});
