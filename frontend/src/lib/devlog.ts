import { rpc } from "./rpc";

// Bridge so console.warn / console.error from the renderer surface in the
// backend log. A packaged Electron build ships no inspector the user can
// reach, so without this bridge a frontend error leaves no trace anywhere a
// bug report could quote.
//
// Both the original console method AND the Go pipe fire so logs still
// land somewhere even if the RPC bridge isn't ready yet (very early
// startup) or the Go side rejects.

function pipe(level: "warn" | "error" | "info", args: unknown[]) {
  let msg: string;
  try {
    msg = args
      .map((a) => {
        if (a instanceof Error) return `${a.name}: ${a.message}`;
        if (typeof a === "string") return a;
        try {
          return JSON.stringify(a);
        } catch {
          return String(a);
        }
      })
      .join(" ");
  } catch {
    msg = "<devlog: failed to serialise args>";
  }
  // Fire-and-forget. Don't await — that would tie console latency to
  // RPC latency.
  void rpc("LogFrontend", [level, msg]).catch(() => {});
}

let installed = false;
export function installDevLog(): void {
  if (installed) return;
  installed = true;
  const origWarn = console.warn.bind(console);
  const origError = console.error.bind(console);
  const origInfo = console.info.bind(console);
  console.warn = (...args) => {
    pipe("warn", args);
    origWarn(...args);
  };
  console.error = (...args) => {
    pipe("error", args);
    origError(...args);
  };
  // info is the chatty one, and it is the only level with no diagnostic
  // value after the fact — warn, error and the two unhandled-* listeners are
  // exactly what you want in a user's log when something went wrong, so they
  // stay on in every build. info goes to the backend only in dev
  // (aria.fm-m9p); it still reaches the browser console either way.
  console.info = (...args) => {
    if (import.meta.env.DEV) pipe("info", args);
    origInfo(...args);
  };
  // Catch unhandled errors + promise rejections — those are the ones
  // the user can't see at all without DevTools.
  window.addEventListener("error", (ev) => {
    pipe("error", [
      `unhandled error: ${ev.message}`,
      `at ${ev.filename}:${ev.lineno}:${ev.colno}`,
    ]);
  });
  window.addEventListener("unhandledrejection", (ev) => {
    pipe("error", [`unhandled rejection:`, ev.reason]);
  });
}
