// Groups a search's items by what they are, for the per-kind tabs and
// palette sections (aria.fm-lf48.3.2). The provider returns one list; the
// order within each kind is the provider's.

import type { Album, Artist, Playlist, SearchResponse, Track } from "@aria-fm/sdk";

// The kinds the search page and palette ask for.
export type SearchKind = "track" | "album" | "artist" | "playlist";

export interface GroupedResults {
  tracks: Track[];
  albums: Album[];
  artists: Artist[];
  playlists: Playlist[];
}

export function groupResults(r: SearchResponse): GroupedResults {
  const out: GroupedResults = { tracks: [], albums: [], artists: [], playlists: [] };
  for (const it of r.items) {
    switch (it.item.case) {
      case "track":
        out.tracks.push(it.item.value);
        break;
      case "album":
        out.albums.push(it.item.value);
        break;
      case "artist":
        out.artists.push(it.item.value);
        break;
      case "playlist":
        out.playlists.push(it.item.value);
        break;
    }
  }
  return out;
}
