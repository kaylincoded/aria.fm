'use strict';

// The per-launch credential every caller of the sidecar's /api and /ws must
// present (aria.fm-hl3n.6). See internal/apicred for the server side and the
// threat model.
//
// The shell mints it, hands it to the sidecar in its environment, and gives
// it to its own renderer over IPC. It is deliberately NOT derived from the
// shell secret: the sidecar's /health?nonce=… returns HMAC(shell secret,
// nonce) for any nonce a caller picks, so anything of that form can be read
// by whoever reaches the port.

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
 * Accepting a parent's credential grants nothing new: whoever launches this
 * process already controls its environment, binary and lifetime. It lets a
 * harness that starts an observer before the app (scripts/signin-proof-run.sh
 * attaches to the event stream first, so it misses nothing) hand both the
 * same value. A malformed value is ignored rather than trusted.
 */
function resolveCredential(env) {
  const supplied = env && env.ARIA_API_CREDENTIAL;
  return typeof supplied === 'string' && FORMAT.test(supplied) ? supplied : makeCredential();
}

/**
 * Whether a renderer frame may receive the credential. Only a frame showing
 * the sidecar's own origin qualifies, so a page the window was somehow
 * navigated to (a link, a redirect) gets nothing, even though the same
 * preload runs there.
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
