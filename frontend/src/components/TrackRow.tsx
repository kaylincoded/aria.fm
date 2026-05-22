import { ListPlus, Play, Volume2 } from "lucide-react";
import { fmtTime } from "../lib/format";
import { useTrackArt } from "../lib/imageCache";
import type { Track } from "../types/spotify";

interface Props {
  track: Track;
  isPlaying?: boolean;
  dense?: boolean;
  onPlay?: (uri: string) => void;
  onAddToQueue?: (uri: string) => void;
}

// Reusable row for Library, Search-tracks, and Queue. Hover state reveals
// inline actions; clicking the cover or title plays the track.
export function TrackRow({ track, isPlaying, dense, onPlay, onAddToQueue }: Props) {
  const images = track.album.images;
  const coverURL = images?.[images.length - 1]?.url;
  const cover = useTrackArt(coverURL);

  const size = dense ? "w-9 h-9" : "w-10 h-10";
  const titleColor = isPlaying ? "text-primary" : "text-foreground";

  const handlePlay = () => onPlay?.(track.uri);
  const handleAddToQueue = (e: React.MouseEvent) => {
    e.stopPropagation();
    onAddToQueue?.(track.uri);
  };

  return (
    <div
      className={`group flex items-center gap-3 px-2 py-1.5 rounded hover:bg-secondary/60 ${
        isPlaying ? "bg-secondary/40" : ""
      } ${onPlay ? "cursor-pointer" : ""}`}
      onClick={handlePlay}
    >
      <div className={`relative ${size} flex-shrink-0`}>
        {cover ? (
          <img src={cover} alt="" className={`${size} rounded-sm object-cover`} />
        ) : (
          <div className={`${size} rounded-sm bg-secondary`} />
        )}
        {isPlaying ? (
          <div className="absolute inset-0 flex items-center justify-center bg-black/50 rounded-sm">
            <Volume2 size={14} className="text-primary" />
          </div>
        ) : onPlay ? (
          <div className="absolute inset-0 flex items-center justify-center bg-black/60 rounded-sm opacity-0 group-hover:opacity-100 transition">
            <Play size={14} className="text-white" fill="currentColor" />
          </div>
        ) : null}
      </div>

      <div className="min-w-0 flex-1">
        <div className={`truncate text-sm ${titleColor}`}>{track.name}</div>
        <div className="truncate text-xs text-muted-foreground/80">
          {track.artists.map((a) => a.name).join(", ")}
        </div>
      </div>

      {!dense && (
        <div className="hidden md:block min-w-0 flex-1 truncate text-xs text-muted-foreground/80">
          {track.album.name}
        </div>
      )}

      {onAddToQueue && (
        <button
          onClick={handleAddToQueue}
          className="p-1.5 text-muted-foreground/80 hover:text-foreground opacity-0 group-hover:opacity-100 transition"
          aria-label="Add to queue"
          title="Add to queue"
        >
          <ListPlus size={14} />
        </button>
      )}

      <span className="w-12 text-right text-xs text-muted-foreground/80 tabular-nums font-mono">
        {fmtTime(track.duration_ms)}
      </span>
    </div>
  );
}
