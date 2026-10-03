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
  // Let a long title use a second line instead of an ellipsis. Only safe
  // for lists that are not virtualised (album, artist, playlist, station) —
  // the library's Virtuoso list needs a stable row height (aria.fm-b0a4).
  wrapTitle?: boolean;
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
  // Normalized (normQuery) Library-filter query. When set, the matched
  // substring in title/artists/album renders emphasized by weight — never
  // color (the rose stays reserved for playback intent, aria.fm-m9v.7.7).
  highlight?: string;
}

// Placeholder size for off-screen rows under content-visibility. `auto`
// lets the engine remember each row's real height after it first renders,
// so the scrollbar stays stable; ~3.25rem matches a standard TrackRow.
const OFFSCREEN_STYLE: React.CSSProperties = {
  contentVisibility: "auto",
  containIntrinsicSize: "auto 3.25rem",
};

// The current row's rest-state indicator: three bars that bounce while
// audio plays and hold static heights while paused — the playing state
// reads without relying on the pink title alone (aria.fm-6al). Bar
// heights/animation live in globals.css next to the .slider styles.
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
  // Per-row scroll prefetch REMOVED (aria.fm-75t). The in-view observer
  // fired warm() for every row crossing the viewport, which on a fast
  // library scroll became a storm of hundreds of network calls competing
  // with paint on the render thread (75–131 ms/s paint — see
  // docs/research/webkit-hyprland-performance.md). Entity getters are now
  // store-backed (SQLite read-through), so detail pages read local rows on
  // nav; hover (onMouseEnter) still warms intentionally.

  // The gutter holds a 40px cover on desktop; at phone width that is 40px
  // spent on art the title needs more (aria.fm-b0a4).
  const size = dense ? "w-8 h-8 sm:w-9 sm:h-9" : "w-9 h-9 sm:w-10 sm:h-10";
  // Current row gets weight on top of the pink — the title still reads as
  // "playing" where color alone wouldn't carry (globals.css maps 600-700
  // to Creato's real Bold cut, so semibold doesn't faux-bold).
  const titleColor = isCurrent
    ? "text-primary font-semibold"
    : "text-foreground";

  const handlePlay = () => {
    // Current track click → toggle pause/resume in place. Without this
    // guard, clicking the active row would restart it from 0:00.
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
  // stopPropagation keeps the row's onClick (play) from firing when the
  // user is targeting an inline link instead of the row body. hintX
  // stashes the partial projection so the detail page's first paint
  // shows real name/cover instead of skeleton.
  const goArtist = (a: ArtistCredit) => (e: React.MouseEvent) => {
    e.stopPropagation();
    hintArtist(a);
    nav.navigate({ kind: "artist", id: legacyId(a.refs) });
  };
  // The title links exactly where the album column is shown — the same
  // `!dense && !hideAlbum` the column itself uses, so a row is never
  // internally inconsistent about whether its album is reachable.
  //
  // That rules out two places deliberately. AlbumPage (hideAlbum) is already
  // looking at the album, so a link would push a duplicate route. The queue
  // panel (dense) exists to play from a position, and e2e/queue.spec.ts
  // clicks a track NAME to do it — turning that into navigation would break
  // both the test and the panel's whole job.
  const titleLinksToAlbum = !dense && !hideAlbum && !!albumId;
  // The title navigates to a TRACK, not to an album, so it leaves the
  // one-shot focus hint AlbumPage consumes to scroll that row into view —
  // the same hand-off CommandPalette's track rows use (aria.fm-rp5q).
  // Without it, clicking a song near the end of a long album drops you at
  // the top with no sign of the song you asked for.
  //
  // The album COLUMN deliberately does not set it: that link means "take me
  // to the album", and centring a row would be answering a question nobody
  // asked.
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
      // The only handle a test has on a track row. Measured before adding it:
      // getByRole("row") and getByRole("listitem") both return 0 — a row is a
      // plain div inside a Virtuoso list, so it is not ambiguous in the
      // accessibility tree, it is absent from it. Matching on the track name
      // instead returns 2 (the row, and the now-playing bar showing the same
      // track), which is how a spec ends up asserting against the transport
      // while believing it is asserting against the list (aria.fm-01xx).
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
          // Spinner overrides every other overlay — bridges the gap
          // between click and the playback-transition event.
          <div className={`absolute inset-0 flex items-center justify-center rounded-sm ${trackNumber !== undefined ? "" : "bg-scrim-artwork/60"}`}>
            <Loader2 size={14} className="text-primary animate-spin" />
          </div>
        ) : isCurrent && isPlaying ? (
          // Active track, audio playing. Default: animated equalizer bars.
          // Hover swaps to Pause — clicking the row pauses without
          // restarting.
          <>
            <div className={`absolute inset-0 flex items-center justify-center rounded-sm transition group-hover:opacity-0 ${trackNumber !== undefined ? "" : "bg-scrim-artwork/50"}`}>
              <EqGlyph playing />
            </div>
            <div className={`absolute inset-0 flex items-center justify-center rounded-sm opacity-0 group-hover:opacity-100 transition ${trackNumber !== undefined ? "" : "bg-scrim-artwork/60"}`}>
              <PauseIcon size={14} className={trackNumber !== undefined ? "text-foreground" : "text-on-artwork"} fill="currentColor" />
            </div>
          </>
        ) : isCurrent && onTogglePlayback ? (
          // Paused current track: static equalizer bars at REST (not
          // hover-gated) so the row doesn't go blank — its number is hidden
          // because it's current. Hover swaps to Play; click resumes (via
          // onTogglePlayback).
          <>
            <div className={`absolute inset-0 flex items-center justify-center rounded-sm transition group-hover:opacity-0 ${trackNumber !== undefined ? "" : "bg-scrim-artwork/50"}`}>
              <EqGlyph playing={false} />
            </div>
            <div className={`absolute inset-0 flex items-center justify-center rounded-sm opacity-0 group-hover:opacity-100 transition ${trackNumber !== undefined ? "" : "bg-scrim-artwork/60"}`}>
              <Play size={14} className={trackNumber !== undefined ? "text-foreground" : "text-on-artwork"} fill="currentColor" />
            </div>
          </>
        ) : onPlay ? (
          // Non-current playable row: Play on hover; the track number (or
          // cover) shows at rest. Click starts new playback.
          <div className={`absolute inset-0 flex items-center justify-center rounded-sm opacity-0 group-hover:opacity-100 transition ${trackNumber !== undefined ? "" : "bg-scrim-artwork/60"}`}>
            <Play size={14} className={trackNumber !== undefined ? "text-foreground" : "text-on-artwork"} fill="currentColor" />
          </div>
        ) : null}
      </div>

      <div className="min-w-0 flex-1">
        {/* The title is a link to the album (aria.fm-rp5q). The artists
            sub-line and the album column were already links, so the most
            obvious thing in the row to click was the one thing that was not
            one — and right-click ▸ Go to album was the only way out of a
            song into its context.

            Not a link to the SONG: there is no track route. If a song page
            ever lands, this retargets in one line.

            Suppressed when hideAlbum is set, which only AlbumPage does:
            linking to the album already on screen would push a duplicate
            route onto the stack. */}
        {titleLinksToAlbum ? (
          <button
            onClick={goTrack}
            onMouseEnter={() => warmAlbum(albumId)}
            // A hover tooltip is not an answer on touch, but it costs nothing
            // and helps the pointer case where the name is still clipped.
            title={track.title}
            // NOT `block`: that made the link fill the whole title column and
            // swallow row clicks meant for play. Sized to its text, like the
            // album column's link, so the empty space beside a short title
            // still belongs to the row.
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
          // hidden, not just transparent, below md (aria.fm-b0a4): the
          // button is hover-only, but opacity-0 still reserves ~26px of every
          // row — enough to truncate the title early at narrow widths, for an
          // affordance a touch/narrow user can't reach anyway. The row's
          // context menu carries the same verb.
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

// track is compared by reference: list state holds stable Track refs across
// parent re-renders, so an unchanged row's track object is identical. Pages
// still holding legacy tracks convert them with lib/legacy's sdkTrack, which
// returns the same object for the same legacy track. The
// callback props are compared by reference too — call sites must pass
// stable handlers (useCallback) for the memo to actually bail.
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
