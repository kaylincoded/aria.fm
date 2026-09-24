import { describe, expect, it } from "vitest";
import {
  fillTransform,
  thumbTransform,
  readClock,
  reconcile,
  seekClock,
  setRunning,
  SNAP_MS,
  startClock,
  type Clock,
} from "./progressGlide";

const DUR = 180_000;

/** Every position the clock reports between two instants, one frame apart. */
function trace(c: Clock, from: number, to: number, stepMs = 16): number[] {
  const out: number[] = [];
  for (let t = from; t <= to; t += stepMs) out.push(readClock(c, t, DUR));
  return out;
}

const nonDecreasing = (xs: number[]) => xs.every((x, i) => i === 0 || x >= xs[i - 1]);

describe("readClock", () => {
  it("advances at real speed while running", () => {
    const c = startClock(42_000, 1_000, true);
    expect(readClock(c, 1_000, DUR)).toBe(42_000);
    expect(readClock(c, 1_500, DUR)).toBe(42_500);
    expect(readClock(c, 3_000, DUR)).toBe(44_000);
  });

  it("does not move while paused, however long it is left", () => {
    const c = startClock(42_000, 1_000, false);
    expect(readClock(c, 61_000, DUR)).toBe(42_000);
  });

  it("stays inside the track", () => {
    expect(readClock(startClock(DUR - 100, 0, true), 10_000, DUR)).toBe(DUR);
    expect(readClock(startClock(0, 5_000, true), 0, DUR)).toBe(0);
  });
});

// The reconcile is the constraint the whole thing turns on: a glide that
// drifts from the real position and then jumps at the poll is worse than the
// staircase it replaced, because it is wrong for two seconds at a time rather
// than merely stepped. So the poll always wins — the only question is whether
// it wins by landing or by converging.
describe("reconcile", () => {
  it("lands immediately on a disagreement too big to be drift", () => {
    // Playing along at 10s when the poll says 40s: someone seeked.
    const c = startClock(10_000, 0, true);
    const next = reconcile(c, 40_000, 1_000, true, false, DUR);
    expect(readClock(next, 1_000, DUR)).toBe(40_000);
  });

  it("walks a small drift off instead of hopping", () => {
    const c = startClock(0, 0, true);
    // At t=1000 the bar shows 1000 and the poll says 1600: 600ms behind.
    const next = reconcile(c, 1_600, 1_000, true, false, DUR);

    // Continuous at the seam. A hop here IS the jump this exists to prevent.
    expect(readClock(next, 1_000, DUR)).toBeCloseTo(1_000, 6);
    // Still converging part-way through...
    const mid = readClock(next, 1_600, DUR);
    expect(mid).toBeGreaterThan(1_000);
    expect(mid).toBeLessThan(2_200);
    // ...and arrived by the end of the absorb, well before the next 2s poll.
    expect(readClock(next, 2_200, DUR)).toBeCloseTo(2_800, 6);
  });

  it("never runs backwards while absorbing, in either direction", () => {
    const ahead = reconcile(startClock(0, 0, true), 1_000 - SNAP_MS, 1_000, true, false, DUR);
    const behind = reconcile(startClock(0, 0, true), 1_000 + SNAP_MS, 1_000, true, false, DUR);
    // The worst case is the largest error that is still absorbed rather than
    // snapped: absorb it faster than real time and the bar has to reverse.
    expect(nonDecreasing(trace(ahead, 1_000, 5_000))).toBe(true);
    expect(nonDecreasing(trace(behind, 1_000, 5_000))).toBe(true);
  });

  it("lands on a track change even when the gap is small enough to absorb", () => {
    // The gap has to be under SNAP_MS or this proves nothing: a track change
    // usually jumps far enough to snap on size alone, and then `hard` is
    // never the reason. Here the old track was 400ms in and the new one
    // starts at 0 — a difference the drift path would happily glide away,
    // leaving the new song's first half-second showing the old one's
    // position. Identity is not a magnitude.
    const c = startClock(0, 0, true);
    expect(readClock(c, 400, DUR)).toBe(400);
    const next = reconcile(c, 0, 400, true, true, DUR);
    expect(readClock(next, 400, DUR)).toBe(0);
    expect(readClock(next, 500, DUR)).toBe(100);
  });

  it("lands rather than converging when nothing is playing", () => {
    // Converging needs a frame loop, and a paused player does not run one.
    const c = startClock(42_000, 0, false);
    const next = reconcile(c, 42_400, 1_000, false, false, DUR);
    expect(readClock(next, 1_000, DUR)).toBe(42_400);
    expect(readClock(next, 9_000, DUR)).toBe(42_400);
  });
});

describe("setRunning", () => {
  it("freezes where the bar is, not where the last poll left the anchor", () => {
    // The poll is up to two seconds behind a local pause. Re-anchoring on it
    // would step the bar backwards at the moment the button was pressed.
    const c = startClock(42_000, 0, true);
    const paused = setRunning(c, false, 1_700, DUR);
    expect(readClock(paused, 1_700, DUR)).toBe(43_700);
    expect(readClock(paused, 30_000, DUR)).toBe(43_700);
  });

  it("resumes from where it froze", () => {
    const paused = startClock(43_700, 1_700, false);
    const playing = setRunning(paused, true, 9_000, DUR);
    expect(readClock(playing, 9_000, DUR)).toBe(43_700);
    expect(readClock(playing, 10_000, DUR)).toBe(44_700);
  });

  it("leaves a clock already in that state alone", () => {
    const c = startClock(42_000, 0, true);
    expect(setRunning(c, true, 5_000, DUR)).toBe(c);
  });
});

describe("seekClock", () => {
  it("lands exactly and keeps playing", () => {
    const c = startClock(42_000, 0, true);
    const next = seekClock(c, 90_000, 1_000, DUR);
    expect(readClock(next, 1_000, DUR)).toBe(90_000);
    expect(readClock(next, 2_000, DUR)).toBe(91_000);
  });

  it("stays put when the seek happened while paused", () => {
    const next = seekClock(startClock(0, 0, false), 90_000, 1_000, DUR);
    expect(readClock(next, 5_000, DUR)).toBe(90_000);
  });

  it("cannot be dragged outside the track", () => {
    const c = startClock(0, 0, true);
    expect(readClock(seekClock(c, -5_000, 0, DUR), 0, DUR)).toBe(0);
    expect(readClock(seekClock(c, DUR + 5_000, 0, DUR), 0, DUR)).toBe(DUR);
  });
});

describe("fillTransform", () => {
  it("resolves a single frame of playback", () => {
    // The whole point of the glide: if one frame at 1x rounds to the same
    // transform as the last, the bar is stepping again — just in smaller
    // steps. (Whether the PAINT then resolves it is a pixel question, and
    // lives in e2e/progress-glide.spec.ts.)
    expect(fillTransform(42_000, DUR)).not.toBe(fillTransform(42_016, DUR));
  });

  it("is empty with no track and never leaves the track", () => {
    expect(fillTransform(42_000, 0)).toBe("translateX(-100.0000%)");
    expect(fillTransform(-1, DUR)).toBe("translateX(-100.0000%)");
    expect(fillTransform(DUR * 2, DUR)).toBe("translateX(0.0000%)");
  });
});

describe("thumbTransform", () => {
  it("resolves a single frame of playback", () => {
    // The thumb has to clear the same bar the fill does. It used to ride the
    // input's value, which is quantised to whole seconds twice over, so a
    // frame of travel moved it not at all and a second of travel moved it
    // about nine pixels at once (aria.fm-v27k).
    expect(thumbTransform(42_000, DUR)).not.toBe(thumbTransform(42_016, DUR));
  });

  it("tracks the fill exactly, offset by the hundred percent it is slid", () => {
    // Two elements, one position. If these ever disagree the dot separates
    // from the end of the line it is supposed to sit on.
    for (const ms of [0, 1, 4_321, 90_000, DUR - 1, DUR]) {
      const fill = Number(/\((-?[\d.]+)%\)/.exec(fillTransform(ms, DUR))![1]);
      const thumb = Number(/\((-?[\d.]+)%\)/.exec(thumbTransform(ms, DUR))![1]);
      expect(thumb).toBeCloseTo(fill + 100, 4);
    }
  });

  it("sits at the start with no track and never leaves the track", () => {
    expect(thumbTransform(42_000, 0)).toBe("translateX(0.0000%)");
    expect(thumbTransform(-1, DUR)).toBe("translateX(0.0000%)");
    expect(thumbTransform(DUR * 2, DUR)).toBe("translateX(100.0000%)");
  });
});
