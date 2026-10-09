'use strict';

// Security decision for the shell's load step (aria.fm-9d8, part of the
// anti-impersonation work in aria.fm-36u).
//
// The shell renders whatever HTML is served on 127.0.0.1:34115, so a squatter
// on that port gets our trusted window as a phishing surface. A packaged build
// loads only when we launched our own sidecar and it is still alive. Dev builds
// stay permissive because the server is routinely started by hand.
//
// This is bookkeeping, not proof the responder is our child; the HMAC
// handshake in server-identity.js (aria.fm-36u) is the second layer.
//
// @param {{packaged: boolean, spawnedOwnSidecar: boolean, sidecarAlive: boolean}} state
// @returns {{load: boolean, reason: string}}
function decideLoad(state) {
  const { packaged, spawnedOwnSidecar, sidecarAlive } = state;

  if (!packaged) {
    return { load: true, reason: 'dev build: permissive (server may be started by hand)' };
  }
  if (!spawnedOwnSidecar) {
    return {
      load: false,
      reason:
        'packaged build launched no sidecar (binary missing or spawn failed); ' +
        'refusing to load a pre-existing listener on the port',
    };
  }
  if (!sidecarAlive) {
    return {
      load: false,
      reason: 'packaged sidecar exited before load; the responder on the port is not ours',
    };
  }
  return { load: true, reason: 'packaged build owns a live sidecar' };
}

module.exports = { decideLoad };
