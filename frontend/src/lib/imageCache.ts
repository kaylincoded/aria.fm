import type { Album, Artist } from "../types/spotify";
import { warmPalette } from "./palette";

// Cover-art access. Images are served by the Go image-proxy service (see
// internal/imgproxy) from a same-origin route, backed by an on-disk cache
// and long-lived Cache-Control so the WebView caches them too. The frontend
// just points <img src> at that route — no blob fetching, no IndexedDB, no
// in-memory LRU on the JS side (the proxy + WebView cache own all of that).
//
// ROUTE must match imgproxy.Route on the Go side. The proxy redirects any
// non-Spotify host (e.g. off-Spotify avatars) or fetch failure straight to
// the original URL, so a proxied <img> is never worse than a direct load.
const ROUTE = "/img";

// proxied turns a Spotify CDN image URL into a same-origin proxy URL.
// Returns undefined for a missing url.
function proxied(url: string | undefined): string | undefined {
  if (!url) return undefined;
  return `${ROUTE}?u=${encodeURIComponent(url)}`;
}

// frostArt is the proxy's blurred rendition of a hero (imgproxy/frost.go):
// the Gaussian is computed once on the Go side and cached, so the panel
// that shows it renders a plain image with no filter work per frame
// (aria.fm-zdr6). Only defined for proxied (Spotify CDN) URLs.
export function frostArt(url: string | undefined): string | undefined {
  const src = proxied(url);
  return src ? `${src}&frost=1` : undefined;
}

// idle defers prefetch traffic so it doesn't compete with user-initiated
// rendering. Falls back to setTimeout where requestIdleCallback is absent
// (WebKitGTK pre-2.40 etc).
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

// warm kicks off a background image load through the proxy so the WebView +
// Go disk caches are populated before the image is rendered. Fire-and-forget.
function warm(url: string | undefined): void {
  const src = proxied(url);
  if (!src || typeof Image === "undefined") return;
  idle(() => {
    const img = new Image();
    img.src = src;
  });
}

// useTrackArt returns a renderable <img src> for a Spotify image URL.
//
// It is synchronous now: the URL points at the Go image proxy, which serves
// the bytes (disk-cached) or redirects to the CDN. This replaces the old
// fetch-to-blob path that also worked around a WebKitGTK blob-decode quirk —
// a normal same-origin HTTP response sidesteps that entirely.
export function useTrackArt(url: string | undefined): string | undefined {
  return proxied(url);
}

// warmImage prefetches a single image through the proxy (idle-deferred) so
// a later <img> paints from cache. Used for the account avatar at launch.
export function warmImage(url: string | undefined): void {
  warm(url);
}

// warmHero warms both the hero image bytes AND the ambient palette (keyed by
// the same proxied url the backdrop derives its color field from). Pre-warming
// the palette is what keeps the hero reveal fluid: without it the color only
// extracts after the page mounts, so the shader blooms up from its default
// slate a beat after the photo and text land.
function warmHero(url: string | undefined): void {
  warm(url);
  idle(() => warmPalette(proxied(url)));
}

// prefetchAlbumCovers warms the variants AlbumPage hero (images[0]) and
// AlbumCard grid (images[1]) will need on navigation. Spotify returns images
// sorted largest → smallest.
export function prefetchAlbumCovers(album: Album | undefined | null): void {
  if (!album?.images?.length) return;
  warmHero(album.images[0]?.url);
  warm(album.images[1]?.url);
}

// prefetchArtistImages warms the artist hero so visiting the artist page is
// instant. Used when an artist is referenced from a clickable surface.
export function prefetchArtistImages(artist: Artist | undefined | null): void {
  if (!artist?.images?.length) return;
  warmHero(artist.images[0]?.url);
}
