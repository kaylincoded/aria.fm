import { memo, useEffect, useState } from "react";
import { Disc3, ListMusic, Mic2 } from "lucide-react";
import { useContextMenu } from "../lib/contextMenu";
import { hintAlbum, hintArtist, hintPlaylist } from "../lib/hints";
import {
  albumMatches,
  artistMatches,
  playlistMatches,
} from "../lib/libraryFilter";
import { buildAlbumMenu } from "../lib/menus/album";
import { buildArtistMenu } from "../lib/menus/artist";
import { buildPlaylistMenu } from "../lib/menus/playlist";
import { useNav } from "../lib/nav";
import { usePlaylistOps } from "../lib/playlistOps";
import {
  ensureCurrentUserID,
  ensureFollowedArtists,
  ensureSavedAlbums,
  ensureUserPlaylists,
  peekCurrentUserID,
  peekFollowedArtists,
  peekSavedAlbums,
  peekUserPlaylistsSnapshot,
  subscribe,
} from "../lib/userContext";
import { AlbumCard, ArtistCard, Grid, PlaylistCard } from "./EntityCards";
import { EmptyState } from "./EmptyState";
import { SkeletonGrid } from "./Skeleton";
import { useToast } from "./Toast";
import { sdkAlbum, sdkArtist, sdkPlaylist } from "../lib/legacy";

// The Library Albums / Artists / Playlists tabs. All three read from the
// userContext caches (one whole-library fetch per kind, one notify on
// completion); re-opening a tab is instant since the list is already
// cached, and the caches are warmed on Library mount.
//
// memo()'d because LibraryPage re-renders on every playback tick, and
// without memo each tick would re-render the whole grid (and recreate every
// card's onClick/onContextMenu closure). With memo they only re-render when
// their own subscribe() fires (the library changed) or `filter` changes.
//
// `filter` is the Library filter's normalized query (aria.fm-m9v.7.7).
// When set, the grid narrows to matches; a zero-match grid renders null and
// LibraryPage owns the shared no-matches empty state. Ragged final rows are
// fine here — filter results are exhaustive, never truncated to square a
// grid (design D8).

interface GridFilterProps {
  filter?: string;
}

export const LibraryAlbums = memo(function LibraryAlbums({
  filter,
}: GridFilterProps) {
  const nav = useNav();
  const toast = useToast();
  const ctxMenu = useContextMenu();
  const [snap, setSnap] = useState(peekSavedAlbums);

  useEffect(() => {
    ensureSavedAlbums();
    return subscribe(() => setSnap(peekSavedAlbums()));
  }, []);

  const items = filter
    ? snap.items.filter((a) => albumMatches(a, filter))
    : snap.items;

  if (filter) {
    // Filtering: no skeleton, no per-grid empty state — matches render,
    // zero matches yield nothing (LibraryPage shows the shared empty state).
    if (items.length === 0) return null;
  } else {
    if (!snap.loaded && snap.items.length === 0) {
      return <SkeletonGrid count={10} />;
    }
    if (snap.loaded && snap.items.length === 0) {
      return (
        <EmptyState
          icon={<Disc3 size={40} strokeWidth={1.25} />}
          title="No saved albums"
          hint="Save an album from its page or right-click menu and it'll show up here."
        />
      );
    }
  }
  return (
    <Grid>
      {items.map((a) => (
        <AlbumCard
          key={a.id}
          album={sdkAlbum(a)}
          highlight={filter}
          onClick={() => {
            hintAlbum(a);
            nav.navigate({ kind: "album", id: a.id });
          }}
          onContextMenu={(e) =>
            ctxMenu.open(e, () =>
              buildAlbumMenu(sdkAlbum(a), {
                navArtist: (id) => nav.navigate({ kind: "artist", id }),
                navRadio: (seed) => nav.navigate({ kind: "station", seed }),
                toast: (m, k) => toast.push(m, k),
              }),
            )
          }
        />
      ))}
    </Grid>
  );
});

export const LibraryArtists = memo(function LibraryArtists({
  filter,
}: GridFilterProps) {
  const nav = useNav();
  const toast = useToast();
  const ctxMenu = useContextMenu();
  const [snap, setSnap] = useState(peekFollowedArtists);

  useEffect(() => {
    ensureFollowedArtists();
    return subscribe(() => setSnap(peekFollowedArtists()));
  }, []);

  const items = filter
    ? snap.items.filter((a) => artistMatches(a, filter))
    : snap.items;

  if (filter) {
    if (items.length === 0) return null;
  } else {
    if (!snap.loaded && snap.items.length === 0) {
      return <SkeletonGrid count={10} rounded />;
    }
    if (snap.loaded && snap.items.length === 0) {
      return (
        <EmptyState
          icon={<Mic2 size={40} strokeWidth={1.25} />}
          title="Not following anyone yet"
          hint="Follow an artist from their page or right-click menu to see them here."
        />
      );
    }
  }
  return (
    <Grid>
      {items.map((a) => (
        <ArtistCard
          key={a.id}
          artist={sdkArtist(a)}
          highlight={filter}
          onClick={() => {
            hintArtist(a);
            nav.navigate({ kind: "artist", id: a.id });
          }}
          onContextMenu={(e) =>
            ctxMenu.open(e, () =>
              buildArtistMenu(sdkArtist(a), {
                navRadio: (seed) => nav.navigate({ kind: "station", seed }),
                toast: (m, k) => toast.push(m, k),
              }),
            )
          }
        />
      ))}
    </Grid>
  );
});

export const LibraryPlaylists = memo(function LibraryPlaylists({
  filter,
}: GridFilterProps) {
  const nav = useNav();
  const toast = useToast();
  const ctxMenu = useContextMenu();
  const playlistOps = usePlaylistOps();
  const [snap, setSnap] = useState(peekUserPlaylistsSnapshot);

  useEffect(() => {
    ensureCurrentUserID();
    ensureUserPlaylists();
    return subscribe(() => setSnap(peekUserPlaylistsSnapshot()));
  }, []);

  const items = filter
    ? snap.items.filter((p) => playlistMatches(p, filter))
    : snap.items;

  if (filter) {
    if (items.length === 0) return null;
  } else {
    if (!snap.loaded && snap.items.length === 0) {
      return <SkeletonGrid count={10} />;
    }
    if (snap.loaded && snap.items.length === 0) {
      return (
        <EmptyState
          icon={<ListMusic size={40} strokeWidth={1.25} />}
          title="No playlists"
          hint="Create one from any track's “Add to playlist” menu."
        />
      );
    }
  }
  return (
    <Grid>
      {items.map((p) => (
        <PlaylistCard
          key={p.id}
          playlist={sdkPlaylist(p, peekCurrentUserID())}
          highlight={filter}
          onClick={() => {
            hintPlaylist(p);
            nav.navigate({ kind: "playlist", id: p.id });
          }}
          onContextMenu={(e) =>
            ctxMenu.open(e, () =>
              buildPlaylistMenu(sdkPlaylist(p, peekCurrentUserID()), {
                navRadio: (seed) => nav.navigate({ kind: "station", seed }),
                toast: (m, k) => toast.push(m, k),
                onEdit: playlistOps.editPlaylist,
                onDelete: playlistOps.deletePlaylist,
              }),
            )
          }
        />
      ))}
    </Grid>
  );
});
