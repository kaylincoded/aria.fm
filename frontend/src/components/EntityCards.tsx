import { Disc3 } from "lucide-react";
import type { Album, Artist, Playlist } from "@aria-fm/sdk";
import { artistNames, artUrl, releaseYearOf } from "../lib/entity";
import { useTrackArt } from "../lib/imageCache";
import { FadeImg } from "./FadeImg";
import { Emph } from "../lib/libraryFilter";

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
  highlight,
}: {
  album: Album;
  onClick: () => void;
  onContextMenu?: (e: React.MouseEvent) => void;
  // Normalized Library-filter query; matched runs emphasize by weight
  // (aria.fm-m9v.7.7 D4).
  highlight?: string;
}) {
  const cover = useTrackArt(artUrl(album.artwork, "large"));
  const year = releaseYearOf(album.releaseDate);
  // Hover matches the artist page's album grid (aria.fm-x8xt). The same
  // object was hovering two different ways depending on which page it was
  // on: here the cover zoomed, there a panel lifted behind the whole tile.
  // The panel won — it reads as "this card is the target" rather than as the
  // artwork moving, and it does not push the image under its own rounded
  // corners. Both grids were already identical, so the card was the whole
  // difference.
  return (
    <button
      onClick={onClick}
      onContextMenu={onContextMenu}
      data-testid="album-card"
      className="group text-left cursor-pointer p-2 rounded hover:bg-secondary/40 transition"
    >
      <div className="aspect-square bg-secondary rounded overflow-hidden shadow-lg flex items-center justify-center">
        {cover ? (
          <FadeImg
            src={cover}
            alt={album.title}
            className="w-full h-full object-cover"
          />
        ) : (
          <Disc3
            size={28}
            className="text-muted-foreground/40"
            strokeWidth={1.25}
          />
        )}
      </div>
      <div className="truncate text-sm mt-2 text-foreground">
        <Emph text={album.title} q={highlight} />
      </div>
      <div className="truncate text-xs text-muted-foreground/80">
        <Emph
          text={artistNames(album.artists) || "—"}
          q={highlight}
          muted
        />
        {year ? ` · ${year}` : ""}
      </div>
    </button>
  );
}

export function ArtistCard({
  artist,
  onClick,
  onContextMenu,
  highlight,
}: {
  artist: Artist;
  onClick: () => void;
  onContextMenu?: (e: React.MouseEvent) => void;
  highlight?: string;
}) {
  const cover = useTrackArt(artUrl(artist.artwork, "large"));
  return (
    <button
      onClick={onClick}
      onContextMenu={onContextMenu}
      data-testid="artist-card"
      className="group text-left"
    >
      <div className="aspect-square bg-secondary rounded-full overflow-hidden shadow-lg">
        {cover && (
          <FadeImg
            src={cover}
            alt={artist.name}
            className="w-full h-full object-cover group-hover:scale-105 transition"
          />
        )}
      </div>
      <div className="truncate text-sm mt-2 text-center text-foreground">
        <Emph text={artist.name} q={highlight} />
      </div>
      <div className="truncate text-xs text-center text-muted-foreground/80">
        Artist
      </div>
    </button>
  );
}

export function PlaylistCard({
  playlist,
  onClick,
  onContextMenu,
  highlight,
}: {
  playlist: Playlist;
  onClick: () => void;
  onContextMenu?: (e: React.MouseEvent) => void;
  highlight?: string;
}) {
  const cover = useTrackArt(artUrl(playlist.artwork, "large"));
  return (
    <button
      onClick={onClick}
      onContextMenu={onContextMenu}
      data-testid="playlist-card"
      className="group text-left"
    >
      <div className="aspect-square bg-secondary rounded overflow-hidden shadow-lg">
        {cover && (
          <FadeImg
            src={cover}
            alt={playlist.title}
            className="w-full h-full object-cover group-hover:scale-105 transition"
          />
        )}
      </div>
      <div className="truncate text-sm mt-2 text-foreground">
        <Emph text={playlist.title} q={highlight} />
      </div>
      <div className="truncate text-xs text-muted-foreground/80">
        by {playlist.owner?.displayName || "—"}
      </div>
    </button>
  );
}
