-- Monthly-listener cache (aria.fm-2ew3). One row per artist id; data is
-- the JSON int64 from the pathfinder overview. Served stale-while-
-- revalidate: a warm row paints the header line instantly and the
-- overview flight refreshes it in the background for the next visit.
CREATE TABLE IF NOT EXISTS artist_listeners (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL DEFAULT '',
  data        TEXT NOT NULL,
  cached_at   INTEGER NOT NULL,
  accessed_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_artist_listeners_accessed ON artist_listeners(accessed_at);
