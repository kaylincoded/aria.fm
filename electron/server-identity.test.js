'use strict';

const { test } = require('node:test');
const assert = require('node:assert/strict');
const crypto = require('crypto');

const {
  makeSecret,
  makeNonce,
  verifyProof,
  decideIdentity,
} = require('./server-identity');

// The same known answer internal/shellauth/shellauth_test.go asserts,
// computed by a third implementation (python hmac) rather than by either side.
// If the two drift apart, a packaged build's window never loads — and both
// suites would otherwise stay green, because nothing at runtime compares them.
const SECRET = '0123456789abcdef0123456789abcdef';
const NONCE = 'cafebabecafebabecafebabecafebabe';
const KNOWN_ANSWER = 'df1a09ec975204b7127bb8ab1f4734f91707de56ac034d206454a558db08e60c';

test('verifyProof accepts the cross-language known answer', () => {
  assert.equal(verifyProof(SECRET, NONCE, KNOWN_ANSWER), true);
});

test('a secret is not reused between launches', () => {
  const seen = new Set();
  for (let i = 0; i < 100; i++) seen.add(makeSecret());
  assert.equal(seen.size, 100);
  // 32 bytes hex. A shorter secret would still "work" and prove much less.
  assert.equal(makeSecret().length, 64);
});

test('a nonce is not reused between challenges', () => {
  const seen = new Set();
  for (let i = 0; i < 100; i++) seen.add(makeNonce());
  assert.equal(seen.size, 100);
  assert.equal(makeNonce().length, 64);
});

test('verifyProof rejects everything that is not the proof', () => {
  const good = crypto.createHmac('sha256', SECRET).update(NONCE).digest('hex');
  const cases = [
    ['wrong proof', SECRET, NONCE, '0'.repeat(64)],
    ['proof for another nonce', SECRET, 'f'.repeat(32), good],
    ['wrong secret', 'a'.repeat(32), NONCE, good],
    // timingSafeEqual throws on a length mismatch; these must be refusals,
    // not exceptions, or an impostor could crash the shell's load path
    // instead of merely failing it.
    ['truncated proof', SECRET, NONCE, good.slice(0, 32)],
    ['over-long proof', SECRET, NONCE, good + '00'],
    ['empty proof', SECRET, NONCE, ''],
    ['empty secret', '', NONCE, good],
    ['empty nonce', SECRET, '', good],
    ['proof is not a string', SECRET, NONCE, undefined],
    ['proof is an object', SECRET, NONCE, { toString: () => good }],
  ];
  for (const [name, s, n, p] of cases) {
    assert.equal(verifyProof(s, n, p), false, name);
  }
});

test('a packaged build refuses a responder that cannot prove itself', () => {
  const d = decideIdentity({ packaged: true, spawnedOwnSidecar: true, verified: false });
  assert.equal(d.load, false);
  assert.match(d.reason, /could not prove/);
});

test('a packaged build loads when the responder proves itself', () => {
  assert.equal(
    decideIdentity({ packaged: true, spawnedOwnSidecar: true, verified: true }).load,
    true,
  );
});

// Dev servers are started by hand and never receive our secret, so enforcing
// there would break `task dev` to defend a machine the attacker has already
// won. The decision still has to SAY it skipped, so a dev-mode pass is never
// mistaken for a verified one.
test('a dev build does not enforce, and says so', () => {
  const d = decideIdentity({
    packaged: false,
    spawnedOwnSidecar: true,
    verified: false,
    error: 'no proof',
  });
  assert.equal(d.load, true);
  assert.match(d.reason, /not enforced/);
});

test('with no sidecar of ours there is nothing to authenticate', () => {
  const d = decideIdentity({ packaged: true, spawnedOwnSidecar: false, verified: false });
  assert.equal(d.load, true);
  assert.match(d.reason, /shell-guard/);
});
