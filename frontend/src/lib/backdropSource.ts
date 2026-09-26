// The user's own backdrop, as a URL the browser can cache (aria.fm-vq11).
//
// There is no stored "a backdrop is set" flag and deliberately none: the file
// on disk is the only truth, and a second copy of it can disagree (see
// aria.fm-6bn0). Presence is answered by the image loading or not.
//
// The version exists for one case the browser cannot handle on its own:
// replacing the image within a session. The path never changes, so the <img>
// already on screen would keep its decoded copy; POST /backdrop returns the
// new validator and setBackdropVersion threads it into the URL.

import { useSyncExternalStore } from "react";

export const BACKDROP_PATH = "/backdrop";

let version = "";
const listeners = new Set<() => void>();

/** Point every mounted backdrop at the newly stored image. */
export function setBackdropVersion(next: string): void {
  if (next === version) return;
  version = next;
  for (const l of listeners) l();
}

function subscribe(l: () => void): () => void {
  listeners.add(l);
  return () => listeners.delete(l);
}

function snapshot(): string {
  return version;
}

/**
 * The URL to render, re-rendering the caller when the stored image changes.
 *
 * Unversioned on first paint on purpose: the server sends an ETag and
 * must-revalidate, so a reload gets a conditional request and a 304 rather
 * than a fresh download. A cache-busting query on every load would throw that
 * away for nothing.
 */
export function useBackdropURL(): string {
  const v = useSyncExternalStore(subscribe, snapshot, snapshot);
  return v ? `${BACKDROP_PATH}?v=${encodeURIComponent(v)}` : BACKDROP_PATH;
}
