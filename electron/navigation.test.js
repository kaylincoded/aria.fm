'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const { newWindowDecision, mayNavigate } = require('./navigation');

const ORIGIN = 'http://127.0.0.1:34115';

test('new windows: only plain https goes to the system browser', () => {
  const cases = [
    ['https://aria.fm', 'open-external'],
    ['https://gitlab.com/cmdly/aria.fm/-/releases', 'open-external'],
    ['http://example.org', 'deny'],
    ['javascript:void(0)', 'deny'],
    ['file:///etc/hostname', 'deny'],
    ['data:text/plain,hi', 'deny'],
    ['https://user:pw@example.org/', 'deny'],
    ['https://localhost/x', 'deny'],
    ['https://127.0.0.1/x', 'deny'],
    ['https://[::1]/x', 'deny'],
    ['about:blank', 'deny'],
    ['', 'deny'],
    [undefined, 'deny'],
  ];
  for (const [url, want] of cases) {
    assert.equal(newWindowDecision(url), want, String(url));
  }
});

test('the app window stays on the sidecar origin', () => {
  const cases = [
    [`${ORIGIN}/`, true],
    [`${ORIGIN}/#credential=x`, true],
    ['http://127.0.0.1:34116/', false],
    ['http://localhost:34115/', false],
    ['https://example.org/', false],
    ['file:///etc/hostname', false],
    ['', false],
  ];
  for (const [url, want] of cases) {
    assert.equal(mayNavigate(url, ORIGIN), want, String(url));
  }
});
