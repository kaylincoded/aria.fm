// Tiny JSON-over-HTTP transport for the Go server, used by backend.ts. Each
// backend method maps to a POST to /api/<Method>; the payload is sent as the
// JSON body and the response body is parsed back as T.
//
// BASE is the server origin. It defaults to "" so the bundle is same-origin
// when served by the Go server itself; override with VITE_ARIA_API_BASE during
// local dev (e.g. pointing the Vite dev server at a separate Go process).
import { apiCredential } from "./apiCredential";
import { linkStatus, markUnauthorized } from "./wsEvents";

const BASE = (import.meta.env.VITE_ARIA_API_BASE as string | undefined) ?? "";

// Go handlers report failures as { error: string } with a non-2xx status,
// plus two optional discriminators (see errorEnvelope in cmd/aria-server):
// `code` names a backend sentinel (e.g. "device_not_found") and `status`
// is the upstream Spotify HTTP status. They ride along on Error.cause so
// formatError can pick copy by kind instead of parsing the message
// (aria.fm-n7mc).
interface ErrorBody {
  error?: string;
  code?: string;
  status?: number;
}

export interface RpcErrorCause {
  code?: string;
  status?: number;
}

export async function rpc<T>(method: string, args?: unknown): Promise<T> {
  const credential = await apiCredential();
  let res: Response;
  try {
    res = await fetch(`${BASE}/api/${method}`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        // aria.fm-hl3n.6: the server refuses every call without it.
        Authorization: `Bearer ${credential}`,
      },
      // Send an explicit JSON body even when there are no args, so the server
      // always parses a valid document rather than an empty stream.
      body: JSON.stringify(args ?? null),
    });
  } catch (e) {
    // A bare TypeError while the event socket is also down means the backend
    // process is gone (aria.fm-ry1t), so say that instead of "Failed to
    // fetch".
    if (linkStatus() === "closed") {
      throw new Error("The aria.fm background service isn't running right now.", {
        cause: e,
      });
    }
    throw e;
  }

  if (res.status === 401) {
    // The whole page is cut off, not just this call: flip the link state so
    // the app shows why instead of a signed-out screen that can't work.
    markUnauthorized();
    throw new Error(
      credential
        ? "aria.fm's background service didn't accept this window's credential. Restart aria.fm."
        : "This window has no credential for aria.fm's background service. Open aria.fm from the app, or use the link the server printed when it started.",
      { cause: { code: "api_credential", status: 401 } satisfies RpcErrorCause },
    );
  }

  if (!res.ok) {
    let message = `${method} failed: ${res.status} ${res.statusText}`;
    const cause: RpcErrorCause = {};
    try {
      const body = (await res.json()) as ErrorBody;
      if (body.error) message = body.error;
      if (typeof body.code === "string") cause.code = body.code;
      if (typeof body.status === "number") cause.status = body.status;
    } catch {
      // Non-JSON error body — keep the status-based message.
    }
    throw new Error(message, { cause });
  }

  return (await res.json()) as T;
}
