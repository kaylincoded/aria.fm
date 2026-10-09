import { memo, useRef } from "react";
import {
  ListPlus,
  Loader2,
  Pause as PauseIcon,
  Play,
} from "lucide-react";
import { useToast } from "./Toast";
import { LikeButton } from "./LikeButton";
import { fmtTime } from "../lib/format";
import { useContextMenu } from "../lib/contextMenu";
import { warmAlbum, warmArtist } from "../lib/entityCache";
import { hintAlbum, hintArtist, hintFocusTrack } from "../lib/hints";
import { useTrackArt } from "../lib/imageCache";
import { Emph } from "../lib/libraryFilter";
import { buildTrackMenu } from "../lib/menus/track";
import { useNav } from "../lib/nav";
import type { ArtistCredit, Track } from "@aria-fm/sdk";
import { artUrl, refKey } from "../lib/entity";
import { legacyId, legacyUri } from "../lib/legacy";
import { FadeImg } from "./FadeImg";

interface Props {
  track: Track;
  // This row is the currently-loaded track, whether or not audio is playing.
  isCurrent?: boolean;
  // Audio is currently playing for this track. Only meaningful when
  // isCurrent is also true.
  isPlaying?: boolean;
  // A play was just initiated on this row but hasn't started yet. Cleared by
  // App when playback transitions.
  isPending?: boolean;
  dense?: boolean;
  // When provided, replaces the cover-art slot with a number column of the
  // same width (AlbumPage).
  trackNumber?: number;
  // Hides the artists sub-line (album pages, where every row shares them).
  hideArtists?: boolean;
  // Hides the album column (album pages).
  hideAlbum?: boolean;
  // Let a long title use a second line instead of an ellipsis. Only safe
  // for lists that are not virtualized: the library's Virtuoso list needs a
  // stable row height (aria.fm-b0a4).
  wrapTitle?: boolean;
  // Click on a non-current row → onPlay (start new playback).
  onPlay?: (uri: string) => void;
  // Click on the current row → onTogglePlayback. When omitted, current-row
  // clicks fall through to onPlay, which restarts from 0:00.
  onTogglePlayback?: () => void;
  onAddToQueue?: (uri: string) => void;
  // Set on rows in long lists: `content-visibility: auto` skips layout/paint
  // for off-screen rows without removing them from the DOM.
  lazyOffscreen?: boolean;
  // Normalized Library-filter query. Matches are emphasized by weight, never
  // color: the rose is reserved for playback intent (aria.fm-m9v.7.7).
  highlight?: string;
}

// Placeholder size for off-screen rows under content-visibility. `auto`
// lets the engine remember each row's real height after it first renders,
// so the scrollbar stays stable; ~3.25rem matches a standard TrackRow.
const OFFSCREEN_STYLE: React.CSSProperties = {
  contentVisibility: "auto",
  containIntrinsicSize: "auto 3.25rem",
};

// The current row's rest-state indicator: bars that bounce while playing and
// hold while paused, so the state doesn't rely on color alone (aria.fm-6al).
// Animation lives in globals.css.
function EqGlyph({ playing }: { playing: boolean }) {
  return (
    <div
      className="flex h-3.5 items-end justify-center gap-[2px]"
      aria-hidden
    >
      {[0, 1, 2].map((i) => (
        <span
          key={i}
          className={`eq-bar w-[3px] rounded-full bg-primary ${
            playing ? "eq-bar-live" : ""
          }`}
        />
      ))}
    </div>
  );
}

// Reusable track row. Memoized so the playback tick doesn't re-render every
// row; callback props must be referentially stable at the call sites.
function TrackRowImpl({
  track,
  isCurrent,
  isPlaying,
  isPending,
  dense,
  wrapTitle,
  trackNumber,
  hideArtists,
  hideAlbum,
  onPlay,
  onTogglePlayback,
  onAddToQueue,
  lazyOffscreen,
  highlight,
}: Props) {
  const nav = useNav();
  const ctxMenu = useContextMenu();
  const toast = useToast();
  const rowRef = useRef<HTMLDivElement>(null);
  const cover = useTrackArt(artUrl(track.album?.artwork ?? track.artwork, "small"));
  // The ids and URI the legacy routes, caches and play still take
  // (lib/legacy.ts, until lf48.3.5).
  const uri = legacyUri(track.refs);
  const albumId = legacyId(track.album?.refs);
  // No per-row scroll prefetch (aria.fm-75t): a fast scroll made it a storm
  // of network calls competing with paint. Hover warms instead.

  // Smaller cover at phone width, where the title needs the room
  // (aria.fm-b0a4).
  const size = dense ? "w-8 h-8 sm:w-9 sm:h-9" : "w-9 h-9 sm:w-10 sm:h-10";
  // Weight on top of the pink, since color alone doesn't carry (globals.css
  // maps 600-700 to Creato's real Bold cut, so semibold doesn't faux-bold).
  const titleColor = isCurrent
    ? "text-primary font-semibold"
    : "text-foreground";

  const handlePlay = () => {
    // Without this, clicking the active row would restart it from 0:00.
    if (isCurrent && onTogglePlayback) {
      onTogglePlayback();
      return;
    }
    onPlay?.(uri);
  };
  const handleAddToQueue = (e: React.MouseEvent) => {
    e.stopPropagation();
    onAddToQueue?.(uri);
  };
  // stopPropagation keeps inline links from also playing the row. hintX
  // stashes a partial projection so the detail page's first paint isn't a
  // skeleton.
  const goArtist = (a: ArtistCredit) => (e: React.MouseEvent) => {
    e.stopPropagation();
    hintArtist(a);
    nav.navigate({ kind: "artist", id: legacyId(a.refs) });
  };
  // The title links exactly where the album column is shown. AlbumPage
  // (hideAlbum) would push a duplicate route, and the queue panel (dense)
  // plays from a clicked track NAME (e2e/queue.spec.ts relies on it).
  const titleLinksToAlbum = !dense && !hideAlbum && !!albumId;
  // The title leaves the one-shot focus hint AlbumPage consumes to scroll
  // the track into view, like CommandPalette's track rows (aria.fm-rp5q).
  // The album COLUMN deliberately does not: it means "take me to the album".
  const goTrack = (e: React.MouseEvent) => {
    e.stopPropagation();
    if (track.album) hintAlbum(track.album);
    hintFocusTrack(albumId, uri);
    nav.navigate({ kind: "album", id: albumId });
  };
  const goAlbum = (e: React.MouseEvent) => {
    e.stopPropagation();
    if (track.album) hintAlbum(track.album);
    nav.navigate({ kind: "album", id: albumId });
  };
  const handleContextMenu = (e: React.MouseEvent) => {
    // A factory, not a static array, so the menu re-renders when the
    // librarySet cache resolves the track's saved state.
    ctxMenu.open(e, () =>
      buildTrackMenu(track, {
        navArtist: (id) => {
          // Hint the artist before the page mounts, like the inline link.
          const hit = track.artists.find((x) => legacyId(x.refs) === id);
          if (hit) hintArtist(hit);
          nav.navigate({ kind: "artist", id });
        },
        navAlbum: (id) => {
          if (track.album) hintAlbum(track.album);
          nav.navigate({ kind: "album", id });
        },
        navRadio: (seed) => nav.navigate({ kind: "station", seed }),
        toast: (msg, kind, icon) => toast.push(msg, kind, icon),
      }),
    );
  };

  return (
    <div
      ref={rowRef}
      // The only handle a test has on a track row: it has no a11y role, and
      // matching the track name also hits the now-playing bar (aria.fm-01xx).
      data-testid="track-row"
      style={lazyOffscreen ? OFFSCREEN_STYLE : undefined}
      className={`group relative flex items-center gap-2 sm:gap-3 px-1.5 sm:px-2 py-1.5 rounded ${
        isCurrent
          ? "bg-primary/10 hover:bg-primary/15"
          : "hover:bg-secondary/40"
      } ${onPlay || onTogglePlayback ? "cursor-pointer" : ""}`}
      onClick={handlePlay}
      onContextMenu={handleContextMenu}
    >
      {/* Leading edge bar — one more non-color cue for the current row. */}
      {isCurrent && (
        <span
          className="absolute left-0 top-1 bottom-1 w-0.5 rounded-full bg-primary"
          aria-hidden
        />
      )}
      <div className={`relative ${size} flex-shrink-0`}>
        {trackNumber !== undefined ? (
          // Number column for album rows. Hidden when current, on hover, and
          // while pending, where an overlay takes its slot.
          <div
            className={`${size} flex items-center justify-center text-xs tabular-nums font-mono text-muted-foreground/70 ${
              isCurrent || isPending ? "opacity-0" : "group-hover:opacity-0"
            } transition`}
          >
            {trackNumber}
          </div>
        ) : cover ? (
          <FadeImg
            src={cover}
            decoding="async"
            loading="lazy"
            className={`${size} rounded-sm object-cover`}
          />
        ) : (
          <div className={`${size} rounded-sm bg-secondary`} />
        )}
        {isPending ? (
          // Spinner overrides every other overlay until playback transitions.
          <div className={`absolute inset-0 flex items-center justify-center rounded-sm ${trackNumber !== undefined ? "" : "bg-scrim-artwork/60"}`}>
            <Loader2 size={14} className="text-primary animate-spin" />
          </div>
        ) : isCurrent && isPlaying ? (
          // Playing: animated bars, Pause on hover.
          <>
            <div className={`absolute inset-0 flex items-center justify-center rounded-sm transition group-hover:opacity-0 ${trackNumber !== undefined ? "" : "bg-scrim-artwork/50"}`}>
              <EqGlyph playing />
            </div>
            <div className={`absolute inset-0 flex items-center justify-center rounded-sm opacity-0 group-hover:opacity-100 transition ${trackNumber !== undefined ? "" : "bg-scrim-artwork/60"}`}>
              <PauseIcon size={14} className={trackNumber !== undefined ? "text-foreground" : "text-on-artwork"} fill="currentColor" />
            </div>
          </>
        ) : isCurrent && onTogglePlayback ? (
          // Paused current track: static bars at rest so the row doesn't go
          // blank (its number is hidden). Play on hover.
          <>
            <div className={`absolute inset-0 flex items-center justify-center rounded-sm transition group-hover:opacity-0 ${trackNumber !== undefined ? "" : "bg-scrim-artwork/50"}`}>
              <EqGlyph playing={false} />
            </div>
            <div className={`absolute inset-0 flex items-center justify-center rounded-sm opacity-0 group-hover:opacity-100 transition ${trackNumber !== undefined ? "" : "bg-scrim-artwork/60"}`}>
              <Play size={14} className={trackNumber !== undefined ? "text-foreground" : "text-on-artwork"} fill="currentColor" />
            </div>
          </>
        ) : onPlay ? (
          // Non-current playable row: Play on hover.
          <div className={`absolute inset-0 flex items-center justify-center rounded-sm opacity-0 group-hover:opacity-100 transition ${trackNumber !== undefined ? "" : "bg-scrim-artwork/60"}`}>
            <Play size={14} className={trackNumber !== undefined ? "text-foreground" : "text-on-artwork"} fill="currentColor" />
          </div>
        ) : null}
      </div>

      <div className="min-w-0 flex-1">
        {/* The title links to the album (aria.fm-rp5q): there is no track
            route. */}
        {titleLinksToAlbum ? (
          <button
            onClick={goTrack}
            onMouseEnter={() => warmAlbum(albumId)}
            title={track.title}
            // NOT `block`: sized to its text so the space beside a short title
            // still plays the row.
            className={`text-left max-w-full text-sm ${titleColor} hover:underline transition ${
              wrapTitle ? "line-clamp-2 break-words" : "truncate"
            }`}
          >
            <Emph text={track.title} q={highlight} />
          </button>
        ) : (
          <div
            className={`text-sm ${titleColor} ${
              wrapTitle ? "line-clamp-2 break-words" : "truncate"
            }`}
            title={track.title}
          >
            <Emph text={track.title} q={highlight} />
          </div>
        )}
        {!hideArtists && (
          // Full-strength muted-foreground (not /80) on the row's secondary
          // text: the /80 knockdown failed contrast over hero backdrops
          // (aria.fm-6al), and the token already whispers at 60%.
          <div className="truncate text-xs text-muted-foreground">
            {track.artists.map((a, i) => (
              <span key={refKey(a.refs) || a.name}>
                {i > 0 && ", "}
                <button
                  onClick={goArtist(a)}
                  onMouseEnter={() => warmArtist(legacyId(a.refs))}
                  className="hover:text-foreground hover:underline transition"
                >
                  <Emph text={a.name} q={highlight} muted />
                </button>
              </span>
            ))}
          </div>
        )}
      </div>

      {!dense && !hideAlbum && (
        <div className="hidden md:block min-w-0 flex-1 truncate text-xs text-muted-foreground">
          <button
            onClick={goAlbum}
            onMouseEnter={() => warmAlbum(albumId)}
            className="hover:text-foreground hover:underline transition truncate text-left max-w-full"
          >
            <Emph text={track.album?.title ?? ""} q={highlight} muted />
          </button>
        </div>
      )}

      <LikeButton trackId={legacyId(track.refs)} size={14} className="p-1.5" />

      {onAddToQueue && (
        <button
          onClick={handleAddToQueue}
          // hidden, not just transparent, below md (aria.fm-b0a4): opacity-0
          // still reserves width the title needs. The context menu has the
          // same verb.
          className="hidden md:block p-1.5 text-muted-foreground/80 hover:text-foreground opacity-0 group-hover:opacity-100 transition"
          aria-label="Add to queue"
          title="Add to queue"
        >
          <ListPlus size={14} />
        </button>
      )}

      <span className="w-10 sm:w-12 text-right text-xs text-muted-foreground tabular-nums font-mono">
        {fmtTime(track.durationMs)}
      </span>
    </div>
  );
}

// All props compare by reference: list state holds stable Track refs (and
// lib/legacy's sdkTrack returns the same object for the same legacy track),
// and call sites must pass stable handlers (useCallback) for the memo to bail.
export const TrackRow = memo(TrackRowImpl, (a, b) => {
  return (
    a.track === b.track &&
    a.isCurrent === b.isCurrent &&
    a.isPlaying === b.isPlaying &&
    a.isPending === b.isPending &&
    a.dense === b.dense &&
    a.wrapTitle === b.wrapTitle &&
    a.trackNumber === b.trackNumber &&
    a.hideArtists === b.hideArtists &&
    a.hideAlbum === b.hideAlbum &&
    a.onPlay === b.onPlay &&
    a.onTogglePlayback === b.onTogglePlayback &&
    a.onAddToQueue === b.onAddToQueue &&
    a.lazyOffscreen === b.lazyOffscreen &&
    a.highlight === b.highlight
  );
});
