import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { ListMusic, X } from "lucide-react";
import * as backend from "../lib/backend";
import { useTrackArt } from "../lib/imageCache";
import type { Queue, Track } from "../types/spotify";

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
    <aside className="fixed top-0 right-0 h-full w-80 bg-neutral-900 border-l border-neutral-800 shadow-2xl flex flex-col z-20">
      <header className="flex items-center justify-between px-4 py-3 border-b border-neutral-800">
        <div className="flex items-center gap-2 text-sm text-neutral-200">
          <ListMusic size={14} />
          <span className="font-medium">Queue</span>
        </div>
        <button
          onClick={onClose}
          className="p-1 text-neutral-500 hover:text-neutral-100 transition"
          aria-label="Close queue"
        >
          <X size={16} />
        </button>
      </header>

      <div className="flex-1 overflow-y-auto px-4 py-3 text-sm">
        {error && (
          <div className="px-3 py-2 mb-3 text-xs text-red-300 bg-red-950/40 border border-red-900 rounded">
            {error}
          </div>
        )}

        {!queue ? (
          <p className="text-xs text-neutral-500 italic">
            No active playback context.
          </p>
        ) : (
          <>
            {queue.currently_playing && (
              <section className="mb-4">
                <h3 className="text-[10px] uppercase tracking-widest text-neutral-500 mb-2">
                  Now playing
                </h3>
                <QueueRow track={queue.currently_playing} active />
              </section>
            )}

            <section>
              <h3 className="text-[10px] uppercase tracking-widest text-neutral-500 mb-2">
                Next up ({queue.queue.length})
              </h3>
              {queue.queue.length === 0 ? (
                <p className="text-xs text-neutral-600 italic">Queue is empty.</p>
              ) : (
                <ul className="space-y-1">
                  {queue.queue.map((t, i) => (
                    <li key={`${t.uri}-${i}`}>
                      <QueueRow track={t} />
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

function QueueRow({ track, active }: { track: Track; active?: boolean }) {
  const images = track.album.images;
  const coverURL = images?.[images.length - 1]?.url;
  const cover = useTrackArt(coverURL);
  return (
    <div
      className={`flex items-center gap-2 px-2 py-1.5 rounded ${
        active ? "bg-neutral-800/60" : "hover:bg-neutral-800/40"
      }`}
    >
      {cover ? (
        <img
          src={cover}
          alt=""
          className="w-8 h-8 rounded-sm flex-shrink-0"
        />
      ) : (
        <div className="w-8 h-8 rounded-sm bg-neutral-800 flex-shrink-0" />
      )}
      <div className="min-w-0 flex-1">
        <div
          className={`truncate ${active ? "text-white" : "text-neutral-200"}`}
        >
          {track.name}
        </div>
        <div className="truncate text-xs text-neutral-500">
          {track.artists.map((a) => a.name).join(", ")}
        </div>
      </div>
    </div>
  );
}
