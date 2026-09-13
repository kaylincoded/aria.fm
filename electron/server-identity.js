'use strict';

// Proves the responder on 127.0.0.1:34115 is the sidecar WE spawned
// (aria.fm-36u, safeguard #2).
//
// electron/shell-guard.js is safeguard #1: in packaged builds, refuse to load
// unless we launched a sidecar and it is still alive. That is bookkeeping
// about our own process, and it cannot tell our child from a squatter once
// the child is gone — nor can the health poll, since {"ok":true} is trivially
// faked.
//
// So the shell mints a per-launch secret, hands it to the sidecar in its
// environment at spawn (never on the command line, which is world-readable in
// /proc and in `ps`), and before loading anything requires the responder to
// return HMAC-SHA256(secret, freshNonce). An attacker who can bind the port
// but cannot read our child's environment cannot answer.
//
// This does NOT stop a full same-user attacker, who can read the environment,
// the keyring, or simply replace the binary. It closes the band below that:
// a sandboxed app, a compromised dependency, a zombie listener, another local
// user on a shared host.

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
 * timingSafeEqual throws on a length mismatch, so lengths are compared first —
 * and both sides are compared as raw buffers of a fixed expected width rather
 * than as strings, so a truncated or over-long proof is a mismatch rather than
 * an exception.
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
 * The policy mirrors decideLoad deliberately: a packaged build fails closed, a
 * dev build does not. In dev the server is routinely started by hand — by
 * `task dev`, by a test harness, by a developer in another terminal — and that
 * server never received our secret, so it CANNOT pass. Failing closed there
 * would break the normal development loop to defend against an attacker who,
 * on a developer's own machine, has already lost the relevant game.
 *
 * `spawnedOwnSidecar` false means we never handed anyone a secret, so there is
 * nothing to verify and the question belongs to decideLoad, not here.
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
