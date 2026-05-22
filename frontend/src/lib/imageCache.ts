import { useEffect, useState } from "react";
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
    const resp = await fetch(url, { mode: "cors", credentials: "omit" });
    if (!resp.ok) {
      throw new Error(`imageCache: ${resp.status} ${url}`);
    }
    const blob = await resp.blob();
    const blobURL = URL.createObjectURL(blob);
    this.insert({ url, blobURL });
    return blobURL;
  }

  private insert(entry: Entry) {
    this.map.set(entry.url, entry);
    while (this.map.size > this.capacity) {
      const oldestKey = this.map.keys().next().value;
      if (!oldestKey) break;
      const oldest = this.map.get(oldestKey);
      if (oldest) URL.revokeObjectURL(oldest.blobURL);
      this.map.delete(oldestKey);
    }
  }

  // size exposes the current entry count for debugging / introspection.
  size(): number {
    return this.map.size;
  }
}

// Bumped from 200 to 400 to absorb the variant-prefetch traffic added by
// prefetchAlbumCovers / prefetchArtistImages (each entity warms 2 sizes
// → effective halving of usable capacity per album). 400 entries still
// ~20-40 MB of blob memory.
export const imageCache = new ImageLRU(400);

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

// useTrackArt resolves a Spotify cover URL through the LRU. Returns the
// cached blob URL when available (synchronously on cache hit, after
// fetch otherwise). Falls back to the original URL on fetch error so
// the <img> still renders via the browser's native loader.
export function useTrackArt(url: string | undefined): string | undefined {
  const [src, setSrc] = useState<string | undefined>(() =>
    url ? imageCache.peek(url) : undefined,
  );

  useEffect(() => {
    if (!url) {
      setSrc(undefined);
      return;
    }
    const peeked = imageCache.peek(url);
    if (peeked) {
      setSrc(peeked);
      return;
    }

    let cancelled = false;
    imageCache.get(url).then(
      (blobURL) => {
        if (!cancelled) setSrc(blobURL);
      },
      () => {
        if (!cancelled) setSrc(url); // fall back to direct URL
      },
    );
    return () => {
      cancelled = true;
    };
  }, [url]);

  return src;
}
