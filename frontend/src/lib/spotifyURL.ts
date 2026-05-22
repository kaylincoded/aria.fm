// Spotify open.spotify.com share-URL builders + a clipboard helper that
// degrades for WebKitGTK builds where the async navigator.clipboard API
// isn't always available (the alpha Wails3 + WebKitGTK combo we ship
// occasionally rejects writeText with NotAllowedError).

export const trackURL = (id: string): string =>
  `https://open.spotify.com/track/${id}`;
export const albumURL = (id: string): string =>
  `https://open.spotify.com/album/${id}`;
export const artistURL = (id: string): string =>
  `https://open.spotify.com/artist/${id}`;
export const playlistURL = (id: string): string =>
  `https://open.spotify.com/playlist/${id}`;

// copyToClipboard tries the modern async API first, falls back to a
// hidden-textarea + execCommand('copy') trick when the async path is
// blocked or unavailable. Returns true on success.
export async function copyToClipboard(text: string): Promise<boolean> {
  if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // Fall through.
    }
  }
  try {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.left = "-9999px";
    ta.style.top = "0";
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}
