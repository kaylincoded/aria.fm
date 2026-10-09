'use strict';

// Proves the responder on 127.0.0.1:34115 is the sidecar WE spawned
// (aria.fm-36u, safeguard #2; shell-guard.js is #1). The shell hands the
// sidecar a per-launch secret in its environment and requires
// HMAC-SHA256(secret, freshNonce) before loading anything.
//
// This does NOT stop a same-user attacker, who can read the environment or
// replace the binary. It stops a sandboxed app, a compromised dependency, a
// zombie listener, or another local user on a shared host.

const crypto = require('crypto');

const SECRET_BYTES = 32;
const NONCE_BYTES = 32;

/** A per-launch secret. Hex so it survives an environment variable intact. */
function makeSecret() {
  return crypto.randomBytes(SECRET_BYTES).toString('hex');
}

/** A fresh challenge. Random per check, so a captured proof cannot be replayed. */
function makeNonce() {
  return crypto.randomBytes(NONCE_BYTES).toString('hex');
}

/**
 * Constant-time check that `proof` is the HMAC the holder of `secret` would
 * produce for `nonce`.
 *
 * timingSafeEqual throws on a length mismatch, so lengths are compared first:
 * a truncated or over-long proof is a mismatch, not an exception.
 */
function verifyProof(secret, nonce, proof) {
  if (typeof secret !== 'string' || typeof nonce !== 'string' || typeof proof !== 'string') {
    return false;
  }
  if (!secret || !nonce || !proof) return false;
  const want = crypto.createHmac('sha256', secret).update(nonce).digest('hex');
  if (want.length !== proof.length) return false;
  return crypto.timingSafeEqual(Buffer.from(want, 'utf8'), Buffer.from(proof, 'utf8'));
}

/**
 * Whether to load, given the outcome of the challenge.
 *
 * Mirrors decideLoad: a packaged build fails closed, a dev build does not,
 * because a hand-started dev server never received our secret.
 * `spawnedOwnSidecar` false leaves nothing to verify; decideLoad owns that case.
 *
 * @param {{packaged: boolean, spawnedOwnSidecar: boolean, verified: boolean, error?: string}} state
 * @returns {{load: boolean, reason: string}}
 */
function decideIdentity(state) {
  const { packaged, spawnedOwnSidecar, verified, error } = state;

  if (!spawnedOwnSidecar) {
    return { load: true, reason: 'no sidecar of ours to authenticate; shell-guard owns this case' };
  }
  if (verified) {
    return { load: true, reason: 'responder proved it holds this launch\'s secret' };
  }
  if (!packaged) {
    return {
      load: true,
      reason: `dev build: identity check failed (${error || 'no proof'}) but not enforced`,
    };
  }
  return {
    load: false,
    reason: `responder on the port could not prove it is our sidecar (${error || 'no proof'})`,
  };
}

module.exports = { makeSecret, makeNonce, verifyProof, decideIdentity, SECRET_BYTES, NONCE_BYTES };
