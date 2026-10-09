// open.spotify.com share-URL builders for lib/legacy.ts. SDK entities carry
// their own share link, so this goes with the last M2 cluster (aria.fm-lf48.3.5).

export const trackURL = (id: string): string =>
  `https://open.spotify.com/track/${id}`;
export const albumURL = (id: string): string =>
  `https://open.spotify.com/album/${id}`;
export const artistURL = (id: string): string =>
  `https://open.spotify.com/artist/${id}`;
export const playlistURL = (id: string): string =>
  `https://open.spotify.com/playlist/${id}`;
