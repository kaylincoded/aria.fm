// Singleton WebSocket event transport, the eventual replacement for
// @wailsio/runtime's Events.On. It mirrors that API exactly so swapping a
// consumer over is a one-line import change:
//
//   import { Events } from "@wailsio/runtime";  ->  import * as Events from "../lib/wsEvents";
//
// The Go server pushes JSON frames of shape { event: string, data: unknown };
// each frame is dispatched to every handler registered for that topic, called
// as cb({ data }) to match Wails' event envelope.
//
// BASE mirrors rpc.ts: defaults to "" (same-origin, derived from the page) and
// is overridable via VITE_ARIA_API_BASE for split dev servers.
import { apiCredential, WS_CREDENTIAL_PREFIX, WS_PROTOCOL } from "./apiCredential";

const BASE = (import.meta.env.VITE_ARIA_API_BASE as string | undefined) ?? "";

// Wails-style event envelope handed to On() callbacks.
type Handler = (ev: { data: unknown }) => void;

// Topic -> live handler set. This map is the source of truth and persists
// across reconnects, so handlers keep firing after a connection drop without
// the caller re-subscribing.
const handlers = new Map<string, Set<Handler>>();

let socket: WebSocket | null = null;
let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
let backoffMs = 500; // grows on each failed attempt, reset on open.
const MAX_BACKOFF_MS = 15_000;

// Link status, the one thing this transport knows that no event topic
// carries: whether the process on the other end is reachable at all. The
// socket is served by the sidecar itself, so when that process dies the
// socket drops with it — the renderer can tell the backend is gone without
// any help from the shell (aria.fm-ry1t).
//
//   connecting  first attempt in flight; the app has never had a link yet
//   open        live
//   closed      had a link (or tried for one) and lost it; a reconnect is
//               scheduled with the backoff above
//   unauthorized  this page has no valid API credential (aria.fm-hl3n.6):
//               the backend is up but refuses every call. Terminal for
//               this page — no reconnects, nothing to retry.
//
// Consumers subscribe via onLinkStatus and read via linkStatus — the same
// shape useSyncExternalStore wants, so React can track it with no glue.
export type LinkStatus = "connecting" | "open" | "closed" | "unauthorized";

let status: LinkStatus = "connecting";
const statusListeners = new Set<(s: LinkStatus) => void>();

function setStatus(next: LinkStatus): void {
  if (status === next) return;
  status = next;
  for (const cb of [...statusListeners]) cb(next);
}

/**
 * The backend refused this page's credential, or the page has none. rpc.ts
 * calls this on a 401; connect() calls it when there is no credential to
 * offer. Stops reconnects for good: a retry can't fix a missing credential.
 */
export function markUnauthorized(): void {
  if (reconnectTimer) {
    clearTimeout(reconnectTimer);
    reconnectTimer = null;
  }
  setStatus("unauthorized");
}

export function linkStatus(): LinkStatus {
  return status;
}

export function onLinkStatus(cb: (s: LinkStatus) => void): () => void {
  statusListeners.add(cb);
  return () => {
    statusListeners.delete(cb);
  };
}

function wsURL(): string {
  if (BASE) {
    // Explicit origin (http(s)://host) -> ws(s)://host/ws.
    return `${BASE.replace(/^http/, "ws")}/ws`;
  }
  // Same-origin: derive scheme from the page protocol.
  const proto = window.location.protocol === "https:" ? "wss" : "ws";
  return `${proto}://${window.location.host}/ws`;
}

/**
 * Parse one wire frame, or null if it is not one (aria.fm-m9p).
 *
 * The socket is same-origin and the server is ours, so this is not defending
 * against a hostile peer — it is refusing to hand arbitrary parsed JSON to a
 * dispatcher keyed on a string the frame supplies. Before this, any object
 * with a truthy `event` reached handlers, including `{event: 123}` and
 * `{event: "x", data: <anything>}` where the topic was not a string at all,
 * and the failure would surface inside whichever handler happened to receive
 * it rather than here.
 *
 * A frame that fails is dropped, not thrown: tearing down the socket over one
 * bad message would turn a cosmetic bug into an offline app.
 */
export function parseFrame(raw: unknown): { event: string; data: unknown } | null {
  if (typeof raw !== "string") return null;
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return null;
  }
  // JSON cannot produce an array or a scalar carrying a named `event`, so
  // the topic check below already rejects both. This is kept as a shape
  // statement rather than as load-bearing logic: removing it changes no
  // observable behaviour, which is why no test pins it.
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) return null;
  const { event, data } = parsed as { event?: unknown; data?: unknown };
  if (typeof event !== "string" || event === "") return null;
  return { event, data };
}

function dispatch(topic: string, data: unknown): void {
  const set = handlers.get(topic);
  if (!set) return;
  // Copy before iterating: a handler may unsubscribe itself mid-dispatch.
  for (const cb of [...set]) cb({ data });
}

// Set while the credential is being fetched, so overlapping calls don't open
// two sockets.
let connecting = false;

function connect(): void {
  if (socket || connecting || handlers.size === 0 || status === "unauthorized") return;
  connecting = true;
  void apiCredential().then((credential) => {
    connecting = false;
    if (!credential) {
      markUnauthorized();
      return;
    }
    if (socket || handlers.size === 0) return;
    open(credential);
  });
}

function open(credential: string): void {
  // aria.fm-hl3n.6: a browser can't set headers on a WebSocket, so the
  // credential rides as a subprotocol. The server selects only WS_PROTOCOL,
  // so it is never echoed back.
  const ws = new WebSocket(wsURL(), [WS_PROTOCOL, WS_CREDENTIAL_PREFIX + credential]);
  socket = ws;

  ws.onopen = () => {
    backoffMs = 500;
    setStatus("open");
  };

  ws.onmessage = (ev) => {
    const frame = parseFrame(ev.data);
    if (frame) dispatch(frame.event, frame.data);
  };

  ws.onclose = () => {
    if (socket === ws) socket = null;
    // A refused credential is terminal; don't turn it back into "closed" and
    // start reconnecting.
    if (status === "unauthorized") return;
    // Flip status before scheduling so a subscriber that reacts by RPC-ing
    // (or by refusing to) sees the link as down from the first tick.
    setStatus("closed");
    scheduleReconnect();
  };

  // An error is always followed by a close, so reconnect is handled there;
  // close the socket explicitly to be safe.
  ws.onerror = () => {
    ws.close();
  };
}

function scheduleReconnect(): void {
  // Nothing to reconnect for if every consumer has unsubscribed.
  if (reconnectTimer || handlers.size === 0) return;
  reconnectTimer = setTimeout(() => {
    reconnectTimer = null;
    connect();
  }, backoffMs);
  backoffMs = Math.min(backoffMs * 2, MAX_BACKOFF_MS);
}

// On subscribes cb to a topic and returns an unsubscribe function, matching
// @wailsio/runtime's Events.On signature exactly. The socket lazily connects
// on the first subscription.
export function On(topic: string, cb: Handler): () => void {
  let set = handlers.get(topic);
  if (!set) {
    set = new Set();
    handlers.set(topic, set);
  }
  set.add(cb);

  connect();

  return () => {
    const s = handlers.get(topic);
    if (!s) return;
    s.delete(cb);
    if (s.size === 0) handlers.delete(topic);
  };
}
