// outage-view.mjs — turn a stream of recorded websocket frames into a view
// that CANNOT report stale state as current (aria.fm-o8dt, aria.fm-tebo).
//
// This exists because the observation harness for aria.fm-tebo reproduced the
// defect it was measuring. Its progress line read the last `playback:state`
// frame it had received and printed `playing=true` for all 152 seconds of an
// outage during which no frame arrived at all — which is precisely what the
// app's now-playing bar was doing, and precisely the thing the run was
// supposed to detect. A harness that goes quiet in the same way as the system
// under test cannot observe that system going quiet.
//
// So a reading here is never a bare value. It is a value plus its age, and
// past the freshness window the value is withheld rather than repeated.

/**
 * How long a `playback:state` may go unrefreshed before it stops counting as
 * current.
 *
 * The backend's emit loop polls every 2s, so one missed tick is ordinary
 * jitter and three in a row is not. Deliberately far below the 15s HTTP
 * timeout that produces the gap: the point is to notice before the backend
 * has even finished failing.
 */
export const STALE_AFTER_MS = 6000;

/** The most recent frame of a topic, or null. */
export function lastFrame(frames, event) {
  let out = null;
  for (const f of frames) {
    if (f && f.event === event && (!out || f.t > out.t)) out = f;
  }
  return out;
}

/**
 * What is known about playback right now, as distinct from what was last
 * heard.
 *
 * Returns `isPlaying: null` when the last frame is older than staleAfterMs.
 * The last known value is still available as `lastKnownIsPlaying`, but under a
 * name no caller can mistake for the present tense.
 */
export function playbackView(frames, now, staleAfterMs = STALE_AFTER_MS) {
  const last = lastFrame(frames, "playback:state");
  if (!last) {
    return {
      known: false,
      stale: false,
      isPlaying: null,
      lastKnownIsPlaying: null,
      ageMs: null,
      why: "never received a playback:state",
    };
  }
  const ageMs = now - last.t;
  const stale = ageMs > staleAfterMs;
  const lastKnownIsPlaying = Boolean(last.data && last.data.is_playing);
  return {
    known: !stale,
    stale,
    isPlaying: stale ? null : lastKnownIsPlaying,
    lastKnownIsPlaying,
    ageMs,
    why: stale ? `last playback:state was ${(ageMs / 1000).toFixed(1)}s ago` : null,
  };
}

/**
 * One line for a log, which is where the original mistake actually happened —
 * the data was right, the rendering of it was confident.
 *
 * A stale reading renders as UNKNOWN and says how long it has been. It never
 * renders `playing=true` from a frame it cannot vouch for.
 */
export function renderPlayback(view) {
  if (!view.known && view.ageMs === null) return `playing=UNKNOWN (${view.why})`;
  if (view.stale) {
    return `playing=UNKNOWN (${view.why}; last known ${view.lastKnownIsPlaying})`;
  }
  return `playing=${view.isPlaying} (${(view.ageMs / 1000).toFixed(1)}s ago)`;
}

/**
 * Frames received in a window, by topic. A window with nothing but
 * `aria:heartbeat` in it is the signature of an app that is up and is being
 * told nothing — the shape both outage runs produced.
 */
export function framesIn(frames, fromT, toT) {
  const counts = {};
  for (const f of frames) {
    if (f.t < fromT || f.t > toT) continue;
    counts[f.event] = (counts[f.event] || 0) + 1;
  }
  return counts;
}

/** True when a window carried nothing but heartbeats. */
export function onlyHeartbeats(counts) {
  const keys = Object.keys(counts);
  return keys.length > 0 && keys.every((k) => k === "aria:heartbeat");
}
