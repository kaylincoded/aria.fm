import {
  ListMusic,
  Pause as PauseIcon,
  Play,
  SkipBack,
  SkipForward,
  Volume2,
} from "lucide-react";
import { useTrackArt } from "../lib/imageCache";
import type { PlaybackState } from "../types/spotify";

interface Props {
  playback: PlaybackState | null;
  busy: boolean;
  onTogglePlayback: () => void;
  onPrev: () => void;
  onNext: () => void;
  onVolume: (percent: number) => void;
  onToggleQueue: () => void;
}

// Persistent bottom strip. Stub for D.1: cover + meta + transport + volume.
// D.2 (aria.fm-y9t.2) replaces this with scrub bar, shuffle/repeat, smooth
// progress between emitLoop ticks.
export function NowPlayingBar({
  playback,
  busy,
  onTogglePlayback,
  onPrev,
  onNext,
  onVolume,
  onToggleQueue,
}: Props) {
  const track = playback?.item ?? null;
  const coverURL = track?.album.images?.[track.album.images.length - 1]?.url;
  const cover = useTrackArt(coverURL);

  if (!playback || !track) return null;

  return (
    <footer className="h-20 flex-shrink-0 bg-neutral-900 border-t border-neutral-800 flex items-center px-4 gap-4">
      <div className="flex items-center gap-3 min-w-0 w-72">
        {cover ? (
          <img
            src={cover}
            alt={track.album.name}
            className="w-12 h-12 rounded-sm flex-shrink-0 shadow-lg"
          />
        ) : (
          <div className="w-12 h-12 rounded-sm bg-neutral-800 flex-shrink-0" />
        )}
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm text-neutral-100">{track.name}</div>
          <div className="truncate text-xs text-neutral-500">
            {track.artists.map((a) => a.name).join(", ")}
          </div>
        </div>
      </div>

      <div className="flex-1 flex items-center justify-center gap-3">
        <button
          onClick={onPrev}
          disabled={busy}
          className="p-2 text-neutral-300 hover:text-white disabled:opacity-40 transition"
          aria-label="Previous"
        >
          <SkipBack size={18} />
        </button>
        <button
          onClick={onTogglePlayback}
          disabled={busy}
          className="p-2.5 bg-white hover:bg-neutral-200 text-black disabled:opacity-40 rounded-full transition"
          aria-label={playback.is_playing ? "Pause" : "Resume"}
        >
          {playback.is_playing ? <PauseIcon size={16} /> : <Play size={16} />}
        </button>
        <button
          onClick={onNext}
          disabled={busy}
          className="p-2 text-neutral-300 hover:text-white disabled:opacity-40 transition"
          aria-label="Next"
        >
          <SkipForward size={18} />
        </button>
      </div>

      <div className="flex items-center gap-2 w-48 justify-end">
        <button
          onClick={onToggleQueue}
          className="p-1.5 text-neutral-400 hover:text-neutral-100 transition"
          aria-label="Toggle queue"
        >
          <ListMusic size={14} />
        </button>
        <Volume2 size={14} className="text-neutral-400" />
        <input
          type="range"
          min={0}
          max={100}
          defaultValue={playback.device.volume_percent ?? 50}
          onChange={(e) => onVolume(Number(e.target.value))}
          disabled={busy}
          className="flex-1 accent-neutral-300"
          aria-label="Volume"
        />
      </div>
    </footer>
  );
}
