'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const { makeCredential, resolveCredential, mayReceiveCredential } = require('./api-credential');

const ORIGIN = 'http://127.0.0.1:34115';

test('credentials are 64 lowercase hex chars and unique', () => {
  const a = makeCredential();
  const b = makeCredential();
  assert.match(a, /^[0-9a-f]{64}$/);
  assert.notEqual(a, b);
});

test('only the sidecar origin receives the credential', () => {
  const cases = [
    [`${ORIGIN}/`, true],
    [`${ORIGIN}/index.html#credential=x`, true],
    [`${ORIGIN}`, true],
    ['http://localhost:34115/', false], // same port, different origin
    ['http://127.0.0.1:34116/', false],
    ['http://127.0.0.1:341150/', false], // prefix match would pass this
    ['http://127.0.0.1:34115.evil.example/', false],
    ['https://127.0.0.1:34115/', false],
    ['https://evil.example/', false],
    ['file:///home/user/x.html', false],
    ['about:blank', false],
    ['', false],
    [undefined, false],
  ];
  for (const [url, want] of cases) {
    assert.equal(mayReceiveCredential(url, ORIGIN), want, String(url));
  }
});

test('a well-formed parent credential is used; anything else is replaced', () => {
  const supplied = 'ab'.repeat(32);
  assert.equal(resolveCredential({ ARIA_API_CREDENTIAL: supplied }), supplied);
  for (const bad of [undefined, '', 'short', 'AB'.repeat(32), `${supplied}\n`, 'zz'.repeat(32)]) {
    const got = resolveCredential({ ARIA_API_CREDENTIAL: bad });
    assert.notEqual(got, bad);
    assert.match(got, /^[0-9a-f]{64}$/);
  }
  assert.match(resolveCredential(undefined), /^[0-9a-f]{64}$/);
});
