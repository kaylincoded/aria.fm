-- What the service says about an artist (aria.fm-9ry6): the biography,
-- followers, top cities and links. One row per artist id; data is a
-- types.ArtistAbout. Served stale-while-revalidate, as artist_listeners is.
CREATE TABLE IF NOT EXISTS artist_about (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL DEFAULT '',
  data        TEXT NOT NULL,
  cached_at   INTEGER NOT NULL,
  accessed_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_artist_about_accessed ON artist_about(accessed_at);
