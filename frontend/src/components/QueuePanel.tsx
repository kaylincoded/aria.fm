import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { ListMusic, X } from "lucide-react";
import * as backend from "../lib/backend";
import type { Queue } from "../types/spotify";
import { TrackRow } from "./TrackRow";

interface Props {
  open: boolean;
  onClose: () => void;
}

// QueuePanel renders the now-playing track plus the upcoming queue.
//
// Updates come from two sources:
//   1. `queue:state` events emitted by the backend when the playing track
//      URI changes (cheap; doesn't fire on every progress tick).
//   2. A one-shot fetch when the panel opens, so a user toggling it gets
//      a current snapshot even if no track-change event has fired yet.
export function QueuePanel({ open, onClose }: Props) {
  const [queue, setQueue] = useState<Queue | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const off = Events.On("queue:state", (ev) => {
      setQueue(ev.data as Queue | null);
    });
    return off;
  }, []);

  useEffect(() => {
    if (!open) return;
    setError(null);
    backend
      .GetQueue()
      .then((q) => setQueue(q ?? null))
      .catch((e: unknown) =>
        setError(e instanceof Error ? e.message : String(e)),
      );
  }, [open]);

  if (!open) return null;

  return (
    <aside className="fixed top-0 right-0 h-full w-80 bg-card border-l border-border shadow-2xl flex flex-col z-20">
      <header className="flex items-center justify-between px-4 py-3 border-b border-border">
        <div className="flex items-center gap-2 text-sm text-foreground/90">
          <ListMusic size={14} />
          <span className="font-medium">Queue</span>
        </div>
        <button
          onClick={onClose}
          className="p-1 text-muted-foreground/80 hover:text-foreground transition"
          aria-label="Close queue"
        >
          <X size={16} />
        </button>
      </header>

      <div className="flex-1 overflow-y-auto px-4 py-3 text-sm">
        {error && (
          <div className="px-3 py-2 mb-3 text-xs text-destructive bg-destructive/15 border border-destructive/30 rounded">
            {error}
          </div>
        )}

        {!queue ? (
          <p className="text-xs text-muted-foreground/80 italic">
            No active playback context.
          </p>
        ) : (
          <>
            {queue.currently_playing && (
              <section className="mb-4">
                <h3 className="text-[10px] uppercase tracking-widest text-muted-foreground/80 mb-2">
                  Now playing
                </h3>
                <TrackRow track={queue.currently_playing} isPlaying dense />
              </section>
            )}

            <section>
              <h3 className="text-[10px] uppercase tracking-widest text-muted-foreground/80 mb-2">
                Next up ({queue.queue.length})
              </h3>
              {queue.queue.length === 0 ? (
                <p className="text-xs text-muted-foreground/60 italic">Queue is empty.</p>
              ) : (
                <ul className="space-y-0.5">
                  {queue.queue.map((t, i) => (
                    <li key={`${t.uri}-${i}`}>
                      <TrackRow track={t} dense />
                    </li>
                  ))}
                </ul>
              )}
            </section>
          </>
        )}
      </div>
    </aside>
  );
}
