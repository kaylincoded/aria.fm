-- Artist-page REST caches (aria.fm-rl1p). Top tracks and the first
-- discography page were the only artist-page surfaces with zero caching at
-- any layer — every visit re-paid two full api.spotify.com round trips.
-- Both are served stale-while-revalidate via the app layer's entityTTL.
-- Keys are composite (artist id + market, or id + query params), not bare
-- Spotify ids, since the responses are market/param-scoped.
CREATE TABLE IF NOT EXISTS artist_top_tracks (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL DEFAULT '',
  data        TEXT NOT NULL,
  cached_at   INTEGER NOT NULL,
  accessed_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_artist_top_tracks_accessed ON artist_top_tracks(accessed_at);

CREATE TABLE IF NOT EXISTS artist_albums (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL DEFAULT '',
  data        TEXT NOT NULL,
  cached_at   INTEGER NOT NULL,
  accessed_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_artist_albums_accessed ON artist_albums(accessed_at);
