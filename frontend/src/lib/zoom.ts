// Display scale (aria.fm-js84).
//
// Zoom belongs to the screen you're sitting at, not to the account — a
// 4K laptop and a 1080p desktop signed into the same aria want different
// numbers — so it persists in localStorage next to the sidebar mode, not in
// backend settings.
//
// The mechanism is the shell's own zoom factor (webFrame), not a CSS
// transform: real zoom shrinks the layout viewport, so 100vh keeps meaning
// "the window" and the hero, the frost panel and the h-screen root all stay
// honest. A CSS `zoom` on :root would multiply those instead, and the app
// would grow past its own window at 125%.
//
// Outside the Electron shell (browser-served dev) there is nothing to drive:
// the browser's native Ctrl +/- already does exactly this, better. Callers
// check supported() and leave the platform's own zoom alone.

const KEY = "aria.zoom";

// Chromium's ladder, trimmed at both ends to the range where this layout
// still holds together: the sidebar rail and the transport bar have real
// minimum widths, and past 150% the now-playing bar starts eating the page.
export const ZOOM_STEPS = [0.8, 0.9, 1, 1.1, 1.25, 1.5] as const;
export const DEFAULT_ZOOM = 1;

interface ZoomShell {
  setZoom?: (factor: number) => Promise<void>;
}

function shell(): ZoomShell | undefined {
  return (window as unknown as { ariaShell?: ZoomShell }).ariaShell;
}

// supported answers whether WE own zoom here. False in a plain browser, where
// the platform owns it.
export function supported(): boolean {
  return typeof shell()?.setZoom === "function";
}

let factor = DEFAULT_ZOOM;
const listeners = new Set<(f: number) => void>();

function nearestStep(f: number): number {
  return ZOOM_STEPS.reduce((best, s) =>
    Math.abs(s - f) < Math.abs(best - f) ? s : best,
  );
}

function read(): number {
  try {
    const raw = localStorage.getItem(KEY);
    if (!raw) return DEFAULT_ZOOM;
    const n = Number.parseFloat(raw);
    if (!Number.isFinite(n)) return DEFAULT_ZOOM;
    return nearestStep(n);
  } catch {
    return DEFAULT_ZOOM;
  }
}

// silent skips the listener fan-out. Boot is the only silent apply: the HUD
// subscribes before App's boot effect runs (children mount first), so a
// notifying init would flash the zoom pill at every launch for anyone whose
// stored scale isn't the default (aria.fm-js84).
function apply(next: number, persist: boolean, silent = false): void {
  factor = next;
  shell()?.setZoom?.(next)?.catch?.(() => {});
  if (persist) {
    try {
      // Default is the absence of a preference, not a stored 1 — so a future
      // change of DEFAULT_ZOOM reaches everyone who never picked a scale.
      if (next === DEFAULT_ZOOM) localStorage.removeItem(KEY);
      else localStorage.setItem(KEY, String(next));
    } catch {
      /* private mode / storage off — the zoom still applies for this run */
    }
  }
  if (!silent) for (const fn of listeners) fn(next);
}

// init restores the stored scale at boot. Safe to call when unsupported: it
// records the value so the UI can still read it, and applies nothing.
export function init(): void {
  apply(read(), false, true);
}

export function get(): number {
  return factor;
}

export function set(next: number): void {
  apply(nearestStep(next), true);
}

// step moves one notch along the ladder. Clamps at the ends rather than
// wrapping — a zoom control that jumps from 150% to 80% is a trap.
export function step(direction: 1 | -1): void {
  const i = ZOOM_STEPS.indexOf(nearestStep(factor) as (typeof ZOOM_STEPS)[number]);
  const next = ZOOM_STEPS[Math.min(ZOOM_STEPS.length - 1, Math.max(0, i + direction))];
  if (next !== factor) apply(next, true);
  else ping();
}

export function reset(): void {
  if (factor !== DEFAULT_ZOOM) apply(DEFAULT_ZOOM, true);
  else ping();
}

// ping re-announces the current scale without changing it. A keypress at
// either end of the ladder, or mod+0 while already at 100%, still gets an
// answer — silence reads as a dropped keystroke, not as a limit
// (aria.fm-js84).
function ping(): void {
  for (const fn of listeners) fn(factor);
}

export function subscribe(fn: (f: number) => void): () => void {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export function label(f: number = factor): string {
  return `${Math.round(f * 100)}%`;
}
