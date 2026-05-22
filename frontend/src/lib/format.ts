export function fmtTime(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${m}:${s.toString().padStart(2, "0")}`;
}

// formatError turns whatever the Wails / fetch / native runtime hands us
// into a single short line a toast can render without leaking JSON.
//
// Wails3 surfaces a Go error to the frontend as { kind, message, cause }
// — Spotify errors arrive with cause.status set to the HTTP code. We
// detect the Spotify HTTP status (preferring cause over message-prefix
// parsing) and substitute a friendly summary for the common transient
// cases instead of dumping the raw "spotify 502: ..." string.
export function formatError(e: unknown, prefix?: string): string {
  const status = extractSpotifyStatus(e);
  const summary = (() => {
    if (status != null) {
      if (status >= 500 && status < 600) {
        return "Spotify is having a moment — try again in a sec.";
      }
      if (status === 429) {
        return "Spotify rate-limited us. Wait a moment, then retry.";
      }
      if (status === 401 || status === 403) {
        return "Spotify rejected the request. You may need to sign in again.";
      }
      if (status === 404) {
        return "That doesn't seem to exist on Spotify.";
      }
    }
    // Strip the "spotify NNN: " prefix Go's APIError.Error() puts in front
    // of the upstream message — it duplicates the status we already
    // surfaced above and just adds noise to the toast.
    const raw = extractMessage(e);
    return raw.replace(/^spotify \d+:\s*/, "");
  })();
  return prefix ? `${prefix}: ${summary}` : summary;
}

function extractMessage(e: unknown): string {
  if (e == null) return "Unknown error";
  if (e instanceof Error) return e.message;
  if (typeof e === "string") return e;
  if (typeof e === "object" && "message" in e) {
    const m = (e as { message: unknown }).message;
    if (typeof m === "string") return m;
  }
  try {
    return JSON.stringify(e);
  } catch {
    return String(e);
  }
}

function extractSpotifyStatus(e: unknown): number | null {
  if (typeof e === "object" && e !== null && "cause" in e) {
    const c = (e as { cause?: { status?: unknown } }).cause;
    if (c && typeof c.status === "number") return c.status;
  }
  const msg = extractMessage(e);
  const m = msg.match(/^spotify (\d+):/);
  return m ? parseInt(m[1], 10) : null;
}
