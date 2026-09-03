export function fmtTime(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${m}:${s.toString().padStart(2, "0")}`;
}

// Backend error codes (webapi.ErrorCode in Go) the copy below keys on.
// Keep in sync with internal/webapi/client.go.
const CODE_NO_ACTIVE_DEVICE = "no_active_device";
const CODE_DEVICE_NOT_FOUND = "device_not_found";

// formatError turns whatever the rpc / fetch / native runtime hands us
// into a single short line a toast can render without leaking JSON.
//
// rpc() surfaces a Go error as an Error whose cause carries the server's
// discriminators: cause.code names a backend sentinel and cause.status is
// the upstream Spotify HTTP code (see lib/rpc.ts). Copy is chosen by code
// first, then by status, then falls back to the raw message with its
// "spotify NNN:" prefix stripped. Code comes first because a status alone
// is ambiguous — a 404 is "no such thing" on a content fetch but "your
// device dropped off Spotify" on /v1/me/player, and the player case never
// means missing content (aria.fm-n7mc).
//
// The envelope is the only source of the status: every caller hands this
// an error thrown by rpc(), so there is no message-prefix parsing — an
// error that reaches here without a cause simply gets the raw-message
// fallback.
export function formatError(e: unknown, prefix?: string): string {
  const code = extractErrorCode(e);
  const status = extractSpotifyStatus(e);
  const summary = (() => {
    if (code === CODE_DEVICE_NOT_FOUND) {
      return "Spotify lost sight of aria for a moment — try again in a sec.";
    }
    if (code === CODE_NO_ACTIVE_DEVICE) {
      return "aria isn't showing up as a Spotify device yet — give it a sec.";
    }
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
    // of the upstream message — the status is already in the envelope and
    // it just adds noise to the toast.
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

function extractCause(e: unknown): { code?: unknown; status?: unknown } | null {
  if (typeof e === "object" && e !== null && "cause" in e) {
    const c = (e as { cause?: unknown }).cause;
    if (typeof c === "object" && c !== null) return c;
  }
  return null;
}

function extractErrorCode(e: unknown): string | null {
  const c = extractCause(e);
  return c && typeof c.code === "string" ? c.code : null;
}

function extractSpotifyStatus(e: unknown): number | null {
  const c = extractCause(e);
  return c && typeof c.status === "number" ? c.status : null;
}
