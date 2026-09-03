import { useEffect, useRef, useState } from "react";
import { AlertTriangle, Loader2, RotateCw, WifiOff } from "lucide-react";
import type { SessionStatePayload } from "../types/ui";

interface Props {
  session: SessionStatePayload | null;
  onRetry: () => void;
  busy?: boolean;
  // A different axis from `session` (aria.fm-ry1t). The session is the
  // librespot<->Spotify link, reported BY the backend process; this is
  // whether that process is reachable at all, read off the event socket
  // dropping. Either can be unhealthy while the other is fine — a live
  // session inside a process that then dies, or a healthy process whose
  // Spotify link is retrying. They share this strip, not their state.
}

// ConnectionBanner shows a slim strip at the top of the main pane when the
// librespot session isn't healthy. Three visible states:
//   reconnecting — backoff retry in flight, with a countdown
//   disconnected — backoff exhausted, manual retry only
//   connecting   — initial bring-up (only shown if it lingers past the
//                  fast-path budget; tuned so a clean cold start never
//                  flashes the spinner).
// plus one that isn't a session state at all:
//
// idle/connected render nothing.
//
// Threshold note: observed cold-start connecting windows are ~2s
// (FFI bring-up + token fetch + session:state propagation). Set the
// reveal floor above that so the typical path stays silent; genuinely
// slow connects still surface after the threshold.
export function ConnectionBanner({
  session,
  onRetry,
  busy,
}: Props) {
  const showConnecting = useDelayedFlag(
    session?.state === "connecting",
    3000,
  );
  // Reconnecting is delayed too — a fast reconnect (Spirc terminate +
  // re-auth typically takes 2-4s, and the resumeAfterReconnect path
  // restores audio at the saved position) should be invisible. Only
  // surface the banner if the reconnect is actually dragging on.
  const showReconnecting = useDelayedFlag(
    session?.state === "reconnecting",
    4000,
  );

  // Backend down wins over every session state: the last session report
  // came from a process that no longer exists, so it describes nothing.
  if (!session) return null;

  if (session.state === "reconnecting" && showReconnecting) {
    return (
      <Banner
        kind="warn"
        icon={<Loader2 size={14} className="animate-spin" />}
        label={
          <>
            Reconnecting to Spotify
            <span className="text-muted-foreground/70">
              {" "}
              · attempt {session.attempt}/{session.max_attempts}
            </span>
            <Countdown ms={session.next_retry_in_ms} />
          </>
        }
        action={
          <button
            onClick={onRetry}
            disabled={busy}
            className="text-xs text-foreground/80 hover:text-foreground underline-offset-2 hover:underline disabled:opacity-40 transition"
          >
            retry now
          </button>
        }
      />
    );
  }

  if (session.state === "disconnected") {
    return (
      <Banner
        kind="error"
        icon={<WifiOff size={14} />}
        label="Disconnected from Spotify. Check your network and retry."
        action={
          <button
            onClick={onRetry}
            disabled={busy}
            className="flex items-center gap-1.5 text-xs px-2.5 py-1 rounded bg-foreground/10 hover:bg-foreground/15 disabled:opacity-40 transition"
          >
            <RotateCw size={12} />
            Retry now
          </button>
        }
      />
    );
  }

  if (session.state === "connecting" && showConnecting) {
    return (
      <Banner
        kind="muted"
        icon={<Loader2 size={14} className="animate-spin" />}
        label="Connecting to Spotify…"
      />
    );
  }

  return null;
}

function Banner({
  kind,
  icon,
  label,
  action,
}: {
  kind: "muted" | "warn" | "error";
  icon: React.ReactNode;
  label: React.ReactNode;
  action?: React.ReactNode;
}) {
  const tone =
    kind === "error"
      ? "bg-destructive/10 border-destructive/30 text-destructive"
      : kind === "warn"
        ? "bg-primary/10 border-primary/30 text-foreground"
        : "bg-secondary/40 border-border text-muted-foreground";
  return (
    <div
      className={`flex items-center justify-between gap-3 px-4 py-2 text-xs border-b ${tone}`}
    >
      <div className="flex items-center gap-2 min-w-0 truncate">
        {kind === "error" ? (
          <AlertTriangle size={14} className="shrink-0" />
        ) : (
          <span className="shrink-0">{icon}</span>
        )}
        <span className="truncate">{label}</span>
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </div>
  );
}

// Countdown ticks down the visible seconds-until-next-retry. Falls back to
// nothing when the backend doesn't supply a number.
function Countdown({ ms }: { ms: number }) {
  const [remaining, setRemaining] = useState(ms);
  useEffect(() => {
    setRemaining(ms);
    if (ms <= 0) return;
    const id = window.setInterval(() => {
      setRemaining((r) => Math.max(0, r - 1000));
    }, 1000);
    return () => window.clearInterval(id);
  }, [ms]);
  if (ms <= 0) return null;
  const secs = Math.ceil(remaining / 1000);
  return (
    <span className="text-muted-foreground/70"> · next try in {secs}s</span>
  );
}

// useDelayedFlag returns true only after `flag` has been true continuously
// for `ms`. Used to avoid flashing the connecting banner on fast bring-ups.
function useDelayedFlag(flag: boolean, ms: number): boolean {
  const [shown, setShown] = useState(false);
  const timer = useRef<number | null>(null);
  useEffect(() => {
    if (flag) {
      timer.current = window.setTimeout(() => setShown(true), ms);
      return () => {
        if (timer.current !== null) window.clearTimeout(timer.current);
      };
    }
    setShown(false);
  }, [flag, ms]);
  return shown;
}
