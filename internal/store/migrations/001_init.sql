-- Local metadata cache. Mirrors db.embeddable.music (tracks / albums /
-- artists / playlists) for aria's single-user desktop store. `data` holds the
-- full Spotify entity JSON as returned by the Web API; cached_at / accessed_at
-- drive freshness checks and LRU eviction. The frontend queries these tables
-- (via Go bindings) instead of orchestrating Spotify fetches on the render
-- thread — see docs/research/webkit-hyprland-performance.md (aria.fm-kjs).

CREATE TABLE IF NOT EXISTS artists (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL DEFAULT '',
  data        TEXT NOT NULL,
  cached_at   INTEGER NOT NULL,
  accessed_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_artists_accessed ON artists(accessed_at);

CREATE TABLE IF NOT EXISTS albums (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL DEFAULT '',
  data        TEXT NOT NULL,
  cached_at   INTEGER NOT NULL,
  accessed_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_albums_accessed ON albums(accessed_at);

CREATE TABLE IF NOT EXISTS tracks (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL DEFAULT '',
  album_id    TEXT,
  data        TEXT NOT NULL,
  cached_at   INTEGER NOT NULL,
  accessed_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tracks_accessed ON tracks(accessed_at);

CREATE TABLE IF NOT EXISTS playlists (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL DEFAULT '',
  data        TEXT NOT NULL,
  cached_at   INTEGER NOT NULL,
  accessed_at INTEGER NOT NULL
);

-- Saved-tracks library, ordered. track_id mirrors a row in `tracks`; sort_index
-- preserves the library's display order so the frontend can page it with a
-- plain ORDER BY instead of re-fetching + de-duping pages in JS.
CREATE TABLE IF NOT EXISTS saved_tracks (
  track_id   TEXT PRIMARY KEY,
  added_at   INTEGER NOT NULL,
  sort_index INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_saved_sort ON saved_tracks(sort_index);
