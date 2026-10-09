'use strict';

// Respawn policy for the Go sidecar (aria.fm-zj0k).
//
// The shell restarts a dead sidecar and re-runs the /health gate; this module
// holds the attempt ceiling and backoff as pure functions. Bounded, because a
// sidecar that dies on startup (missing library, port taken, corrupt cache)
// would otherwise spin forever. After the ceiling we tell the user.

/** Attempts allowed per crash episode before we give up and tell the user. */
const MAX_ATTEMPTS = 5;

/** First backoff step; each attempt doubles up to BACKOFF_MAX_MS. */
const BACKOFF_BASE_MS = 500;
const BACKOFF_MAX_MS = 8_000;

// A sidecar that ran this long before dying was a one-off crash, not a startup
// failure. Its death starts a fresh episode, so a stable app never exhausts its
// budget over days of uptime.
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
 * Normally not (aria.fm-ry1t): the renderer's document outlives the sidecar
 * and lib/wsEvents reconnects its event socket, so view state survives. The
 * exception is a window no longer on our page (chrome-error://, about:blank,
 * nothing loaded), where nothing will reconnect. Matched on origin, not
 * prefix, so a look-alike origin does not pass.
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
