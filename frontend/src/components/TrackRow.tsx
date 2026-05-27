import { memo, useEffect, useRef } from "react";
import {
  ListPlus,
  Loader2,
  Pause as PauseIcon,
  Play,
  Volume2,
} from "lucide-react";
import { useToast } from "./Toast";
import { LikeButton } from "./LikeButton";
import { fmtTime } from "../lib/format";
import { useContextMenu } from "../lib/contextMenu";
import { warmAlbum, warmArtist } from "../lib/entityCache";
import { observeInView } from "../lib/inView";
import { hintAlbum, hintArtist } from "../lib/hints";
import { useTrackArt } from "../lib/imageCache";
import { buildTrackMenu } from "../lib/menus/track";
import { useNav } from "../lib/nav";
import type { Album, Artist, Track } from "../types/spotify";

interface Props {
  track: Track;
  // This row is the currently-loaded track — drives pink title, active
  // row background, and hides the track-number gutter. Independent of
  // whether audio is actually playing right now.
  isCurrent?: boolean;
  // Audio is currently playing for this track. Only meaningful when
  // isCurrent is also true. Controls the default-vs-hover overlay
  // logic on the cover slot (Volume → Pause vs Play on hover).
  isPlaying?: boolean;
  // Marks this row as the one whose play was just initiated but hasn't
  // started yet — show a spinner where the play-button overlay would
  // be. Cleared by App when playback transitions.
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
  // Click on a non-current row → onPlay (start new playback).
  onPlay?: (uri: string) => void;
  // Click on the current row → onTogglePlayback (pause if playing,
  // resume from current position if paused). When omitted, current-row
  // clicks fall through to onPlay (which would restart from 0:00 —
  // avoid by always passing this for library/search/album/etc).
  onTogglePlayback?: () => void;
  onAddToQueue?: (uri: string) => void;
  // Set on rows in long, scrollable lists (Library, Album, Playlist,
  // Search). Applies `content-visibility: auto` so the webview skips
  // layout/paint for off-screen rows — cheap windowing without removing
  // them from the DOM (pagination, warming, scroll position all unaffected).
  lazyOffscreen?: boolean;
}

// Placeholder size for off-screen rows under content-visibility. `auto`
// lets the engine remember each row's real height after it first renders,
// so the scrollbar stays stable; ~3.25rem matches a standard TrackRow.
const OFFSCREEN_STYLE: React.CSSProperties = {
  contentVisibility: "auto",
  containIntrinsicSize: "auto 3.25rem",
};

// Reusable row for Library, Search-tracks, and Queue. Hover state reveals
// inline actions; clicking the cover or title plays the track.
//
// Memoized (see export below): on a long list, an App-level re-render
// (e.g. the 2s playback tick) would otherwise re-render every row. The
// custom comparator lets only the rows whose state actually changed
// (isCurrent/isPlaying/isPending) re-render — which is why the callback
// props must be referentially stable at the call sites.
function TrackRowImpl({
  track,
  isCurrent,
  isPlaying,
  isPending,
  dense,
  trackNumber,
  hideArtists,
  hideAlbum,
  onPlay,
  onTogglePlayback,
  onAddToQueue,
  lazyOffscreen,
}: Props) {
  const nav = useNav();
  const ctxMenu = useContextMenu();
  const toast = useToast();
  const rowRef = useRef<HTMLDivElement>(null);
  const images = track.album.images;
  const coverURL = images?.[images.length - 1]?.url;
  const cover = useTrackArt(coverURL);
  // Prefetch the row's artists + album into entityCache, but only once the
  // row (nearly) scrolls into view — warming all 650 library rows on mount
  // produced a burst of prefetch calls for rows the user never reaches.
  // warmArtist also chains into imageCache so the hero blob exists by the
  // time ArtistPage mounts (Track.artists carries no images field, so this
  // is the only path that caches artist heroes without a direct visit);
  // warmAlbum chains into the cover-variant prefetch. entityCache dedups by
  // id, so overlapping artists/albums across rows collapse to one GetX each.
  useEffect(() => {
    const el = rowRef.current;
    if (!el) return;
    return observeInView(el, () => {
      warmAlbum(track.album.id);
      for (const a of track.artists) warmArtist(a.id);
    });
  }, [track.album.id, track.artists]);

  const size = dense ? "w-9 h-9" : "w-10 h-10";
  const titleColor = isCurrent ? "text-primary" : "text-foreground";

  const handlePlay = () => {
    // Current track click → toggle pause/resume in place. Without this
    // guard, clicking the active row would restart it from 0:00.
    if (isCurrent && onTogglePlayback) {
      onTogglePlayback();
      return;
    }
    onPlay?.(track.uri);
  };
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
  const handleContextMenu = (e: React.MouseEvent) => {
    // Pass a factory (not a static array) so the menu re-renders with
    // the new label/checkmark the moment the librarySet cache flips —
    // first open of a not-yet-known track briefly shows "Save to Liked
    // Songs" and then switches to "Remove from Liked Songs ✓" the
    // instant the background CheckSavedTracks call resolves.
    ctxMenu.open(e, () =>
      buildTrackMenu(track, {
        navArtist: (id) => {
          // Warm the artist's projection before the page mounts so its
          // first paint already has a name + hero — same trick the
          // inline artist link uses.
          const hit = track.artists.find((x) => x.id === id);
          if (hit) hintArtist(hit);
          nav.navigate({ kind: "artist", id });
        },
        navAlbum: (id) => {
          hintAlbum(track.album as Album);
          nav.navigate({ kind: "album", id });
        },
        toast: (msg, kind) => toast.push(msg, kind),
      }),
    );
  };

  return (
    <div
      ref={rowRef}
      style={lazyOffscreen ? OFFSCREEN_STYLE : undefined}
      className={`group flex items-center gap-3 px-2 py-1.5 rounded hover:bg-secondary/60 ${
        isCurrent ? "bg-secondary/40" : ""
      } ${onPlay || onTogglePlayback ? "cursor-pointer" : ""}`}
      onClick={handlePlay}
      onContextMenu={handleContextMenu}
    >
      <div className={`relative ${size} flex-shrink-0`}>
        {trackNumber !== undefined ? (
          // Number column for album rows. Hidden when this is the
          // current track (Volume/Pause overlay takes its slot), on
          // hover (play/pause/play icon overlays), and while pending
          // (spinner takes the gutter).
          <div
            className={`${size} flex items-center justify-center text-xs tabular-nums font-mono text-muted-foreground/70 ${
              isCurrent || isPending ? "opacity-0" : "group-hover:opacity-0"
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
          // between click and the playback-transition event.
          <div className={`absolute inset-0 flex items-center justify-center rounded-sm ${trackNumber !== undefined ? "" : "bg-black/60"}`}>
            <Loader2 size={14} className="text-primary animate-spin" />
          </div>
        ) : isCurrent && isPlaying ? (
          // Active track, audio playing. Default: Volume2. Hover swaps
          // to Pause — clicking the row pauses without restarting.
          <>
            <div className={`absolute inset-0 flex items-center justify-center rounded-sm transition group-hover:opacity-0 ${trackNumber !== undefined ? "" : "bg-black/50"}`}>
              <Volume2 size={14} className="text-primary" />
            </div>
            <div className={`absolute inset-0 flex items-center justify-center rounded-sm opacity-0 group-hover:opacity-100 transition ${trackNumber !== undefined ? "" : "bg-black/60"}`}>
              <PauseIcon size={14} className={trackNumber !== undefined ? "text-foreground" : "text-white"} fill="currentColor" />
            </div>
          </>
        ) : isCurrent && onTogglePlayback ? (
          // Paused current track: show Play at REST (not hover-gated) so the
          // row doesn't go blank — its number is hidden because it's current.
          // Slightly dimmed at rest, full on hover. Click resumes (via
          // onTogglePlayback).
          <div className={`absolute inset-0 flex items-center justify-center rounded-sm opacity-70 group-hover:opacity-100 transition ${trackNumber !== undefined ? "" : "bg-black/60"}`}>
            <Play size={14} className={trackNumber !== undefined ? "text-foreground" : "text-white"} fill="currentColor" />
          </div>
        ) : onPlay ? (
          // Non-current playable row: Play on hover; the track number (or
          // cover) shows at rest. Click starts new playback.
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

      <LikeButton trackId={track.id} size={14} revealOnHover className="p-1.5" />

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

// track is compared by reference: list state holds stable Track refs across
// parent re-renders, so an unchanged row's track object is identical. The
// callback props are compared by reference too — call sites must pass
// stable handlers (useCallback) for the memo to actually bail.
export const TrackRow = memo(TrackRowImpl, (a, b) => {
  return (
    a.track === b.track &&
    a.isCurrent === b.isCurrent &&
    a.isPlaying === b.isPlaying &&
    a.isPending === b.isPending &&
    a.dense === b.dense &&
    a.trackNumber === b.trackNumber &&
    a.hideArtists === b.hideArtists &&
    a.hideAlbum === b.hideAlbum &&
    a.onPlay === b.onPlay &&
    a.onTogglePlayback === b.onTogglePlayback &&
    a.onAddToQueue === b.onAddToQueue &&
    a.lazyOffscreen === b.lazyOffscreen
  );
});
