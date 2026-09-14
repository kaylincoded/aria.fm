// Restarting the shell to finish an applied update (aria.fm-qcdr).
//
// On macOS an update replaces the whole .app bundle while the app is running,
// so the process keeps executing from an inode that no longer has a name.
// Nothing about the running instance picks up the new version — only a restart
// does. Telling the user "restart to finish" and leaving it there means an
// update that is installed and silently not in effect.
//
// Same shape as lib/zoom.ts: the capability lives on window.ariaShell, so it
// is absent in a browser-served dev session and callers check first rather
// than assuming a shell is there.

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
