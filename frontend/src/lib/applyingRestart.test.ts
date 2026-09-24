import { describe, expect, it } from "vitest";
import {
  applyingStep,
  type ApplyEvent,
  type ApplyPhase,
} from "./applyingRestart";
import type { SessionLifecycle } from "../types/ui";

// aria.fm-5s81. The ordering here is the whole point of the phase machine, and
// it is invisible in a rendered component. Two moments are easy to mistake for
// the end of an apply and are not:
//
//   the `connected` still describing the session being torn down, and
//   the `connected` of the new session, which is issued BEFORE the resume play
//   and several hundred ms before any audio.
//
// Ending on either leaves the note gone and the room silent, which is the
// state the note exists to prevent.

const session = (state: SessionLifecycle | undefined): ApplyEvent => ({
  kind: "session",
  state,
});
const playing: ApplyEvent = { kind: "playing" };

describe("applyingStep", () => {
  it("ignores everything while idle", () => {
    for (const s of ["connected", "connecting", "reconnecting", "idle"] as const) {
      expect(applyingStep("idle", session(s), true)).toBe("idle");
    }
    expect(applyingStep("idle", playing, true)).toBe("idle");
  });

  it("does not finish on the connected state that is still the OLD session", () => {
    expect(applyingStep("asked", session("connected"), true)).toBe("asked");
  });

  it("moves to restarting once the session actually leaves connected", () => {
    expect(applyingStep("asked", session("connecting"), true)).toBe("restarting");
    expect(applyingStep("asked", session("reconnecting"), true)).toBe("restarting");
  });

  it("waits for audio after the new session connects", () => {
    // The gap this test names: resumeAfterReconnect is only STARTED by the
    // connect, and then waits for the device and makes a round trip.
    expect(applyingStep("restarting", session("connected"), true)).toBe("resuming");
  });

  it("ends on audio, not on the connect", () => {
    expect(applyingStep("resuming", playing, true)).toBe("idle");
  });

  it("ends at the connect when no music is owed", () => {
    // Toggled while paused: resumeAfterReconnect drops a snapshot whose
    // wasPlaying is false, so no player:playing is ever coming and waiting for
    // one would hold the control until the timeout.
    expect(applyingStep("restarting", session("connected"), false)).toBe("idle");
  });

  it("ignores audio that belongs to the session being torn down", () => {
    expect(applyingStep("asked", playing, true)).toBe("asked");
    expect(applyingStep("restarting", playing, true)).toBe("restarting");
  });

  it("stays put on a state that never arrived", () => {
    const phases: ApplyPhase[] = ["asked", "restarting", "resuming"];
    for (const p of phases) {
      expect(applyingStep(p, session(undefined), true)).toBe(p);
    }
  });

  it("gives up when no session is coming back", () => {
    for (const s of ["disconnected", "idle", "premium-required", "not-registered"] as const) {
      expect(applyingStep("asked", session(s), true)).toBe("idle");
      expect(applyingStep("resuming", session(s), true)).toBe("idle");
    }
  });

  it("walks the whole real sequence, and ends on the music", () => {
    // What the backend actually emits for an apply-restart that resumes:
    // the click lands while connected, fastRestart brings the session up
    // again, and audio follows the connect by a few hundred ms.
    const seen: ApplyPhase[] = [];
    let phase: ApplyPhase = "asked";
    for (const e of [session("connected"), session("connecting"), session("connected"), playing]) {
      phase = applyingStep(phase, e, true);
      seen.push(phase);
    }
    expect(seen).toEqual(["asked", "restarting", "resuming", "idle"]);
  });
});
