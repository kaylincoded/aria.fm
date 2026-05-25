import { useEffect, useState } from "react";
import { Disc3, ListMusic, Mic2 } from "lucide-react";
import * as backend from "../lib/backend";
import { useContextMenu } from "../lib/contextMenu";
import { formatError } from "../lib/format";
import { hintAlbum, hintArtist, hintPlaylist } from "../lib/hints";
import { buildAlbumMenu } from "../lib/menus/album";
import { buildArtistMenu } from "../lib/menus/artist";
import { buildPlaylistMenu } from "../lib/menus/playlist";
import { useNav } from "../lib/nav";
import { usePlaylistOps } from "../lib/playlistOps";
import { ensureCurrentUserID, peekCurrentUserID } from "../lib/userContext";
import type { Album, Artist, Playlist } from "../types/spotify";
import { AlbumCard, ArtistCard, Grid, PlaylistCard } from "./EntityCards";
import { EmptyState } from "./EmptyState";
import { SkeletonGrid } from "./Skeleton";
import { useToast } from "./Toast";

// The Library Albums / Artists / Playlists tabs. Each eagerly loads its
// whole list (these are usually a few hundred items at most) and renders
// the shared entity cards with click-to-navigate + right-click menus.

const PAGE = 50;

export function LibraryAlbums() {
  const nav = useNav();
  const toast = useToast();
  const ctxMenu = useContextMenu();
  const [albums, setAlbums] = useState<Album[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const acc: Album[] = [];
        let offset = 0;
        for (;;) {
          const page = await backend.GetSavedAlbums(PAGE, offset);
          acc.push(...page.items.map((i) => i.album));
          offset += page.items.length;
          if (page.items.length === 0 || offset >= page.total) break;
        }
        if (!cancelled) setAlbums(acc);
      } catch (e) {
        if (!cancelled) toast.push(formatError(e));
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [toast]);

  if (loading) return <SkeletonGrid count={10} />;
  if (albums.length === 0) {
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
      {albums.map((a) => (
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
}

export function LibraryArtists() {
  const nav = useNav();
  const toast = useToast();
  const ctxMenu = useContextMenu();
  const [artists, setArtists] = useState<Artist[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const acc: Artist[] = [];
        let after = "";
        for (;;) {
          const page = await backend.GetFollowedArtists(PAGE, after);
          acc.push(...page.items);
          if (!page.after || page.items.length === 0) break;
          after = page.after;
        }
        if (!cancelled) setArtists(acc);
      } catch (e) {
        if (!cancelled) toast.push(formatError(e));
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [toast]);

  if (loading) return <SkeletonGrid count={10} rounded />;
  if (artists.length === 0) {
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
      {artists.map((a) => (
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
}

export function LibraryPlaylists() {
  const nav = useNav();
  const toast = useToast();
  const ctxMenu = useContextMenu();
  const playlistOps = usePlaylistOps();
  const [playlists, setPlaylists] = useState<Playlist[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    ensureCurrentUserID();
    (async () => {
      try {
        const acc: Playlist[] = [];
        let offset = 0;
        for (;;) {
          const page = await backend.GetMyPlaylists(PAGE, offset);
          acc.push(...page.items);
          offset += page.items.length;
          if (page.items.length === 0 || offset >= page.total) break;
        }
        if (!cancelled) setPlaylists(acc);
      } catch (e) {
        if (!cancelled) toast.push(formatError(e));
      } finally {
        if (!cancelled) setLoading(false);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [toast]);

  if (loading) return <SkeletonGrid count={10} />;
  if (playlists.length === 0) {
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
      {playlists.map((p) => (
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
}
