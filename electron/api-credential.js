'use strict';

// The per-launch credential every caller of the sidecar's /api and /ws must
// present (aria.fm-hl3n.6). See internal/apicred for the server side and the
// threat model.
//
// Deliberately NOT derived from the shell secret: /health?nonce=… returns
// HMAC(shell secret, nonce) for any nonce a caller picks, so anything of that
// form can be read by whoever reaches the port.

const crypto = require('crypto');

const FORMAT = /^[0-9a-f]{32,128}$/;

/** A fresh credential: 256 bits, lowercase hex (internal/apicred's format). */
function makeCredential() {
  return crypto.randomBytes(32).toString('hex');
}

/**
 * The credential for this launch: one the parent process supplied in
 * ARIA_API_CREDENTIAL, if well formed, otherwise a fresh one.
 *
 * Accepting a parent's credential grants nothing new: the launcher already
 * controls this process's environment. It lets a harness such as
 * scripts/signin-proof-run.sh hand one value to its observer and the app.
 */
function resolveCredential(env) {
  const supplied = env && env.ARIA_API_CREDENTIAL;
  return typeof supplied === 'string' && FORMAT.test(supplied) ? supplied : makeCredential();
}

/**
 * Whether a renderer frame may receive the credential. Only the sidecar's own
 * origin qualifies; a page the window was navigated to gets nothing, even
 * though the same preload runs there.
 *
 * Compares parsed origins, not string prefixes: "http://127.0.0.1:34115.evil"
 * and "http://127.0.0.1:341150" must not pass for "http://127.0.0.1:34115".
 */
function mayReceiveCredential(frameUrl, serverOrigin) {
  if (typeof frameUrl !== 'string' || typeof serverOrigin !== 'string') return false;
  let frame;
  let server;
  try {
    frame = new URL(frameUrl);
    server = new URL(serverOrigin);
  } catch {
    return false;
  }
  return frame.origin === server.origin;
}

module.exports = { makeCredential, resolveCredential, mayReceiveCredential };
