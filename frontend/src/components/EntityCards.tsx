import { Disc3 } from "lucide-react";
import { useTrackArt } from "../lib/imageCache";
import type { Album, Artist, Playlist } from "../types/spotify";

// Shared grid + entity cards used by both Search results and the
// Library tabs. Each card takes onClick (navigate) and an optional
// onContextMenu (right-click menu).

export function Grid({ children }: { children: React.ReactNode }) {
  return (
    <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-4">
      {children}
    </div>
  );
}

export function AlbumCard({
  album,
  onClick,
  onContextMenu,
}: {
  album: Album;
  onClick: () => void;
  onContextMenu?: (e: React.MouseEvent) => void;
}) {
  const cover = useTrackArt(album.images?.[0]?.url);
  const year = album.release_date?.slice(0, 4);
  return (
    <button onClick={onClick} onContextMenu={onContextMenu} className="group text-left">
      <div className="aspect-square bg-secondary rounded overflow-hidden shadow-lg flex items-center justify-center">
        {cover ? (
          <img
            src={cover}
            alt={album.name}
            className="w-full h-full object-cover group-hover:scale-105 transition"
          />
        ) : (
          <Disc3 size={28} className="text-muted-foreground/40" strokeWidth={1.25} />
        )}
      </div>
      <div className="truncate text-sm mt-2 text-foreground">{album.name}</div>
      <div className="truncate text-xs text-muted-foreground/80">
        {album.artists?.map((a) => a.name).join(", ") || "—"}
        {year ? ` · ${year}` : ""}
      </div>
    </button>
  );
}

export function ArtistCard({
  artist,
  onClick,
  onContextMenu,
}: {
  artist: Artist;
  onClick: () => void;
  onContextMenu?: (e: React.MouseEvent) => void;
}) {
  const cover = useTrackArt(artist.images?.[0]?.url);
  return (
    <button onClick={onClick} onContextMenu={onContextMenu} className="group text-left">
      <div className="aspect-square bg-secondary rounded-full overflow-hidden shadow-lg">
        {cover && (
          <img
            src={cover}
            alt={artist.name}
            className="w-full h-full object-cover group-hover:scale-105 transition"
          />
        )}
      </div>
      <div className="truncate text-sm mt-2 text-center text-foreground">{artist.name}</div>
      <div className="truncate text-xs text-center text-muted-foreground/80">Artist</div>
    </button>
  );
}

export function PlaylistCard({
  playlist,
  onClick,
  onContextMenu,
}: {
  playlist: Playlist;
  onClick: () => void;
  onContextMenu?: (e: React.MouseEvent) => void;
}) {
  const cover = useTrackArt(playlist.images?.[0]?.url);
  return (
    <button onClick={onClick} onContextMenu={onContextMenu} className="group text-left">
      <div className="aspect-square bg-secondary rounded overflow-hidden shadow-lg">
        {cover && (
          <img
            src={cover}
            alt={playlist.name}
            className="w-full h-full object-cover group-hover:scale-105 transition"
          />
        )}
      </div>
      <div className="truncate text-sm mt-2 text-foreground">{playlist.name}</div>
      <div className="truncate text-xs text-muted-foreground/80">
        by {playlist.owner.display_name || playlist.owner.id}
      </div>
    </button>
  );
}
