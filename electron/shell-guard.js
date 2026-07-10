'use strict';

// Security decision for the shell's load step (aria.fm-9d8, part of the
// anti-impersonation work in aria.fm-36u).
//
// The shell renders whatever HTML is served on 127.0.0.1:34115. If an attacker
// kills our server (or wins the startup race) and squats that port, the old
// flow would happily load their page into our trusted, contextIsolated window
// — a phishing surface. In a packaged build we therefore load only when we
// launched our own sidecar and it is still alive; otherwise we fail closed
// rather than connect to a pre-existing listener.
//
// Dev builds stay permissive: the server is routinely started by hand, so a
// missing/own-less sidecar is expected there.
//
// This does NOT cryptographically prove the port responder is our child (a
// same-machine attacker who read our app-data could still impersonate) — that
// stronger guarantee is the handshake tracked in aria.fm-36u. This is the
// cheap, high-value first layer.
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
