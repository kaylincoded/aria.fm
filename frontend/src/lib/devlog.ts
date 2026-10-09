import { rpc } from "./rpc";

// Bridge so console.warn / console.error from the renderer surface in the
// backend log: a packaged Electron build has no inspector the user can reach.
// The original console method fires too, in case the RPC bridge isn't ready
// or rejects.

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
  // Fire-and-forget: awaiting would tie console latency to RPC latency.
  // A failure stays silent on purpose; logging it would recurse through
  // console.warn.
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
  // info is chatter with no diagnostic value after the fact, so it reaches
  // the backend only in dev (aria.fm-m9p).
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
