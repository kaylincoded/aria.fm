// Host-platform detection for UI copy (hotkey caps, tooltips). Prefers the
// Electron shell's own stamp (preload sets data-aria-shell=darwin) over UA
// sniffing; the navigator fallback covers browser-served dev sessions.
export function isDarwinShell(): boolean {
  return (
    document.documentElement.dataset.ariaShell === "darwin" ||
    /mac/i.test(navigator.platform)
  );
}
