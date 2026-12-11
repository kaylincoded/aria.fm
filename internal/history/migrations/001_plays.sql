-- Listening history (aria.fm-wl67.2). One row per finished stream.
--
-- aria.fm keeps its own record because what it plays is not counted by the
-- provider's own history, and because the record belongs to the listener:
-- it lives in this file, on their machine, and nothing here leaves it.
--
-- This is its own database, not a table in the metadata cache. That file
-- sits under the cache root, where "Clear cache" and a wiped cache
-- directory are both expected to be harmless; a listening history is not a
-- cache.
--
-- Rows come from three sources:
--   app     aria.fm observed the stream itself (exact ms_played, reasons)
--   recent  the provider's recently-played feed (plays made elsewhere)
--   import  the provider's exported streaming history
--
-- played_at_ms is the START of the stream, unix milliseconds, UTC. Every
-- source is converted to that on the way in. Time zones are applied when
-- reading, never when writing.
--
-- shuffle and skipped are NULL when the source does not say.
CREATE TABLE IF NOT EXISTS plays (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  uuid         TEXT    NOT NULL UNIQUE,     -- stable across a later merge between machines
  source       TEXT    NOT NULL,            -- 'app' | 'recent' | 'import'
  provider     TEXT    NOT NULL,            -- provider id that issued the refs below
  played_at_ms INTEGER NOT NULL,
  ms_played    INTEGER NOT NULL,
  track_ref    TEXT    NOT NULL,
  track_name   TEXT    NOT NULL DEFAULT '',
  album_ref    TEXT    NOT NULL DEFAULT '',
  album_name   TEXT    NOT NULL DEFAULT '',
  duration_ms  INTEGER NOT NULL DEFAULT 0,
  isrc         TEXT    NOT NULL DEFAULT '', -- the recording, whichever provider played it
  context_ref  TEXT    NOT NULL DEFAULT '', -- what it was played from
  context_kind TEXT    NOT NULL DEFAULT '', -- album | playlist | artist | collection | ...
  reason_start TEXT    NOT NULL DEFAULT '',
  reason_end   TEXT    NOT NULL DEFAULT '',
  shuffle      INTEGER,
  skipped      INTEGER,
  synced_at    INTEGER,                     -- NULL until sent to a service the listener opted into
  created_at   INTEGER NOT NULL
);

-- The same track cannot start twice in the same millisecond: a second
-- insert is the same play arriving again (a re-run import, a feed re-read).
CREATE UNIQUE INDEX IF NOT EXISTS idx_plays_exact ON plays(provider, track_ref, played_at_ms);
CREATE INDEX IF NOT EXISTS idx_plays_played_at ON plays(played_at_ms);
CREATE INDEX IF NOT EXISTS idx_plays_track ON plays(track_ref, played_at_ms);
CREATE INDEX IF NOT EXISTS idx_plays_album ON plays(album_ref, played_at_ms);

-- Every credited artist of a play, in credit order. Grouping top artists by
-- a joined name string breaks on name collisions and drops every feature
-- credit. artist_ref is '' for rows whose source only gave a name.
CREATE TABLE IF NOT EXISTS play_artists (
  play_id     INTEGER NOT NULL REFERENCES plays(id) ON DELETE CASCADE,
  position    INTEGER NOT NULL,
  artist_ref  TEXT    NOT NULL DEFAULT '',
  artist_name TEXT    NOT NULL DEFAULT '',
  PRIMARY KEY (play_id, position)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_play_artists_ref ON play_artists(artist_ref, play_id);
