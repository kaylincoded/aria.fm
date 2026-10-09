import { useEffect } from "react";
import { LogOut } from "lucide-react";

// Sign out sits a few pixels from the settings gear and getting back in is a
// full browser OAuth round trip, so it confirms first (aria.fm-so1). Same
// shape as playlistOps' DeleteConfirm, but not styled destructive.
export function SignOutConfirm({
  onCancel,
  onConfirm,
  busy,
}: {
  onCancel: () => void;
  onConfirm: () => void;
  busy?: boolean;
}) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        // Stop here rather than letting Escape reach the nav stack, which
        // would pop a page out from under the dialog as it closes.
        e.stopPropagation();
        onCancel();
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [onCancel]);

  return (
    <div
      className="fixed inset-0 z-[70] flex items-center justify-center bg-scrim/75"
      onClick={onCancel}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label="Sign out"
        className="relative w-[400px] max-w-[90vw] bg-card border border-border rounded-lg shadow-2xl p-5 flex flex-col gap-4"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center gap-2">
          <LogOut size={16} className="text-muted-foreground" />
          <h2 className="text-sm font-medium">Sign out of aria.fm?</h2>
        </div>
        <p className="text-sm text-muted-foreground/90">
          This disconnects aria.fm from Spotify and stops playback. You'll need
          to sign in again to play anything.
        </p>
        <div className="flex justify-end gap-2">
          <button
            onClick={onCancel}
            autoFocus
            className="px-3 py-1.5 text-xs text-muted-foreground/80 hover:text-foreground transition"
          >
            Cancel
          </button>
          <button
            onClick={onConfirm}
            disabled={busy}
            className="px-4 py-1.5 text-xs bg-primary hover:bg-primary/90 text-primary-foreground rounded-full disabled:opacity-40 transition"
          >
            {busy ? "Signing out…" : "Sign out"}
          </button>
        </div>
      </div>
    </div>
  );
}
