-- Local play log (bead aria.fm-dakj / play-log task). One row per finished
-- stream, accumulated from librespot playback state. This is aria's own
-- listening history: it powers a future local stats view and the stats.fm
-- export (Spotify "endsong" streaming-history JSON → POST /me/imports/SPOTIFY).
--
-- Why local: aria plays through librespot as a Connect device, and those
-- plays never reach Spotify's Web API recently-played (the only feed
-- stats.fm's live sync reads). gabo + hm://event-service both accept a
-- report but never record it. So aria records plays itself and feeds
-- stats.fm through its supported import path instead.
--
-- Fields map to endsong: played_at→ts, ms_played, track_uri→spotify_track_uri,
-- track_name→master_metadata_track_name, artist_name→…album_artist_name,
-- album_name→…album_album_name, reason_start/reason_end, shuffle, skipped.
-- exported_at is the high-water mark for incremental stats.fm pushes (NULL
-- until a row has been sent), so re-pushing never double-counts.
CREATE TABLE IF NOT EXISTS plays (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  played_at    INTEGER NOT NULL,          -- unix seconds, stream start
  ms_played    INTEGER NOT NULL,          -- ms actually played
  track_uri    TEXT    NOT NULL,          -- spotify:track:<base62>
  track_name   TEXT    NOT NULL DEFAULT '',
  artist_name  TEXT    NOT NULL DEFAULT '',
  album_name   TEXT    NOT NULL DEFAULT '',
  duration_ms  INTEGER NOT NULL DEFAULT 0,
  reason_start TEXT    NOT NULL DEFAULT '',
  reason_end   TEXT    NOT NULL DEFAULT '',
  shuffle      INTEGER NOT NULL DEFAULT 0, -- bool
  skipped      INTEGER NOT NULL DEFAULT 0, -- bool
  exported_at  INTEGER,                    -- NULL until pushed to stats.fm
  created_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_plays_played_at ON plays(played_at);
CREATE INDEX IF NOT EXISTS idx_plays_unexported ON plays(id) WHERE exported_at IS NULL;
