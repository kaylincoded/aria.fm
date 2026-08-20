'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const { openSidecarLog, rotateIfLarge, splitLines } = require('./sidecar-log');

/** Fresh scratch directory per test; node:test tears the tmp entries down with the OS. */
function tmpdir() {
  return fs.mkdtempSync(path.join(os.tmpdir(), 'aria-sidecar-log-'));
}

test('splitLines emits whole lines and carries the trailing fragment', () => {
  const first = splitLines('', 'alpha\nbeta\ngam');
  assert.deepEqual(first.lines, ['alpha', 'beta']);
  assert.equal(first.carry, 'gam');

  const second = splitLines(first.carry, 'ma\n');
  assert.deepEqual(second.lines, ['gamma']);
  assert.equal(second.carry, '');
});

test('splitLines handles CRLF, so windows sidecar output does not keep stray \\r', () => {
  assert.deepEqual(splitLines('', 'a\r\nb\r\n').lines, ['a', 'b']);
});

test('rotateIfLarge leaves a small file alone', () => {
  const dir = tmpdir();
  const file = path.join(dir, 'x.log');
  fs.writeFileSync(file, 'small');
  assert.equal(rotateIfLarge(file, 1024), false);
  assert.equal(fs.existsSync(`${file}.1`), false);
});

test('rotateIfLarge moves an oversized file aside and keeps one generation', () => {
  const dir = tmpdir();
  const file = path.join(dir, 'x.log');
  fs.writeFileSync(`${file}.1`, 'ancient');
  fs.writeFileSync(file, 'x'.repeat(100));

  assert.equal(rotateIfLarge(file, 10), true);
  assert.equal(fs.existsSync(file), false);
  assert.equal(fs.readFileSync(`${file}.1`, 'utf8').length, 100, 'the older .1 is discarded');
});

test('rotateIfLarge is a no-op (not a throw) when the file does not exist', () => {
  assert.equal(rotateIfLarge(path.join(tmpdir(), 'absent.log'), 1), false);
});

test('openSidecarLog creates its directory and appends output verbatim', () => {
  const dir = path.join(tmpdir(), 'logs');
  const log = openSidecarLog({ dir, name: 's.log' });
  assert.ok(log);
  log.write('hello\n');
  log.write('world\n');
  log.close();
  assert.equal(fs.readFileSync(log.file, 'utf8'), 'hello\nworld\n');
});

test('openSidecarLog appends across opens and rotates when oversized', () => {
  const dir = tmpdir();
  const first = openSidecarLog({ dir, name: 's.log', maxBytes: 8 });
  first.write('0123456789');
  first.close();

  const second = openSidecarLog({ dir, name: 's.log', maxBytes: 8 });
  second.write('fresh');
  second.close();

  assert.equal(fs.readFileSync(second.file, 'utf8'), 'fresh');
  assert.equal(fs.readFileSync(`${second.file}.1`, 'utf8'), '0123456789');
});

test('note() stamps shell-side lifecycle lines with the injected clock', () => {
  const dir = tmpdir();
  const log = openSidecarLog({
    dir,
    name: 's.log',
    clock: () => new Date('2026-08-19T16:00:00.000Z'),
  });
  log.note('sidecar spawned');
  log.close();
  assert.match(fs.readFileSync(log.file, 'utf8'), /\[aria-shell 2026-08-19T16:00:00\.000Z\] sidecar spawned/);
});

test('tail() keeps only the most recent lines', () => {
  const log = openSidecarLog({ dir: tmpdir(), name: 's.log', tailLines: 3 });
  log.write('one\ntwo\nthree\nfour\nfive\n');
  assert.equal(log.tail(), 'three\nfour\nfive');
  log.close();
});

test('tail() includes an unterminated final line — a panic can die mid-line', () => {
  const log = openSidecarLog({ dir: tmpdir(), name: 's.log', tailLines: 5 });
  log.write('panic: runtime error\ngoroutine 1 [running]:\n\tno newline here');
  assert.match(log.tail(), /no newline here$/);
  log.close();
});

test('tail() is empty, not undefined, before any output arrives', () => {
  const log = openSidecarLog({ dir: tmpdir(), name: 's.log' });
  assert.equal(log.tail(), '');
  log.close();
});

test('openSidecarLog returns null rather than throwing on an unusable directory', () => {
  const dir = tmpdir();
  const blocker = path.join(dir, 'notadir');
  fs.writeFileSync(blocker, 'file where a directory should be');
  assert.equal(openSidecarLog({ dir: blocker, name: 's.log' }), null);
});

test('write() after close() does not throw — the shell must survive a dead fd', () => {
  const log = openSidecarLog({ dir: tmpdir(), name: 's.log' });
  log.close();
  assert.doesNotThrow(() => log.write('late\n'));
  assert.doesNotThrow(() => log.note('later'));
  assert.doesNotThrow(() => log.close());
});
