import { useEffect } from "react";
import { ListPlus, Loader2, Play, Volume2 } from "lucide-react";
import { fmtTime } from "../lib/format";
import { warmAlbum, warmArtist } from "../lib/entityCache";
import { hintAlbum, hintArtist } from "../lib/hints";
import { useTrackArt } from "../lib/imageCache";
import { useNav } from "../lib/nav";
import type { Album, Artist, Track } from "../types/spotify";

interface Props {
  track: Track;
  isPlaying?: boolean;
  // Marks this row as the one whose play was just initiated but hasn't
  // started yet — show a spinner where the play-button overlay would
  // be. Cleared by App when is_playing transitions true.
  isPending?: boolean;
  dense?: boolean;
  // When provided, replaces the cover-art slot with a fixed-width number
  // column. Used by AlbumPage so every row has the same square gutter as
  // a cover would occupy, keeping alignment with library/search rows.
  trackNumber?: number;
  // Hides the artists sub-line. Album pages set this since every row
  // shares the album's artists and re-rendering them on each track is
  // noise.
  hideArtists?: boolean;
  // Hides the dedicated album column. Album pages set this since every
  // row is in the same album.
  hideAlbum?: boolean;
  onPlay?: (uri: string) => void;
  onAddToQueue?: (uri: string) => void;
}

// Reusable row for Library, Search-tracks, and Queue. Hover state reveals
// inline actions; clicking the cover or title plays the track.
export function TrackRow({
  track,
  isPlaying,
  isPending,
  dense,
  trackNumber,
  hideArtists,
  hideAlbum,
  onPlay,
  onAddToQueue,
}: Props) {
  const nav = useNav();
  const images = track.album.images;
  const coverURL = images?.[images.length - 1]?.url;
  const cover = useTrackArt(coverURL);
  // Eager prefetch on mount — any artist or album referenced from a
  // visible row gets its full detail warmed into entityCache before the
  // user can click. warmArtist also chains into imageCache so the hero
  // blob exists by the time ArtistPage mounts (Track.artists carries no
  // images field, so this is the only path that gets artist heroes
  // cached without a direct ArtistPage visit). warmAlbum chains into
  // the cover-variant prefetch.
  //
  // entityCache dedups by id, so 50 rows naming 20 unique artists +
  // 30 unique albums = ~50 GetX calls total — paced naturally by HTTP/2
  // multiplexing.
  useEffect(() => {
    warmAlbum(track.album.id);
    for (const a of track.artists) warmArtist(a.id);
  }, [track.album.id, track.artists]);

  const size = dense ? "w-9 h-9" : "w-10 h-10";
  const titleColor = isPlaying ? "text-primary" : "text-foreground";

  const handlePlay = () => onPlay?.(track.uri);
  const handleAddToQueue = (e: React.MouseEvent) => {
    e.stopPropagation();
    onAddToQueue?.(track.uri);
  };
  // stopPropagation keeps the row's onClick (play) from firing when the
  // user is targeting an inline link instead of the row body. hintX
  // stashes the partial projection so the detail page's first paint
  // shows real name/cover instead of skeleton.
  const goArtist = (a: Artist) => (e: React.MouseEvent) => {
    e.stopPropagation();
    hintArtist(a);
    nav.navigate({ kind: "artist", id: a.id });
  };
  const goAlbum = (e: React.MouseEvent) => {
    e.stopPropagation();
    hintAlbum(track.album as Album);
    nav.navigate({ kind: "album", id: track.album.id });
  };

  return (
    <div
      className={`group flex items-center gap-3 px-2 py-1.5 rounded hover:bg-secondary/60 ${
        isPlaying ? "bg-secondary/40" : ""
      } ${onPlay ? "cursor-pointer" : ""}`}
      onClick={handlePlay}
    >
      <div className={`relative ${size} flex-shrink-0`}>
        {trackNumber !== undefined ? (
          // Number column for album rows. Hidden when isPlaying — the
          // animated volume glyph takes its slot — and on hover, where the
          // play button overlays. Also hidden while pending so the
          // spinner has the gutter to itself.
          <div
            className={`${size} flex items-center justify-center text-xs tabular-nums font-mono text-muted-foreground/70 ${
              isPlaying || isPending ? "opacity-0" : "group-hover:opacity-0"
            } transition`}
          >
            {trackNumber}
          </div>
        ) : cover ? (
          <img src={cover} alt="" className={`${size} rounded-sm object-cover`} />
        ) : (
          <div className={`${size} rounded-sm bg-secondary`} />
        )}
        {isPending ? (
          // Spinner overrides every other overlay — bridges the gap
          // between click and the first is_playing=true event so the
          // user sees immediate acknowledgement of their action.
          <div className={`absolute inset-0 flex items-center justify-center rounded-sm ${trackNumber !== undefined ? "" : "bg-black/60"}`}>
            <Loader2 size={14} className="text-primary animate-spin" />
          </div>
        ) : isPlaying ? (
          <div className={`absolute inset-0 flex items-center justify-center rounded-sm ${trackNumber !== undefined ? "" : "bg-black/50"}`}>
            <Volume2 size={14} className="text-primary" />
          </div>
        ) : onPlay ? (
          <div className={`absolute inset-0 flex items-center justify-center rounded-sm opacity-0 group-hover:opacity-100 transition ${trackNumber !== undefined ? "" : "bg-black/60"}`}>
            <Play size={14} className={trackNumber !== undefined ? "text-foreground" : "text-white"} fill="currentColor" />
          </div>
        ) : null}
      </div>

      <div className="min-w-0 flex-1">
        <div className={`truncate text-sm ${titleColor}`}>{track.name}</div>
        {!hideArtists && (
          <div className="truncate text-xs text-muted-foreground/80">
            {track.artists.map((a, i) => (
              <span key={a.id}>
                {i > 0 && ", "}
                <button
                  onClick={goArtist(a)}
                  onMouseEnter={() => warmArtist(a.id)}
                  className="hover:text-foreground hover:underline transition"
                >
                  {a.name}
                </button>
              </span>
            ))}
          </div>
        )}
      </div>

      {!dense && !hideAlbum && (
        <div className="hidden md:block min-w-0 flex-1 truncate text-xs text-muted-foreground/80">
          <button
            onClick={goAlbum}
            onMouseEnter={() => warmAlbum(track.album.id)}
            className="hover:text-foreground hover:underline transition truncate text-left max-w-full"
          >
            {track.album.name}
          </button>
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
