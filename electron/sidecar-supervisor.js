'use strict';

// Respawn policy for the Go sidecar (aria.fm-zj0k).
//
// Before this, any sidecar death permanently bricked the running app: the
// Electron shell and renderer stayed alive, so the UI still looked fine, while
// every backend call failed at the network layer with an opaque 'Failed to
// fetch' toast. The only cure was quitting and relaunching by hand.
//
// The shell now restarts the sidecar and re-runs the /health gate. This module
// holds the decision — attempt ceiling and backoff — as pure functions so the
// policy is testable without spawning processes.
//
// Bounded, not infinite: a sidecar that dies on startup (missing library, port
// permanently taken, corrupt cache) would otherwise spin forever. After the
// ceiling we stop and tell the user, which is still strictly better than the
// silent brick.

/** Attempts allowed per crash episode before we give up and tell the user. */
const MAX_ATTEMPTS = 5;

/** First backoff step; each attempt doubles up to BACKOFF_MAX_MS. */
const BACKOFF_BASE_MS = 500;
const BACKOFF_MAX_MS = 8_000;

// A sidecar that ran this long before dying was not a startup failure — it was
// a one-off crash (both observed deaths came hours into a session). Treat the
// next death as a fresh episode so a stable app never exhausts its budget over
// days of uptime.
const HEALTHY_UPTIME_MS = 60_000;

/**
 * Backoff before attempt N (0-indexed): 500ms, 1s, 2s, 4s, 8s, capped.
 *
 * @param {number} attempt  how many respawns we have already tried this episode
 * @returns {number} delay in milliseconds
 */
function backoffMs(attempt) {
  const n = Math.max(0, Math.floor(attempt));
  return Math.min(BACKOFF_BASE_MS * 2 ** n, BACKOFF_MAX_MS);
}

/**
 * True if a sidecar that stayed up `uptimeMs` counts as having been healthy, so
 * its death starts a new crash episode with a full attempt budget.
 *
 * @param {number} uptimeMs
 * @returns {boolean}
 */
function isFreshEpisode(uptimeMs) {
  return Number(uptimeMs) >= HEALTHY_UPTIME_MS;
}

/**
 * Decide whether to respawn the sidecar after an unexpected exit.
 *
 * Deliberately indifferent to the exit code: a clean exit(0) we did not ask for
 * leaves the app just as broken as a panic, so both are respawned. The exits we
 * DO expect (our own stopServer, app quit) are filtered by the caller before it
 * gets here — see `intentional` / `quitting`.
 *
 * @param {object} state
 * @param {number} state.attempt              respawns already tried this episode
 * @param {boolean} [state.quitting]          the app is shutting down
 * @param {boolean} [state.intentional]       we killed it ourselves
 * @param {number} [state.maxAttempts]
 * @returns {{respawn: boolean, delayMs: number, reason: string}}
 */
function decideRespawn(state) {
  const { attempt = 0, quitting = false, intentional = false, maxAttempts = MAX_ATTEMPTS } = state;

  if (quitting) {
    return { respawn: false, delayMs: 0, reason: 'app is quitting' };
  }
  if (intentional) {
    return { respawn: false, delayMs: 0, reason: 'shell stopped the sidecar deliberately' };
  }
  if (attempt >= maxAttempts) {
    return {
      respawn: false,
      delayMs: 0,
      reason: `sidecar failed to stay up after ${maxAttempts} restart attempts`,
    };
  }
  return {
    respawn: true,
    delayMs: backoffMs(attempt),
    reason: `restart attempt ${attempt + 1} of ${maxAttempts}`,
  };
}

/**
 * Whether the window must be navigated back to the app after a recovery.
 *
 * Normally not (aria.fm-ry1t): the renderer's document outlives the sidecar.
 * Only its event socket dropped, and lib/wsEvents reconnects that on its own,
 * so scroll position, the active tab and every loaded page survive. The shell
 * used to park the window on a local interstitial and reload the UI once the
 * respawn succeeded; the reload threw all of that away for nothing — the
 * playback state it was "unavoidable" for lived in the sidecar either way.
 *
 * The exception is a window no longer showing our page: Chromium's own error
 * page (chrome-error://) after a navigation hit the dead port, about:blank,
 * or nothing loaded at all. Nothing in there will reconnect, so that is the
 * one case that still needs a loadURL. Matched on origin, not prefix, so a
 * deep link under our origin passes and a look-alike origin does not.
 *
 * @param {string | null | undefined} currentURL webContents.getURL()
 * @param {string} origin                         the sidecar's origin
 * @returns {boolean}
 */
function rendererNeedsReload(currentURL, origin) {
  if (!currentURL) return true;
  try {
    return new URL(currentURL).origin !== origin;
  } catch {
    return true; // unparseable — whatever it is, it is not our page
  }
}

module.exports = {
  BACKOFF_BASE_MS,
  BACKOFF_MAX_MS,
  HEALTHY_UPTIME_MS,
  MAX_ATTEMPTS,
  backoffMs,
  decideRespawn,
  isFreshEpisode,
  rendererNeedsReload,
};
