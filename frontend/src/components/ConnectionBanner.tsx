import { useEffect, useRef, useState } from "react";
import { AlertTriangle, CloudOff, Loader2, RotateCw, WifiOff } from "lucide-react";
import type { SessionStatePayload } from "../types/ui";
import {
  reachAgeMs,
  reachBannerLabel,
  stripKind,
  type ReachStatePayload,
} from "../lib/reachability";

interface Props {
  session: SessionStatePayload | null;
  // Whether the backend can reach SPOTIFY, as opposed to whether its
  // librespot session is up (aria.fm-o8dt). These come apart by minutes: the
  // session can stay `connected` through a total blackout. Precedence lives
  // in lib/reachability.ts.
  reach: ReachStatePayload | null;
  onRetry: () => void;
  busy?: boolean;
}

// ConnectionBanner shows a slim strip at the top of the main pane. Four
// visible states, across the two connectivity axes.
//
// From the librespot session (`session`):
//   reconnecting — backoff retry in flight, with a countdown
//   disconnected — backoff exhausted, manual retry only
//   connecting   — initial bring-up (only shown if it lingers past the
//                  fast-path budget; tuned so a clean cold start never
//                  flashes the spinner).
//
// From reachability (`reach`), which is not a session state at all:
//   unreachable  — the backend is alive and Spotify does not answer it,
//                  which is what a cable pull produces while the session
//                  still reads `connected` (aria.fm-a8t). No reveal delay;
//                  see stripKind.
//
// idle/connected with Spotify answering renders nothing.
//
// Cold-start connecting takes ~2s, so the reveal floor sits above that.
export function ConnectionBanner({
  session,
  reach,
  onRetry,
  busy,
}: Props) {
  const showConnecting = useDelayedFlag(
    session?.state === "connecting",
    3000,
  );
  // A fast reconnect (typically 2-4s, resuming at the saved position) should
  // be invisible.
  const showReconnecting = useDelayedFlag(
    session?.state === "reconnecting",
    4000,
  );

  // Ticks once a second only while the unreachable strip shows its age.
  const unreachable = reach?.state === "lost";
  const now = useTicker(unreachable);

  const kind = stripKind(session, reach, {
    connecting: showConnecting,
    reconnecting: showReconnecting,
  });
  if (kind === null) return null;

  if (kind === "unreachable") {
    return (
      <Banner
        kind="warn"
        icon={<CloudOff size={14} />}
        label={reachBannerLabel(reachAgeMs(reach, now))}
      />
    );
  }

  // Everything below needs a session payload, and stripKind only returns
  // these three kinds when there is one.
  if (!session) return null;

  if (kind === "reconnecting") {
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

  if (kind === "disconnected") {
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

  if (kind === "connecting") {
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

// useTicker returns a wall-clock reading that advances once a second while
// `on`. The backend sends an instant, not an age: an age is stale the moment
// it is sent, so the renderer owns the clock (aria.fm-tebo).
function useTicker(on: boolean): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!on) return;
    setNow(Date.now());
    const id = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, [on]);
  return now;
}
