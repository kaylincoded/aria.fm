import { useCallback, useLayoutEffect, useRef, useState } from "react";

// The playback clock behind the seek bar (aria.fm-yvdb).
//
// The bar used to advance by adding 250ms to a state value on a 250ms
// interval: four visible steps a second, plus a fifth and larger one every
// two seconds when emitLoop's poll (app/app.go:3035) reset it. Shortening the
// interval only buys smaller steps at four times the re-render rate, and FAST
// is a standing requirement here — a progress bar is not worth 60 React
// renders a second.
//
// So the position stops being state that ticks. It is an ANCHOR — a position
// and the instant it was true — read against the monotonic clock whenever a
// frame needs it. Reading is pure and allocates nothing, so the frame loop
// writes one custom property on one element and React is left out of it.
// Component state moves once a second, which is all the timestamp beside the
// bar can show anyway.

/** Where the bar is, and when that was true. */
export interface Clock {
  /** Track position in ms, at `takenAt`. */
  anchorMs: number;
  /** A `performance.now()` reading. Monotonic; wall time is not. */
  takenAt: number;
  /** Signed disagreement (what was shown − what was true) still being walked off. */
  offsetMs: number;
  /** How long that walk-off takes, measured from `takenAt`. 0 when there is none. */
  absorbMs: number;
  /** Whether the anchor advances with the clock. */
  running: boolean;
}

/**
 * Past this much disagreement with the poll, it is not drift: it is a seek, a
 * track change or a stall, and the bar lands on the polled value at once.
 * Gliding toward something a second away would leave the bar wrong for the
 * whole glide, which is worse than the staircase ever was.
 */
export const SNAP_MS = 1000;

/**
 * A drift is walked off over twice its own size, so the bar converges at half
 * speed at most and never runs backwards to do it. (Absorb faster than 1x and
 * a display that is ahead of the truth would have to reverse.)
 */
export const ABSORB_RATIO = 2;

/** Floor on the walk-off, so a tiny correction is still a glide and not a hop. */
export const MIN_ABSORB_MS = 250;

/**
 * How often a reduced-motion bar steps. The timestamp beside it changes once a
 * second and nothing finer is legible there, so that is the cadence: one
 * repaint, one render, no frame loop at all.
 */
export const REDUCED_TICK_MS = 1000;

function clamp(v: number, lo: number, hi: number): number {
  return v < lo ? lo : v > hi ? hi : v;
}

export function startClock(positionMs: number, now: number, running: boolean): Clock {
  return {
    anchorMs: Math.max(0, positionMs),
    takenAt: now,
    offsetMs: 0,
    absorbMs: 0,
    running,
  };
}

/** The position to draw at `now`. Same clock, same instant, same answer. */
export function readClock(c: Clock, now: number, durationMs: number): number {
  const elapsed = Math.max(0, now - c.takenAt);
  const base = c.running ? c.anchorMs + elapsed : c.anchorMs;
  const left =
    c.absorbMs > 0 ? c.offsetMs * Math.max(0, 1 - elapsed / c.absorbMs) : 0;
  return clamp(base + left, 0, Math.max(0, durationMs));
}

/**
 * Fold in an authoritative reading. The poll always wins; the only question is
 * whether it wins by landing or by converging.
 *
 * `hard` is for an identity change — a different track — where there is no
 * drift to speak of, only a different song.
 */
export function reconcile(
  c: Clock,
  truthMs: number,
  now: number,
  running: boolean,
  hard: boolean,
  durationMs: number,
): Clock {
  const truth = Math.max(0, truthMs);
  const error = readClock(c, now, durationMs) - truth;
  // Nothing moving means nothing to converge with: a frozen bar easing toward
  // a new value would need a frame loop, and a paused player has no reason to
  // run one.
  if (hard || !running || !c.running || Math.abs(error) > SNAP_MS) {
    return { anchorMs: truth, takenAt: now, offsetMs: 0, absorbMs: 0, running };
  }
  return {
    anchorMs: truth,
    takenAt: now,
    offsetMs: error,
    absorbMs: Math.max(MIN_ABSORB_MS, Math.abs(error) * ABSORB_RATIO),
    running,
  };
}

/**
 * Play or pause. The bar freezes where it IS rather than where the last poll
 * said it was: a local pause is instant and the poll is up to two seconds
 * behind it, so re-anchoring on the poll here would step the bar backwards at
 * the exact moment the user pressed the button. The next poll reconciles.
 */
export function setRunning(
  c: Clock,
  running: boolean,
  now: number,
  durationMs: number,
): Clock {
  if (c.running === running) return c;
  return {
    anchorMs: readClock(c, now, durationMs),
    takenAt: now,
    offsetMs: 0,
    absorbMs: 0,
    running,
  };
}

/** A position the user chose. Local truth, ahead of any poll, and never absorbed. */
export function seekClock(
  c: Clock,
  positionMs: number,
  now: number,
  durationMs: number,
): Clock {
  return startClock(clamp(positionMs, 0, Math.max(0, durationMs)), now, c.running);
}

/**
 * Where the filled part of the seek line sits, as the transform written to
 * `.seek-fill > i` (globals.css). Full width, slid left by whatever is not
 * played yet: -100% is empty, 0% is the end of the track.
 *
 * It is a transform and not a gradient stop, a width, or a scale, because
 * those three all snap to whole pixels — measured, six sub-pixel steps
 * rendering two images. A bar that can only move a pixel at a time ticks about
 * eight times a second at this width, whatever the value behind it is doing.
 * Only a composited translation gets the leading edge filtered, and a filtered
 * edge is what reads as continuous when the thing itself is moving slower than
 * one pixel per frame.
 *
 * Four decimals: on a wide window one pixel is about 0.04% of the bar, and one
 * frame at 1x on a three-minute track is 0.009%. Round any coarser and the
 * glide quantises back into steps — a smaller staircase, which is the thing
 * this is not supposed to be.
 */
export function fillTransform(positionMs: number, durationMs: number): string {
  const pct = durationMs > 0 ? clamp((positionMs / durationMs) * 100, 0, 100) : 0;
  return `translateX(${(pct - 100).toFixed(4)}%)`;
}

/**
 * Where the drag thumb sits, as the transform written to `.seek-thumb > i`
 * (globals.css). The element is the full width of the bar, so a percentage
 * translate resolves against that width and P% puts its left edge — and the
 * dot centred on it — P% along.
 *
 * It exists for the same reason `.seek-fill > i` does, one level up. The thumb
 * used to be the native range thumb, positioned from the input's `value`, and
 * that value is quantised twice: `displayMs` moves once a second by design, and
 * `step={1000}` snaps a range input's value to whole seconds regardless. At a
 * wide window and a three-minute track that is a nine-pixel jump once a second,
 * riding a line that is moving continuously beside it (aria.fm-v27k).
 *
 * Four decimals for the same reason fillTransform uses them: round any coarser
 * and the glide quantises back into steps.
 */
export function thumbTransform(positionMs: number, durationMs: number): string {
  const pct = durationMs > 0 ? clamp((positionMs / durationMs) * 100, 0, 100) : 0;
  return `translateX(${pct.toFixed(4)}%)`;
}

const nowMs = () => performance.now();

export interface GlideOpts {
  /** The authoritative position from the last poll. */
  positionMs: number;
  /** Track identity. A change here is a new song, not a disagreement. */
  trackKey: string | null;
  durationMs: number;
  playing: boolean;
  /** True while the user is dragging the thumb; the drag owns the bar. */
  scrubbing: boolean;
  reduced: boolean;
}

export interface Glide {
  /** Attach to `.seek-fill > i`. The hook owns that element's transform outright. */
  ref: (node: HTMLElement | null) => void;
  /** Attach to `.seek-thumb > i`. Owned outright too, and for the same reason. */
  thumbRef: (node: HTMLElement | null) => void;
  /**
   * The position for anything React renders — the input's value and the
   * timestamp. Moves once a second, not once a frame.
   */
  displayMs: number;
  /** Where the bar is right now, without waiting for a render. */
  read(): number;
  /** The user put it here. */
  seek(ms: number): void;
  /** Mid-drag. Paints the proposed position without disturbing the clock. */
  scrub(ms: number): void;
}

export function useProgressGlide(o: GlideOpts): Glide {
  const { positionMs, trackKey, durationMs, playing, scrubbing, reduced } = o;

  const clock = useRef<Clock | null>(null);
  if (clock.current === null) clock.current = startClock(positionMs, nowMs(), playing);

  const [displayMs, setDisplayMs] = useState(positionMs);
  const node = useRef<HTMLElement | null>(null);
  const thumbNode = useRef<HTMLElement | null>(null);
  const lastSecond = useRef(-1);

  // Read by effects that must not re-run when these change: a duration
  // arriving, or is_playing flipping, is not a reason to restart a reconcile.
  const durationRef = useRef(durationMs);
  durationRef.current = durationMs;
  const playingRef = useRef(playing);
  playingRef.current = playing;
  const scrubbingRef = useRef(scrubbing);
  scrubbingRef.current = scrubbing;

  // The single writer of the fill's transform. React deliberately does NOT
  // render it: a re-render re-applying the once-a-second value would flick the
  // bar backwards for one frame every time the second changed.
  const paint = useCallback((ms: number, force: boolean) => {
    if (node.current) {
      node.current.style.transform = fillTransform(ms, durationRef.current);
    }
    if (thumbNode.current) {
      thumbNode.current.style.transform = thumbTransform(ms, durationRef.current);
    }
    const second = Math.floor(ms / 1000);
    if (force || second !== lastSecond.current) {
      lastSecond.current = second;
      setDisplayMs(ms);
    }
  }, []);

  const read = useCallback(
    () => readClock(clock.current!, nowMs(), durationRef.current),
    [],
  );

  // A callback ref rather than an object one, so the element is painted the
  // moment it attaches. Nothing else would draw it: the effects below only run
  // when their inputs change, and a remount changes none of them.
  const ref = useCallback((el: HTMLElement | null) => {
    node.current = el;
    if (el) {
      el.style.transform = fillTransform(
        readClock(clock.current!, nowMs(), durationRef.current),
        durationRef.current,
      );
    }
  }, []);

  // The thumb attaches the same way and for the same reason.
  const thumbRef = useCallback((el: HTMLElement | null) => {
    thumbNode.current = el;
    if (el) {
      el.style.transform = thumbTransform(
        readClock(clock.current!, nowMs(), durationRef.current),
        durationRef.current,
      );
    }
  }, []);

  // The poll is authoritative (emitLoop, app/app.go:3035). Deps are the two
  // things it can tell us, deliberately narrow — the same pair the interval
  // this replaced watched.
  const seenKey = useRef(trackKey);
  useLayoutEffect(() => {
    // A drag outranks the poll, exactly as it did before.
    if (scrubbingRef.current) return;
    const hard = trackKey !== seenKey.current;
    seenKey.current = trackKey;
    const t = nowMs();
    clock.current = reconcile(
      clock.current!,
      positionMs,
      t,
      playingRef.current,
      hard,
      durationRef.current,
    );
    paint(readClock(clock.current, t, durationRef.current), true);
  }, [positionMs, trackKey, paint]);

  useLayoutEffect(() => {
    const t = nowMs();
    clock.current = setRunning(clock.current!, playing, t, durationRef.current);
    paint(readClock(clock.current, t, durationRef.current), true);
  }, [playing, paint]);

  // The frame loop, and the only thing in here that runs per frame. It writes
  // one string to one element; React renders once a second, from paint().
  useLayoutEffect(() => {
    const tick = () => paint(readClock(clock.current!, nowMs(), durationRef.current), false);
    // Draw on mount and on every change of shape — a paused or dragged bar
    // still has to be drawn, it just has nothing to animate.
    tick();
    if (scrubbing || !playing) return;
    if (reduced) {
      const id = window.setInterval(tick, REDUCED_TICK_MS);
      return () => window.clearInterval(id);
    }
    let raf = 0;
    const frame = () => {
      tick();
      raf = requestAnimationFrame(frame);
    };
    raf = requestAnimationFrame(frame);
    return () => cancelAnimationFrame(raf);
  }, [scrubbing, playing, reduced, durationMs, paint]);

  const seek = useCallback(
    (ms: number) => {
      const t = nowMs();
      clock.current = seekClock(clock.current!, ms, t, durationRef.current);
      paint(readClock(clock.current, t, durationRef.current), true);
    },
    [paint],
  );

  const scrub = useCallback(
    (ms: number) => {
      // The clock is untouched: a drag is not where the player is, it is where
      // the user is proposing to put it. commitSeek turns it into a seek.
      paint(clamp(ms, 0, durationRef.current), true);
    },
    [paint],
  );

  return { ref, thumbRef, displayMs, read, seek, scrub };
}
