import { useEffect, useState } from "react";
import { idbDelete, idbGet, idbPut, idbTouch } from "./idbCache";
import type { Album, Artist } from "../types/spotify";

// Browser-tier LRU for Spotify cover-art URLs.
//
// Why: the Wails webview doesn't promise an aggressive HTTP cache, so
// long scrolling lists (Library, Search, Queue) can re-fetch the same
// covers many times. We blob-cache them ourselves keyed by URL, share
// one in-flight fetch per URL, and evict the oldest blobs once we cross
// the capacity bound.
//
// Capacity is in entries, not bytes — Spotify covers are typically
// 50-100 KB encoded, so 200 entries ≈ 10-20 MB of blob memory. That's
// well within the budget called out in M1.E's acceptance ("~100 MB even
// after scrolling through thousands of rows").

interface Entry {
  url: string;
  blobURL: string;
}

class ImageLRU {
  private map = new Map<string, Entry>();
  private inflight = new Map<string, Promise<string>>();

  constructor(private capacity: number) {}

  // peek returns a cached blob URL synchronously, promoting it to most-
  // recently-used. Returns undefined on miss. Promoting on peek is what
  // keeps the currently-rendered covers from being evicted by background
  // scrolling activity.
  peek(url: string): string | undefined {
    const hit = this.map.get(url);
    if (!hit) return undefined;
    this.map.delete(url);
    this.map.set(url, hit);
    return hit.blobURL;
  }

  // prefetch warms the cache for a URL without rendering. Idempotent —
  // calls for already-cached or already-in-flight URLs short-circuit.
  // Errors are swallowed; nothing was waiting on them.
  prefetch(url: string | undefined): void {
    if (!url) return;
    if (this.map.has(url) || this.inflight.has(url)) return;
    this.get(url).catch(() => {});
  }

  // get returns a blob URL, fetching if necessary. Concurrent calls for
  // the same source URL share a single fetch.
  async get(url: string): Promise<string> {
    const peeked = this.peek(url);
    if (peeked) return peeked;

    const pending = this.inflight.get(url);
    if (pending) return pending;

    const promise = this.fetch(url);
    this.inflight.set(url, promise);
    try {
      return await promise;
    } finally {
      this.inflight.delete(url);
    }
  }

  private async fetch(url: string): Promise<string> {
    // Disk first — IndexedDB persists across restarts, so a cover the
    // user saw three sessions ago is served from local storage without
    // a network hop. Validate the blob before serving: a stale entry
    // from a prior session's bad fetch (0-byte body, HTML error page
    // saved with the wrong mime) would otherwise render as the broken-
    // image icon on every load and the user has no way to clear it
    // through the in-app surface. Self-heal by deleting + refetching.
    const cached = await idbGet(url);
    if (cached && isValidImageBlob(cached)) {
      const blobURL = URL.createObjectURL(cached);
      this.insert({ url, blobURL });
      void idbTouch(url);
      return blobURL;
    }
    if (cached) {
      // Self-heal: stale invalid entry from a prior session.
      void idbDelete(url);
    }
    const resp = await fetch(url, { mode: "cors", credentials: "omit" });
    if (!resp.ok) {
      throw new Error(`imageCache: ${resp.status} ${url}`);
    }
    const blob = await resp.blob();
    if (!isValidImageBlob(blob)) {
      throw new Error(
        `imageCache: bad payload (type=${blob.type} size=${blob.size}) ${url}`,
      );
    }
    // NOTE: we deliberately don't sniff magic bytes here — a previous
    // attempt read the first four bytes via `blob.slice(0, 4)
    // .arrayBuffer()` before createObjectURL, which in WebKitGTK left
    // the Blob in a state where the resulting URL couldn't be decoded
    // by the webview (broken-image icon on hero variants).
    // isValidImageBlob's size + mime gate handles the common bad-
    // response cases without touching the underlying bytes.
    const blobURL = URL.createObjectURL(blob);
    this.insert({ url, blobURL });
    // Fire-and-forget persistence. A failure here just means the next
    // session re-fetches from network — same as today's behavior.
    void idbPut(url, blob);
    return blobURL;
  }

  private insert(entry: Entry) {
    this.map.set(entry.url, entry);
    while (this.map.size > this.capacity) {
      const oldestKey = this.map.keys().next().value;
      if (!oldestKey) break;
      this.map.delete(oldestKey);
      // NOTE: we deliberately do NOT URL.revokeObjectURL here. The map
      // tracks "what we'd serve on a fresh peek", but evicting an entry
      // doesn't mean nobody's using that blob URL — LibraryPage doesn't
      // virtualise, so a TrackRow scrolled past stays mounted with the
      // old src=blob:... pointing at this object. Revoking would
      // synchronously break every such img element (the "?" icon
      // regression seen when eager TrackRow warming overflowed the
      // cap). The browser GCs the underlying Blob when no img holds
      // the URL — on src change or component unmount. Trade-off:
      // ~50KB-per-evicted-entry of leaked blob memory vs broken-image
      // flashes for already-rendered rows.
    }
  }

  // size exposes the current entry count for debugging / introspection.
  size(): number {
    return this.map.size;
  }
}

// isValidImageBlob guards both the IDB-read and network-fetch paths
// against persisting garbage that would otherwise show as a broken-
// image icon forever. Some webview/CDN combinations occasionally hand
// back a 200 with an HTML error body or a truncated payload — those
// fail to decode as images but used to be saved to IDB anyway.
function isValidImageBlob(blob: Blob): boolean {
  if (blob.size === 0) return false;
  // Spotify CDN sets image/jpeg or image/webp. Some webviews return an
  // empty type string for opaque resources — accept that case rather
  // than false-positive on legitimate covers.
  if (blob.type && !blob.type.startsWith("image/")) return false;
  return true;
}

// Sized for the eager-warm-on-TrackRow strategy: a 650-track library
// references ~300 unique albums × 2 cover variants + ~150 unique artist
// heroes ≈ 750 entries from the library page alone, before any
// ArtistPage discography pull. 1500 keeps eviction rare in practice;
// at ~50 KB per entry worst case that bounds blob memory near 75 MB —
// still well under the 100 MB budget. IDB layer (idbCache) holds the
// persistent floor for restart-warm.
export const imageCache = new ImageLRU(1500);

// idle wraps requestIdleCallback so prefetch traffic doesn't compete
// with user-initiated rendering. Falls back to setTimeout on browsers
// that don't expose the API (WebKitGTK pre-2.40 etc).
const idle: (cb: () => void) => void =
  typeof window !== "undefined" &&
  typeof (window as unknown as { requestIdleCallback?: unknown })
    .requestIdleCallback === "function"
    ? (cb) =>
        (
          window as unknown as {
            requestIdleCallback: (cb: () => void) => void;
          }
        ).requestIdleCallback(cb)
    : (cb) => setTimeout(cb, 50);

// prefetchAlbumCovers warms the variants AlbumPage hero (images[0]) and
// AlbumCard grid (images[1]) will need on navigation. Deferred to idle
// time so it doesn't race the user's active scroll. Spotify returns
// images sorted largest → smallest; index 0 is the high-res hero,
// index 1 is the ~300px medium variant.
export function prefetchAlbumCovers(album: Album | undefined | null): void {
  if (!album?.images?.length) return;
  idle(() => {
    imageCache.prefetch(album.images?.[0]?.url);
    imageCache.prefetch(album.images?.[1]?.url);
  });
}

// prefetchArtistImages warms the artist hero. Used when an artist is
// referenced from a clickable surface (track row artist name, album
// page header) — visiting the artist page is then instant.
export function prefetchArtistImages(
  artist: Artist | undefined | null,
): void {
  if (!artist?.images?.length) return;
  idle(() => {
    imageCache.prefetch(artist.images?.[0]?.url);
  });
}

// failedBlobs is the per-session set of blob URLs that probe-failed to
// decode in WebKitGTK. Tracked so we don't re-probe (cheap but pointless)
// and so a parallel useTrackArt call for the same URL short-circuits to
// the raw URL too.
const failedBlobs = new Set<string>();

// useTrackArt resolves a Spotify cover URL through the LRU. Returns the
// cached blob URL when available (synchronously on cache hit, after
// fetch otherwise). Two failure modes are absorbed transparently:
//   1. fetch rejects (network / validation) → setSrc(rawURL)
//   2. blob URL loads but the webview's image decoder rejects the bytes
//      (observed for some 640px JPEGs in WebKitGTK with Wails3 alpha)
//      → a hidden Image() probe detects this and setSrc(rawURL)
// Either way, consumers don't have to wire onError handlers — the img
// element receives a working src.
export function useTrackArt(url: string | undefined): string | undefined {
  const [src, setSrc] = useState<string | undefined>(() => {
    if (!url) return undefined;
    const peeked = imageCache.peek(url);
    if (peeked && failedBlobs.has(peeked)) return url;
    return peeked;
  });

  useEffect(() => {
    if (!url) {
      setSrc(undefined);
      return;
    }
    const peeked = imageCache.peek(url);
    if (peeked) {
      setSrc(failedBlobs.has(peeked) ? url : peeked);
      return;
    }

    let cancelled = false;
    imageCache.get(url).then(
      (blobURL) => {
        if (cancelled) return;
        setSrc(failedBlobs.has(blobURL) ? url : blobURL);
      },
      () => {
        // imageCache fetch failed (network, CORS, validation). Fall
        // back to the raw URL so the browser's native img loader can
        // still try — usually works since img tags don't require CORS.
        if (!cancelled) setSrc(url);
      },
    );
    return () => {
      cancelled = true;
    };
  }, [url]);

  // Probe blob URLs in the background. If the webview can't decode the
  // blob (intermittent WebKitGTK / Wails3 issue) flip src to the raw
  // CDN URL — the browser's native img loader handles those reliably.
  useEffect(() => {
    if (!src || !url || src === url) return;
    if (failedBlobs.has(src)) {
      setSrc(url);
      return;
    }
    const probe = new Image();
    const cleanup = () => {
      probe.onload = null;
      probe.onerror = null;
    };
    probe.onload = cleanup;
    probe.onerror = () => {
      failedBlobs.add(src);
      cleanup();
      setSrc(url);
    };
    probe.src = src;
    return cleanup;
  }, [src, url]);

  return src;
}
