import { useSyncExternalStore } from "react";

// Tracks whether a "Start radio" station is currently playing. Radio plays
// as a bare track list (me/player/play URIs[]), which carries no Spotify
// context — so this can't be read off playback state. Instead the backend
// emits radio:started / radio:stopped (see app.StartRadio / clearRadio) and
// App wires them into this store.

let active = false;
let seed = "";
const listeners = new Set<() => void>();

function notify(): void {
  for (const fn of listeners) {
    try {
      fn();
    } catch (err) {
      // Keep notifying the rest, but don't hide the bug.
      console.error("radioState listener threw:", err);
    }
  }
}

// setStarted / setStopped are called from App's event subscriptions.
export function setStarted(seedURI: string): void {
  active = true;
  seed = seedURI;
  notify();
}

export function setStopped(): void {
  if (!active) return;
  active = false;
  seed = "";
  notify();
}

export function seedURI(): string {
  return seed;
}

function subscribe(fn: () => void): () => void {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

// useRadioActive reflects whether a radio station is currently playing.
export function useRadioActive(): boolean {
  return useSyncExternalStore(
    subscribe,
    () => active,
    () => active,
  );
}
