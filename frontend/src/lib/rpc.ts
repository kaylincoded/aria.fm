// Tiny JSON-over-HTTP transport for the Go server, the eventual replacement
// for the Wails Call.ByName bridge in backend.ts. Each backend method maps to
// a POST to /api/<Method>; the single positional/object payload is sent as the
// JSON body and the response body is parsed back as T.
//
// BASE is the server origin. It defaults to "" so the bundle is same-origin
// when served by the Go server itself; override with VITE_ARIA_API_BASE during
// local dev (e.g. pointing the Vite dev server at a separate Go process).
const BASE = (import.meta.env.VITE_ARIA_API_BASE as string | undefined) ?? "";

// Go handlers report failures as { error: string } with a non-2xx status.
interface ErrorBody {
  error?: string;
}

export async function rpc<T>(method: string, args?: unknown): Promise<T> {
  const res = await fetch(`${BASE}/api/${method}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    // Send an explicit JSON body even when there are no args, so the server
    // always parses a valid document rather than an empty stream.
    body: JSON.stringify(args ?? null),
  });

  if (!res.ok) {
    let message = `${method} failed: ${res.status} ${res.statusText}`;
    try {
      const body = (await res.json()) as ErrorBody;
      if (body.error) message = body.error;
    } catch {
      // Non-JSON error body — keep the status-based message.
    }
    throw new Error(message);
  }

  return (await res.json()) as T;
}
