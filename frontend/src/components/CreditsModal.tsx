import { useEffect, useState } from "react";
import { X } from "lucide-react";
import * as backend from "../lib/backend";
import { formatError } from "../lib/format";
import type { CreditRole, TrackCredits } from "../types/spotify";

// Track credits (aria.fm-mtcj). A modal rather than a surface of its own:
// credits are something you go and look at once, not something you navigate
// to, and this way it costs no room anywhere else.
//
// Four states, and they are genuinely different — collapsing any pair of them
// is how this reads as broken. Loading is not empty. "This track has no
// credits" is not a failure, and most of the long tail has none. A failure IS
// a failure, and has to look like one: the endpoint is an internal spclient
// view whose own path says "experimental", so it can stop working while the
// rest of the app is fine, and a silent empty state would make an outage
// indistinguishable from an uncredited track.

type State =
  | { kind: "loading" }
  | { kind: "none" }
  | { kind: "error"; message: string }
  | { kind: "ready"; credits: TrackCredits };

export function CreditsModal({
  trackUri,
  trackName,
  onClose,
}: {
  trackUri: string;
  trackName?: string;
  onClose: () => void;
}) {
  const [state, setState] = useState<State>({ kind: "loading" });

  useEffect(() => {
    let live = true;
    setState({ kind: "loading" });
    backend
      .GetTrackCredits(trackUri)
      .then((credits) => {
        if (!live) return;
        // null is "no credits", which the backend is careful to distinguish
        // from a failure. Keep that distinction here.
        setState(credits ? { kind: "ready", credits } : { kind: "none" });
      })
      .catch((e) => {
        if (!live) return;
        setState({ kind: "error", message: formatError(e, "Couldn't load credits") });
      });
    return () => {
      live = false;
    };
  }, [trackUri]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const title = state.kind === "ready" ? state.credits.track_title : trackName;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-scrim/60 p-4"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-label="Credits"
        /* A FIXED height, not a max: sized to content the dialog opened at one
           line of "Loading…" and then jumped when the credits arrived. The
           same shape PreferencesModal uses, and for the same reason — a modal
           that resizes under you reads as a glitch, and the content it is
           waiting for is always a different size than the spinner.
           max-h-[85vh] only so a short window cannot push it off screen. */
        className="relative w-[440px] max-w-[90vw] h-[460px] max-h-[85vh] bg-card border border-border rounded-lg shadow-2xl flex flex-col overflow-hidden"
        onClick={(e) => e.stopPropagation()}
      >
        <header className="flex items-start justify-between gap-4 px-5 py-4 border-b border-border">
          <div className="min-w-0">
            <h2 className="text-sm font-medium text-foreground/90">Credits</h2>
            {title ? (
              <p className="mt-0.5 truncate text-xs text-muted-foreground/70">{title}</p>
            ) : null}
          </div>
          <button
            onClick={onClose}
            className="p-1 text-muted-foreground/80 hover:text-foreground transition"
            aria-label="Close credits"
          >
            <X size={16} />
          </button>
        </header>

        {/* min-h-0 so the column can shrink and this scrolls, rather than the
            dialog growing past its own max-height (the shape of aria.fm-34hv). */}
        <div className="flex-1 min-h-0 overflow-y-auto px-5 py-4">
          {/* The three one-line states sit centred rather than pinned to the
              top of a 460px box, where they read as a rendering failure. */}
          {state.kind !== "ready" && (
            <div className="h-full flex items-center justify-center text-center">
              {state.kind === "loading" && (
                <p className="text-xs text-muted-foreground/70">Loading…</p>
              )}
              {state.kind === "none" && (
                <p className="text-xs text-muted-foreground/70">
                  Spotify has no credits for this track.
                </p>
              )}
              {state.kind === "error" && (
                <p className="text-xs text-muted-foreground/90">{state.message}</p>
              )}
            </div>
          )}

          {state.kind === "ready" && (
            <div className="flex flex-col gap-5">
              {state.credits.roles?.map((role, i) => (
                <Role key={`${role.title ?? "role"}-${i}`} role={role} />
              ))}
              {state.credits.source_names && state.credits.source_names.length > 0 ? (
                <div className="pt-1 border-t border-border">
                  <p className="pt-3 text-[11px] text-muted-foreground/60">
                    {state.credits.source_names.join(" · ")}
                  </p>
                </div>
              ) : null}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

function Role({ role }: { role: CreditRole }) {
  return (
    <section>
      <h3 className="text-[10px] uppercase tracking-widest text-muted-foreground/60 font-mono">
        {role.title}
      </h3>
      <ul className="mt-2 flex flex-col gap-1.5">
        {role.artists?.map((a, i) => (
          <li key={`${a.name ?? "artist"}-${i}`} className="text-sm text-foreground/90">
            {a.name}
            {/* Subroles narrow the heading — under Producers, someone may be
                "vocal producer". Dropped when it only repeats the heading,
                which is the common case and reads as noise. */}
            {a.subroles && a.subroles.length > 0 ? (
              <span className="ml-2 text-xs text-muted-foreground/60">
                {a.subroles.join(", ")}
              </span>
            ) : null}
          </li>
        ))}
      </ul>
    </section>
  );
}
