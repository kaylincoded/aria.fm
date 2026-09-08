import { useEffect, useRef, useState } from "react";
import * as zoom from "../lib/zoom";
import { usePrefersReducedMotion } from "./PageStack";

// Zoom readout (aria.fm-js84). A keyboard zoom has no visible control to
// watch, so the only feedback is the whole UI changing size — which tells you
// something happened but not where you landed. The pill answers "what scale
// am I at now", then leaves.
//
// It enters from ABOVE the window edge rather than fading in place: sliding
// in from off-screen reads as a thing arriving to tell you something, and
// makes it obvious it's transient chrome rather than a new part of the page.
// Top centre because that's the one band no aria surface owns — the sidebar
// is left, the transport is bottom, and detail pages fill the middle.

const HOLD_MS = 1500;
const IN_MS = 260;
const OUT_MS = 200;
// The way in decelerates (it's arriving); the way out accelerates away. The
// same asymmetry the press states use.
const IN_EASE = "cubic-bezier(0.22, 1, 0.36, 1)";
const OUT_EASE = "cubic-bezier(0.4, 0, 1, 1)";

export function ZoomHud() {
  // null until the first change — the pill never shows on boot, only in
  // answer to something the user just did.
  const [value, setValue] = useState<number | null>(null);
  const [shown, setShown] = useState(false);
  const timer = useRef<number>(0);
  const reduced = usePrefersReducedMotion();

  useEffect(() => {
    if (!zoom.supported()) return;
    const off = zoom.subscribe((f) => {
      setValue(f);
      setShown(true);
      // Every step restarts the clock, so holding the chord down keeps the
      // readout up and it dismisses once you stop, not mid-gesture.
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => setShown(false), HOLD_MS);
    });
    return () => {
      off();
      window.clearTimeout(timer.current);
    };
  }, []);

  if (value === null) return null;

  return (
    <div
      className="fixed inset-x-0 top-0 z-[70] flex justify-center pointer-events-none"
      // aria-live, not a role=alert: worth announcing, never worth
      // interrupting. Screen readers get the new scale; nothing is stolen.
      role="status"
      aria-live="polite"
    >
      <div
        className="flex items-baseline gap-1.5 rounded-full border border-border bg-card/90 px-3.5 py-1.5 text-xs shadow-lg backdrop-blur-md"
        style={{
          // Parked fully clear of the top edge when hidden — 100% of its own
          // height plus the landing offset — so it never peeks while idle.
          transform: shown ? "translateY(12px)" : "translateY(-160%)",
          opacity: shown ? 1 : 0,
          transition: reduced
            ? "none"
            : shown
              ? `transform ${IN_MS}ms ${IN_EASE}, opacity ${IN_MS}ms ${IN_EASE}`
              : `transform ${OUT_MS}ms ${OUT_EASE}, opacity ${OUT_MS}ms ${OUT_EASE}`,
          willChange: "transform, opacity",
        }}
      >
        {/* Named, not a bare number: "125%" alone could be anything the app
            just did — volume, a match score. The label costs one word and
            removes the guess. Muted so the value still reads first. */}
        <span className="text-muted-foreground">Scale:</span>
        <span className="tabular-nums text-foreground/90">
          {zoom.label(value)}
        </span>
      </div>
    </div>
  );
}
