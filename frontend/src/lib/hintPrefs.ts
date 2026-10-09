// Live store for the hotkey-hint preference (Preferences ▸ General) plus
// the modifier-held state that drives "hold" mode. KeyCaps subscribes via
// useSyncExternalStore; every hint cap in the app reacts to one source.

import type { HotkeyHintMode } from "../types/ui";
import { isDarwinShell } from "./platform";

// Default "hold": caps render only while Ctrl/⌘ is down. Always-on caps made
// the sidebar read as a keyboard manual.
let mode: HotkeyHintMode = "hold";
let modifierHeld = false;

const listeners = new Set<() => void>();

function notify(): void {
  for (const fn of listeners) {
    try {
      fn();
    } catch (err) {
      // Keep notifying the rest, but don't hide the bug.
      console.error("hintPrefs listener threw:", err);
    }
  }
}

export function subscribeHints(fn: () => void): () => void {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

export function getHintMode(): HotkeyHintMode {
  return mode;
}

// setHintMode seeds from GetSettings at boot and applies Preferences
// changes live. Unknown/empty persisted values normalize to the "hold"
// default.
export function setHintMode(m: string | undefined): void {
  const next: HotkeyHintMode =
    m === "always" || m === "never" ? m : "hold";
  if (next === mode) return;
  mode = next;
  notify();
}

export function hintsVisible(): boolean {
  return mode === "always" || (mode === "hold" && modifierHeld);
}

// Modifier tracking for "hold" mode. Window-level and always installed —
// two listeners are cheaper than subscribe/teardown churn on mode flips.
// blur clears the flag so an alt-tab mid-hold doesn't wedge hints on.
function setHeld(v: boolean): void {
  if (v === modifierHeld) return;
  modifierHeld = v;
  if (mode === "hold") notify();
}

// The hold modifier is ⌘ on macOS and Ctrl elsewhere — matching only the
// platform's own key keeps Linux Super (which reports as "Meta") from
// triggering hints.
const holdKey = isDarwinShell() ? "Meta" : "Control";

window.addEventListener("keydown", (e) => {
  if (e.key === holdKey) setHeld(true);
});
window.addEventListener("keyup", (e) => {
  if (e.key === holdKey) setHeld(false);
});
window.addEventListener("blur", () => setHeld(false));
