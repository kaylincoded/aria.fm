// reachability.ts — the two questions the top strip and the now-playing bar
// have to answer during a connectivity outage, kept pure so they can be
// asserted (aria.fm-o8dt, aria.fm-a8t).
//
// THE BUG THIS IS THE FRONTEND HALF OF. ConnectionBanner renders off
// `session:state`, which tracks the librespot session. Five live outages
// measured what a pulled cable does to that state: nothing, for 357.7s, then
// 530.8s, then nothing at all across a fifteen-minute total blackout with
// audio playing. So for the whole of an outage the app looked healthy, and
// the now-playing bar sat on a track frozen at 0:04 of 8:01 while the network
// was gone — both halves of that are in one screenshot in
// docs/verification/aria.fm-a8t.md.
//
// The backend now reports a second axis (app/reachability.go). This decides
// what to do with it, and the rules it will not break are the ones the
// evidence names:
//
//   - The two conditions are genuinely different and the UI must not claim
//     the wrong one. "The backend cannot reach Spotify" is not "the librespot
//     session dropped".
//   - Nothing blanks and nothing unmounts. aria.fm-jabx made the blocked
//     state cover its subtree rather than swap it, aria.fm-qdud is the bug
//     where the library lost its scroll, and the library held 791 tracks at
//     scroll position through every one of the five runs. It keeps doing that.
//   - A reading that cannot be vouched for says so rather than echoing the
//     last thing it heard. That is scripts/outage-view.mjs's whole lesson,
//     learned when the observation harness printed `playing=true` for 152
//     seconds in which no frame arrived — the same mistake, in the
//     instrument, as the one it was built to measure.

import type { SessionLifecycle, SessionStatePayload } from "../types/ui";

/** Mirrors app.ReachState. */
export type ReachState = "unknown" | "ok" | "lost";

/** Mirrors app.ReachStatePayload. */
export interface ReachStatePayload {
  state: ReachState;
  /**
   * Wall clock of the last poll Spotify answered, or 0 if it never has.
   *
   * An instant and not an age, because an age is only true at the moment it
   * is sent. Everything below ages it against the caller's own `now`, which
   * is why a fifteen-minute outage stays correctly described by the single
   * frame that opened it.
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
 * `revealed` carries the two deliberate delays ConnectionBanner applies to
 * the session states so a fast bring-up or a 3-second reconnect never
 * flashes. There is no third entry: the unreachable strip is NOT delayed, and
 * that is a requirement rather than an omission. The backend already waits
 * 10s before calling an outage, and the ticket's budget is ~15s from the
 * cable; a 4000ms reveal on top would spend the rest of it and miss.
 *
 * Order is severity, and the session states come first because they describe
 * a link that is actually down rather than one that is merely unanswered. In
 * practice the two axes barely overlap — the backend reports `unknown` unless
 * the session is connected, since it stops polling otherwise — and
 * `stripIsUnambiguous` below pins that so the ordering can never silently
 * start mattering.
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
 * alongside any other session state would mean the two axes had drifted into
 * describing the same event twice — which is the "UI claims the wrong
 * condition" failure this whole change exists to avoid.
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
 * Kept here rather than inline in the component for two reasons. The
 * observation harness classifies what it sees by matching the rendered line
 * (scripts/outage-observe.mjs), so the wording is part of the contract
 * between the fix and its proof; and a run's record quotes the sentence
 * rather than a classification, because a classification is the harness's
 * opinion and the sentence is what was on the screen.
 *
 * It says "retrying" because the backend genuinely is, every two seconds —
 * this is not a state that waits for the user, and offering a retry button
 * for it would be offering to do the thing already happening.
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
 * What the transport is allowed to do. `stale` is new (aria.fm-o8dt).
 *
 *   live     — a backend process holds this playback; everything works.
 *   down     — the backend process itself is unreachable.
 *   carried  — a backend is back, but `playback` came from a process that died.
 *   stale    — the backend is alive and cannot reach Spotify. The bar keeps
 *              its track, because the track is still what is loaded and that
 *              does not rot. The POSITION does: it is a number last confirmed
 *              some time ago, and during the measured outages it sat on
 *              screen looking current for minutes at a stretch.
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
 * This is playbackView() from scripts/outage-view.mjs, moved into the product.
 * The harness withholds a frame-derived reading past its freshness window and
 * renders it as UNKNOWN; the difference here is only that the staleness is
 * reported by the backend rather than inferred from frame arrival times, so
 * there is no second freshness window to tune and disagree about.
 *
 * `displayMs` is still returned as `lastKnownMs` — under a name no caller can
 * read as the present tense, which is the same trick and for the same reason.
 */
export function progressReading(
  displayMs: number,
  transport: TransportMode,
): { ms: number | null; lastKnownMs: number; vouched: boolean } {
  const vouched = transport !== "stale";
  return { ms: vouched ? displayMs : null, lastKnownMs: displayMs, vouched };
}

/**
 * The tooltip on the withheld readout. It names the last confirmed position
 * rather than hiding it — the value is not wrong, it is merely not current,
 * and a user mid-track wants to know which.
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
