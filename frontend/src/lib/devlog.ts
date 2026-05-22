import { Call } from "@wailsio/runtime";

// Bridge so console.warn / console.error from the renderer surface in
// the wails3 dev terminal. WebKitGTK in this build doesn't open
// DevTools on F12 / Ctrl+Shift+I, so without this bridge there is no
// way for the user to see a frontend log line. Once an inspector
// surface is wired up the install() below can become a no-op.
//
// Both the original console method AND the Go pipe fire so logs still
// land somewhere even if the RPC bridge isn't ready yet (very early
// startup) or the Go side rejects.

const APP = "aria.fm/app.App";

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
  // Wails RPC latency.
  void Call.ByName(`${APP}.LogFrontend`, level, msg).catch(() => {});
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
  console.info = (...args) => {
    pipe("info", args);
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
