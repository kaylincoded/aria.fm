// A session restart the user asked for, tracked so a control can say it is
// working (aria.fm-5s81).
//
// Some preferences are fixed into librespot when the player is built, so the
// only way to apply them is to stop the session and start a new one. Playback
// stops and comes back a few seconds later at the same position
// (aria.fm-hk2b). That gap is unavoidable until aria.fm-oy56; what is avoidable
// is the user having no idea why the music stopped.
//
// ConnectionBanner cannot be the thing that says so: it delays its reveal by
// 3-4s on purpose, so that a reconnect the network forced on the user does not
// flash a spinner for something they never did. A restart they asked for is the
// opposite case — they are looking straight at the control and want an answer
// now — so the control itself answers.
import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "./events";
import * as backend from "./backend";
import type { SessionLifecycle } from "../types/ui";

// The phases of one apply.
//
//   idle       nothing in flight
//   asked      the call returned; the session has not visibly moved yet
//   restarting the session has left `connected`, so the restart is real
//   resuming   the session is back and the resume play is on its way
//
// `asked` exists because at the moment of the click the session is still
// `connected`. Clearing on the next `connected` we see would end the applying
// state on a stale event that describes the session we are tearing down, and
// the control would settle a beat before the music stops — worse than silence,
// because it says finished about something that has not started.
//
// `resuming` exists because `connected` is not the end either. The resume play
// is issued FROM the connect (resumeAfterReconnect runs on
// EventSessionConnected), and only then waits for the device and makes the
// round trip. Ending on `connected` retires the note a beat early and leaves a
// silence with nothing on screen accounting for it — which is the whole thing
// the note exists to prevent.
export type ApplyPhase = "idle" | "asked" | "restarting" | "resuming";

// What the machine reacts to: a session lifecycle change, or audio actually
// starting. Two topics, because "the session is up" and "the music is back"
// are different moments and this is exactly the gap between them.
export type ApplyEvent =
  | { kind: "session"; state: SessionLifecycle | undefined }
  | { kind: "playing" };

// Lifecycle states that no further event will rescue: nothing is coming back
// on its own, so holding the control hostage helps nobody.
const TERMINAL: ReadonlySet<string> = new Set([
  "idle",
  "disconnected",
  "premium-required",
  "not-registered",
]);

// applyingStep folds one event into the phase. Pure, so the ordering it
// encodes is asserted directly rather than through a rendered component.
//
// expectResume says whether music is owed at the end. A toggle flipped while
// paused restarts the session and resumes nothing — resumeAfterReconnect drops
// snapshots whose wasPlaying is false — so waiting for audio there would hold
// the note until the timeout for a resume that is never coming.
export function applyingStep(
  phase: ApplyPhase,
  event: ApplyEvent,
  expectResume: boolean,
): ApplyPhase {
  if (phase === "idle") return phase;

  if (event.kind === "playing") {
    // Only ends an apply that was waiting on audio. A player:playing arriving
    // mid-teardown belongs to the session being torn down.
    return phase === "resuming" ? "idle" : phase;
  }

  const { state } = event;
  if (!state) return phase;
  if (TERMINAL.has(state)) return "idle";
  if (state === "connected") {
    if (phase === "asked") return "asked"; // still the old session
    if (phase === "restarting") return expectResume ? "resuming" : "idle";
    return phase;
  }
  // connecting / reconnecting: the session is down, whatever it was doing.
  return "restarting";
}

// How long to hold the control before giving up on ever seeing the apply
// finish. A restart refused inside the FFI, a resume that never lands, or a
// sign-out racing the apply all produce no further event at all; without this
// the control stays disabled for the rest of the session.
export const APPLY_TIMEOUT_MS = 20_000;

// useApplyingRestart returns whether an apply is in flight, and a function to
// run one. The callback is the backend call that requests the restart.
//
// begin() resolves once the request itself is answered — the applying state
// outlives it, and clears when the music is back.
export function useApplyingRestart(): {
  applying: boolean;
  begin: (request: () => Promise<void>) => Promise<void>;
} {
  const [phase, setPhase] = useState<ApplyPhase>("idle");
  // Read inside the subscriptions without re-subscribing on every transition.
  const phaseRef = useRef<ApplyPhase>("idle");
  phaseRef.current = phase;
  const expectResumeRef = useRef(false);

  // Deliberately the idle-ness and not the phase: the transitions between
  // asked, restarting and resuming must NOT tear these subscriptions down and
  // re-arm them, or the timeout would measure the last leg of the apply
  // instead of the whole of it.
  const inFlight = phase !== "idle";

  useEffect(() => {
    if (!inFlight) return;
    const step = (event: ApplyEvent) => {
      const next = applyingStep(phaseRef.current, event, expectResumeRef.current);
      if (next !== phaseRef.current) setPhase(next);
    };
    const offSession = Events.On("session:state", (ev) => {
      const state = (ev.data as { state?: SessionLifecycle } | undefined)?.state;
      step({ kind: "session", state });
    });
    const offPlaying = Events.On("player:playing", () => step({ kind: "playing" }));
    const timer = setTimeout(() => setPhase("idle"), APPLY_TIMEOUT_MS);
    return () => {
      offSession();
      offPlaying();
      clearTimeout(timer);
    };
  }, [inFlight]);

  const begin = useCallback(async (request: () => Promise<void>) => {
    // A restart with no live session is a no-op in the backend: the preference
    // is persisted and takes effect at the next sign-in. Nothing will stop, so
    // nothing should claim to be applying.
    let live = false;
    let playing = false;
    try {
      const [session, playback] = await Promise.all([
        backend.GetSessionState(),
        backend.CurrentPlaybackSnapshot(),
      ]);
      live = session.state === "connected" || session.state === "connecting";
      playing = playback?.is_playing ?? false;
    } catch {
      // These reads are a nicety. If either fails, run the request anyway and
      // let the session lifecycle — and the timeout — bound the note.
      live = true;
      playing = false;
    }
    expectResumeRef.current = playing;
    if (live) setPhase("asked");
    try {
      await request();
    } catch (e) {
      setPhase("idle");
      throw e;
    }
  }, []);

  return { applying: inFlight, begin };
}
