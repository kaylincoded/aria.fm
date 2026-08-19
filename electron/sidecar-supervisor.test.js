'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');

const {
  BACKOFF_BASE_MS,
  BACKOFF_MAX_MS,
  HEALTHY_UPTIME_MS,
  MAX_ATTEMPTS,
  backoffMs,
  decideRespawn,
  isFreshEpisode,
} = require('./sidecar-supervisor');

test('backoff doubles from the base and saturates at the cap', () => {
  assert.equal(backoffMs(0), BACKOFF_BASE_MS);
  assert.equal(backoffMs(1), BACKOFF_BASE_MS * 2);
  assert.equal(backoffMs(2), BACKOFF_BASE_MS * 4);
  assert.equal(backoffMs(99), BACKOFF_MAX_MS);
});

test('backoff never goes below the base for junk input', () => {
  assert.equal(backoffMs(-5), BACKOFF_BASE_MS);
  assert.equal(backoffMs(0.4), BACKOFF_BASE_MS);
});

test('a first unexpected death is respawned immediately-ish', () => {
  const d = decideRespawn({ attempt: 0 });
  assert.equal(d.respawn, true);
  assert.equal(d.delayMs, BACKOFF_BASE_MS);
});

test('respawn stops at the attempt ceiling with a user-showable reason', () => {
  const d = decideRespawn({ attempt: MAX_ATTEMPTS });
  assert.equal(d.respawn, false);
  assert.match(d.reason, /restart attempts/i);
});

test('quitting suppresses respawn even on the first attempt', () => {
  assert.equal(decideRespawn({ attempt: 0, quitting: true }).respawn, false);
});

test('a kill we issued ourselves is never respawned', () => {
  assert.equal(decideRespawn({ attempt: 0, intentional: true }).respawn, false);
});

test('exit code is irrelevant: a clean exit we did not ask for still bricks the app', () => {
  // decideRespawn takes no code/signal by design; assert the budget is the only
  // thing gating a restart so nobody "fixes" this by special-casing exit(0).
  for (let i = 0; i < MAX_ATTEMPTS; i += 1) {
    assert.equal(decideRespawn({ attempt: i }).respawn, true);
  }
});

test('an episode is fresh only after the sidecar proved it could stay up', () => {
  assert.equal(isFreshEpisode(HEALTHY_UPTIME_MS), true);
  assert.equal(isFreshEpisode(HEALTHY_UPTIME_MS + 1), true);
  assert.equal(isFreshEpisode(HEALTHY_UPTIME_MS - 1), false);
  assert.equal(isFreshEpisode(0), false);
});
