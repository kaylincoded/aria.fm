import { memo, useEffect, useState } from "react";
import { Disc3, ListMusic, Mic2 } from "lucide-react";
import { useContextMenu } from "../lib/contextMenu";
import { hintAlbum, hintArtist, hintPlaylist } from "../lib/hints";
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

// The Library Albums / Artists / Playlists tabs. All three read from the
// userContext caches (one whole-library fetch per kind, one notify on
// completion); re-opening a tab is instant since the list is already
// cached, and the caches are warmed on Library mount.
//
// memo()'d because they take no props: LibraryPage re-renders on every
// playback tick, and without memo each tick would re-render the whole grid
// (and recreate every card's onClick/onContextMenu closure). With memo they
// only re-render when their own subscribe() fires (the library changed).

export const LibraryAlbums = memo(function LibraryAlbums() {
  const nav = useNav();
  const toast = useToast();
  const ctxMenu = useContextMenu();
  const [snap, setSnap] = useState(peekSavedAlbums);

  useEffect(() => {
    ensureSavedAlbums();
    return subscribe(() => setSnap(peekSavedAlbums()));
  }, []);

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
  return (
    <Grid>
      {snap.items.map((a) => (
        <AlbumCard
          key={a.id}
          album={a}
          onClick={() => {
            hintAlbum(a);
            nav.navigate({ kind: "album", id: a.id });
          }}
          onContextMenu={(e) =>
            ctxMenu.open(e, () =>
              buildAlbumMenu(a, {
                navArtist: (id) => nav.navigate({ kind: "artist", id }),
                toast: (m, k) => toast.push(m, k),
              }),
            )
          }
        />
      ))}
    </Grid>
  );
});

export const LibraryArtists = memo(function LibraryArtists() {
  const nav = useNav();
  const toast = useToast();
  const ctxMenu = useContextMenu();
  const [snap, setSnap] = useState(peekFollowedArtists);

  useEffect(() => {
    ensureFollowedArtists();
    return subscribe(() => setSnap(peekFollowedArtists()));
  }, []);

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
  return (
    <Grid>
      {snap.items.map((a) => (
        <ArtistCard
          key={a.id}
          artist={a}
          onClick={() => {
            hintArtist(a);
            nav.navigate({ kind: "artist", id: a.id });
          }}
          onContextMenu={(e) =>
            ctxMenu.open(e, () =>
              buildArtistMenu(a, { toast: (m, k) => toast.push(m, k) }),
            )
          }
        />
      ))}
    </Grid>
  );
});

export const LibraryPlaylists = memo(function LibraryPlaylists() {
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
  return (
    <Grid>
      {snap.items.map((p) => (
        <PlaylistCard
          key={p.id}
          playlist={p}
          onClick={() => {
            hintPlaylist(p);
            nav.navigate({ kind: "playlist", id: p.id });
          }}
          onContextMenu={(e) =>
            ctxMenu.open(e, () =>
              buildPlaylistMenu(p, {
                currentUserID: peekCurrentUserID(),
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
