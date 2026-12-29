-- How far the listener got in each episode played here (aria.fm-4ppe). One
-- row per episode id; data is app.episodePlace as JSON.
CREATE TABLE IF NOT EXISTS episode_progress (
  id          TEXT PRIMARY KEY,
  name        TEXT NOT NULL DEFAULT '',
  data        TEXT NOT NULL,
  cached_at   INTEGER NOT NULL,
  accessed_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_episode_progress_accessed ON episode_progress(accessed_at);
