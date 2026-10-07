'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');
const { EventEmitter } = require('node:events');

const { SHUTDOWN_SIGNALS, installShutdownSignals } = require('./shutdown-signals');

function harness() {
  const proc = new EventEmitter();
  const calls = [];
  installShutdownSignals({
    proc,
    quit: (sig) => calls.push(['quit', sig]),
    forceExit: (sig) => calls.push(['forceExit', sig]),
  });
  return { proc, calls };
}

for (const signal of SHUTDOWN_SIGNALS) {
  test(`${signal} starts a normal quit`, () => {
    const { proc, calls } = harness();
    proc.emit(signal);
    assert.deepEqual(calls, [['quit', signal]]);
  });
}

test('a second signal forces the exit instead of quitting again', () => {
  const { proc, calls } = harness();
  proc.emit('SIGINT');
  proc.emit('SIGINT');
  assert.deepEqual(calls, [
    ['quit', 'SIGINT'],
    ['forceExit', 'SIGINT'],
  ]);
});

test('the repeat can be a different signal', () => {
  const { proc, calls } = harness();
  proc.emit('SIGTERM');
  proc.emit('SIGINT');
  assert.deepEqual(calls, [
    ['quit', 'SIGTERM'],
    ['forceExit', 'SIGINT'],
  ]);
});
