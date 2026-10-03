import { useCallback, useEffect, useState } from "react";
import { Events } from "../lib/events";
import { ListMusic, X } from "lucide-react";
import * as backend from "../lib/backend";
import { formatError } from "../lib/format";
import type { PlaybackState, Queue } from "../types/spotify";
import { EmptyState } from "./EmptyState";
import { TrackRow } from "./TrackRow";
import { useToast } from "./Toast";
import { sdkTrack } from "../lib/legacy";

interface Props {
  open: boolean;
  onClose: () => void;
  // Live playback, so the Now playing row can say what it actually is. The
  // queue snapshot carries the track but not whether it's paused — reading
  // pause state off the snapshot would leave the eq bars bouncing over a
  // stopped player.
  playback: PlaybackState | null;
  onTogglePlayback: () => void;
}

// QueuePanel renders the now-playing track plus the upcoming queue.
//
// Updates come from two sources:
//   1. `queue:state` events emitted by the backend when the playing track
//      URI changes (cheap; doesn't fire on every progress tick).
//   2. A one-shot fetch when the panel opens, so a user toggling it gets
//      a current snapshot even if no track-change event has fired yet.
export function QueuePanel({
  open,
  onClose,
  playback,
  onTogglePlayback,
}: Props) {
  const [queue, setQueue] = useState<Queue | null>(null);
  const toast = useToast();

  // Clicking a row starts the queue there rather than playing that one track
  // in isolation: the rows after it are what you queued next (aria.fm-bq4w).
  // Stable identity — TrackRow is memoized on its callbacks.
  const playFrom = useCallback(
    (uri: string) => {
      backend.PlayQueueAt(uri).catch((e: unknown) => toast.push(formatError(e)));
    },
    [toast],
  );

  useEffect(() => {
    const off = Events.On("queue:state", (ev) => {
      setQueue(ev.data as Queue | null);
    });
    return off;
  }, []);

  useEffect(() => {
    if (!open) return;
    backend
      .GetQueue()
      .then((q) => setQueue(q ?? null))
      .catch((e: unknown) => toast.push(formatError(e)));
  }, [open, toast]);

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
        {!queue ? (
          <EmptyState
            icon={<ListMusic size={32} strokeWidth={1.25} />}
            title="Nothing playing"
            hint="Start a track from your library or search and the queue will fill in here."
          />
        ) : (
          <>
            {queue.currently_playing && (
              <section className="mb-4">
                <h3 className="text-[10px] uppercase tracking-widest text-muted-foreground/80 mb-2">
                  Now playing
                </h3>
                {/* isCurrent only when the player agrees with the snapshot:
                    the queue endpoint lags a track change by up to a poll,
                    and a row that claims to be current while the bar plays
                    something else is worse than a plain row. */}
                <TrackRow
                  track={sdkTrack(queue.currently_playing)}
                  dense
                  isCurrent={playback?.item?.uri === queue.currently_playing.uri}
                  isPlaying={
                    playback?.item?.uri === queue.currently_playing.uri &&
                    (playback?.is_playing ?? false)
                  }
                  onPlay={playFrom}
                  onTogglePlayback={onTogglePlayback}
                />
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
                      <TrackRow track={sdkTrack(t)} dense onPlay={playFrom} />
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
