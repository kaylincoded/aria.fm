// reachability.ts: what the top strip and the now-playing bar show during a
// connectivity outage, kept pure so it can be asserted (aria.fm-o8dt,
// aria.fm-a8t).
//
// `session:state` tracks the librespot session, which can stay `connected`
// for minutes after the network is gone. The backend reports reachability as
// a second axis (app/reachability.go). Rules:
//
//   - "The backend cannot reach Spotify" is not "the librespot session
//     dropped"; the UI must not claim the wrong one.
//   - Nothing blanks and nothing unmounts (aria.fm-jabx, aria.fm-qdud).
//   - A reading that cannot be vouched for says so rather than echoing the
//     last thing it heard.

import type { SessionLifecycle, SessionStatePayload } from "../types/ui";

/** Mirrors app.ReachState. */
export type ReachState = "unknown" | "ok" | "lost";

/** Mirrors app.ReachStatePayload. */
export interface ReachStatePayload {
  state: ReachState;
  /**
   * Wall clock of the last poll Spotify answered, or 0 if it never has.
   *
   * An instant, not an age: callers age it against their own `now`, so the
   * single frame that opens an outage stays correct for its whole length.
   */
  last_ok_unix_ms: number;
  failures: number;
  last_error?: string;
}

/** What the strip at the top of the main pane is showing, if anything. */
export type StripKind =
  | "reconnecting"
  | "disconnected"
  | "connecting"
  | "unreachable"
  | null;

/**
 * Which strip wins.
 *
 * `revealed` carries ConnectionBanner's delays for the session states so a
 * fast bring-up or reconnect never flashes. The unreachable strip is
 * deliberately not delayed: the backend already waits 10s, against a ~15s
 * budget from the cable.
 *
 * Order is severity; session states describe a link that is actually down.
 * The axes barely overlap, which `stripIsUnambiguous` pins.
 */
export function stripKind(
  session: SessionStatePayload | null,
  reach: ReachStatePayload | null,
  revealed: { connecting: boolean; reconnecting: boolean },
): StripKind {
  if (session?.state === "disconnected") return "disconnected";
  if (session?.state === "reconnecting" && revealed.reconnecting) {
    return "reconnecting";
  }
  if (session?.state === "connecting" && revealed.connecting) return "connecting";
  if (reach?.state === "lost") return "unreachable";
  return null;
}

/**
 * Whether the backend can be reporting an outage at the same time as a
 * session state that also describes one.
 *
 * The backend only polls while the session is connected, so a `lost` reading
 * alongside any other session state would mean both axes describe one event.
 */
export function stripIsUnambiguous(
  sessionState: SessionLifecycle | undefined,
  reachState: ReachState | undefined,
): boolean {
  if (reachState !== "lost") return true;
  return sessionState === "connected";
}

/** How long ago Spotify last answered, or null when it never has. */
export function reachAgeMs(
  reach: ReachStatePayload | null,
  now: number,
): number | null {
  if (!reach || !reach.last_ok_unix_ms) return null;
  return Math.max(0, now - reach.last_ok_unix_ms);
}

/**
 * The sentence on the strip, verbatim.
 *
 * The observation harness (scripts/outage-observe.mjs) classifies by matching
 * this line, so the wording is part of a contract. It says "retrying" because
 * the backend is, every two seconds; a retry button would offer what is
 * already happening.
 */
export function reachBannerLabel(ageMs: number | null): string {
  if (ageMs === null) return "Can't reach Spotify — retrying.";
  return `Can't reach Spotify — retrying. Last response ${fmtAge(ageMs)} ago.`;
}

/** Ages render in whole seconds under a minute, then m/s. */
export function fmtAge(ms: number): string {
  const total = Math.floor(ms / 1000);
  if (total < 60) return `${total}s`;
  const m = Math.floor(total / 60);
  const s = total % 60;
  return s === 0 ? `${m}m` : `${m}m ${s}s`;
}

// === the transport reading ===

/**
 * What the transport is allowed to do (aria.fm-o8dt).
 *
 *   live     — a backend process holds this playback; everything works.
 *   down     — the backend process itself is unreachable.
 *   carried  — a backend is back, but `playback` came from a process that died.
 *   stale    — the backend is alive and cannot reach Spotify. The track stays;
 *              the position is withheld, since it was last confirmed earlier.
 */
export type TransportMode = "live" | "down" | "carried" | "stale";

export function transportMode(
  backendDown: boolean,
  carried: boolean,
  reachLost: boolean,
): TransportMode {
  // Order is by how little is known. A dead backend subsumes a Spotify
  // outage: if the process is gone, its last word about Spotify is as stale
  // as everything else it said.
  if (backendDown) return "down";
  if (carried) return "carried";
  if (reachLost) return "stale";
  return "live";
}

/** What the elapsed-time readout shows when it cannot be vouched for. */
export const UNVOUCHED_TIME = "--:--";

/**
 * The elapsed position, or null when nothing can vouch for it.
 *
 * Staleness comes from the backend rather than frame timing, so there is no
 * freshness window to tune. `displayMs` is still returned, as `lastKnownMs`,
 * a name no caller can read as the present tense.
 */
export function progressReading(
  displayMs: number,
  transport: TransportMode,
): { ms: number | null; lastKnownMs: number; vouched: boolean } {
  const vouched = transport !== "stale";
  return { ms: vouched ? displayMs : null, lastKnownMs: displayMs, vouched };
}

/**
 * The tooltip on the withheld readout. It names the last confirmed position:
 * the value is not wrong, merely not current.
 */
export function progressTitle(
  lastKnownMs: number,
  ageMs: number | null,
  fmt: (ms: number) => string,
): string {
  const at = fmt(lastKnownMs);
  if (ageMs === null) return `Position unconfirmed — last known ${at}`;
  return `Position unconfirmed for ${fmtAge(ageMs)} — last known ${at}`;
}
