'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');

const {
  listeningInodesForPort,
  exeIsOurSidecar,
  pidsFromLsof,
  pidsFromNetstat,
} = require('./sidecar-reclaim');

// 34115 == 0x8543; 127.0.0.1 == 0100007F in /proc hex.
const PROC_NET_TCP = [
  '  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode',
  '   0: 0100007F:8543 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 654321 1 0000 100',
  '   1: 0100007F:8543 0100007F:C1B4 01 00000000:00000000 00:00000000 00000000  1000        0 111111 1 0000 100', // ESTABLISHED, same port — excluded
  '   2: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 222222 1 0000 100', // LISTEN, different port (8080) — excluded
  '',
].join('\n');

test('listeningInodesForPort returns only the LISTEN socket inode on the target port', () => {
  assert.deepEqual(listeningInodesForPort(PROC_NET_TCP, 34115), ['654321']);
});

test('listeningInodesForPort returns nothing for a port with no listener', () => {
  assert.deepEqual(listeningInodesForPort(PROC_NET_TCP, 9999), []);
});

test('exeIsOurSidecar matches a plain path by basename', () => {
  assert.equal(exeIsOurSidecar('/usr/lib/aria/aria-server', 'aria-server'), true);
});

test('exeIsOurSidecar matches the per-run AppImage mount path', () => {
  assert.equal(
    exeIsOurSidecar('/tmp/.mount_aria.fnfJAIm/resources/aria-server', 'aria-server'),
    true,
  );
});

test('exeIsOurSidecar matches a replaced-on-disk binary ("(deleted)" suffix)', () => {
  assert.equal(exeIsOurSidecar('/opt/aria/aria-server (deleted)', 'aria-server'), true);
});

test('exeIsOurSidecar matches a Windows path/basename', () => {
  assert.equal(exeIsOurSidecar('C:\\Program Files\\aria.fm\\aria-server.exe', 'aria-server.exe'), true);
});

test('exeIsOurSidecar rejects a different binary and empty input', () => {
  assert.equal(exeIsOurSidecar('/usr/bin/some-other-server', 'aria-server'), false);
  assert.equal(exeIsOurSidecar('', 'aria-server'), false);
  assert.equal(exeIsOurSidecar(null, 'aria-server'), false);
});

test('pidsFromLsof parses one PID per line, ignoring blanks/garbage', () => {
  assert.deepEqual(pidsFromLsof('1234\n5678\n\n  \nnope\n'), [1234, 5678]);
});

test('pidsFromNetstat parses LISTENING rows for the target port only', () => {
  const out = [
    'Active Connections',
    '',
    '  Proto  Local Address          Foreign Address        State           PID',
    '  TCP    127.0.0.1:34115        0.0.0.0:0              LISTENING       4242',
    '  TCP    127.0.0.1:34115        127.0.0.1:50000        ESTABLISHED     4242', // not LISTENING
    '  TCP    0.0.0.0:8080           0.0.0.0:0              LISTENING       9999', // wrong port
  ].join('\n');
  assert.deepEqual(pidsFromNetstat(out, 34115), [4242]);
});
