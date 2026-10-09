// Restarting the shell to finish an applied update (aria.fm-qcdr).
//
// On macOS an update replaces the .app bundle while the app runs, and only a
// restart picks up the new version. Like lib/zoom.ts, the capability lives on
// window.ariaShell and is absent in a browser-served dev session.

interface RestartShell {
  restart?: () => Promise<boolean>;
}

function shell(): RestartShell | undefined {
  return (window as unknown as { ariaShell?: RestartShell }).ariaShell;
}

/** Whether this environment can restart itself. False in a plain browser. */
export function canRestart(): boolean {
  return typeof shell()?.restart === "function";
}

/**
 * Ask the shell to relaunch. Resolves false when there is no shell to ask, so
 * a caller can fall back to telling the user to restart by hand rather than
 * appearing to do nothing.
 *
 * A successful call does not resolve in any useful sense — the process is
 * going away — so callers should not await it expecting to run code after.
 */
export async function restartShell(): Promise<boolean> {
  const s = shell();
  if (typeof s?.restart !== "function") return false;
  try {
    await s.restart();
    return true;
  } catch {
    return false;
  }
}
