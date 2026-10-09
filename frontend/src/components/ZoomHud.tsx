import { useEffect, useRef, useState } from "react";
import * as zoom from "../lib/zoom";
import { usePrefersReducedMotion } from "./PageStack";

// Zoom readout (aria.fm-js84). A keyboard zoom has no visible control, so
// this pill shows the scale you landed on, then leaves. It slides in from
// above so it reads as transient chrome, at top center, the one band no other
// surface owns.

const HOLD_MS = 1500;
const IN_MS = 260;
const OUT_MS = 200;
// Decelerate in, accelerate out, like the press states.
const IN_EASE = "cubic-bezier(0.22, 1, 0.36, 1)";
const OUT_EASE = "cubic-bezier(0.4, 0, 1, 1)";

export function ZoomHud() {
  // null until the first change, so the pill never shows on boot.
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
      // Polite status, not role=alert: worth announcing, never interrupting.
      role="status"
      aria-live="polite"
    >
      <div
        className="flex items-baseline gap-1.5 rounded-full border border-border bg-card/90 px-3.5 py-1.5 text-xs shadow-lg backdrop-blur-md"
        style={{
          // Parked fully clear of the top edge so it never peeks while idle.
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
        {/* Labeled: a bare "125%" could be volume or anything else. */}
        <span className="text-muted-foreground">Scale:</span>
        <span className="tabular-nums text-foreground/90">
          {zoom.label(value)}
        </span>
      </div>
    </div>
  );
}
