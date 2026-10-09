// outage-view.mjs — turn a stream of recorded websocket frames into a view
// that CANNOT report stale state as current (aria.fm-o8dt, aria.fm-tebo).
//
// A harness that echoes the last frame it heard goes quiet the same way the
// app does, and cannot observe it. So a reading is a value plus its age, and
// past the freshness window the value is withheld rather than repeated.

/**
 * How long a `playback:state` may go unrefreshed before it stops counting as
 * current. The emit loop polls every 2s, so this allows two missed ticks, and
 * sits well below the 15s HTTP timeout so staleness shows before the backend
 * finishes failing.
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
 * heard. Returns `isPlaying: null` when the last frame is older than
 * staleAfterMs; the old value stays available as `lastKnownIsPlaying`.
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
 * One line for a log. A stale reading renders as UNKNOWN with its age, never
 * as `playing=true`.
 */
export function renderPlayback(view) {
  if (!view.known && view.ageMs === null) return `playing=UNKNOWN (${view.why})`;
  if (view.stale) {
    return `playing=UNKNOWN (${view.why}; last known ${view.lastKnownIsPlaying})`;
  }
  return `playing=${view.isPlaying} (${(view.ageMs / 1000).toFixed(1)}s ago)`;
}

/**
 * Frames received in a window, by topic. Nothing but `aria:heartbeat` means
 * the app is up and being told nothing.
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
