-- Related-artists cache ("Fans also like", aria.fm-o94.1). One row per
-- artist id; data is the JSON []Artist returned by the pathfinder overview.
CREATE TABLE IF NOT EXISTS artist_related (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL DEFAULT '',
  data        TEXT NOT NULL,
  cached_at   INTEGER NOT NULL,
  accessed_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_artist_related_accessed ON artist_related(accessed_at);
