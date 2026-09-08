-- Local listening history (bead aria.fm-wl67). One row per finished stream,
-- accumulated from librespot playback state. This is aria's own record of
-- what you listened to: it powers the local stats view, and it is the data
-- an aria.fm-hosted stats service would later sync from.
--
-- Why aria keeps its own: aria plays through librespot as a Connect device,
-- and those plays never reach Spotify's play history. gabo and
-- hm://event-service both accept a play report and then record nothing, and
-- the native path wants web-SDK stream ids librespot does not have. Rather
-- than keep chasing an undocumented endpoint, aria records its own plays and
-- treats Spotify as one source among several.
--
-- Field names mirror the Spotify "endsong" streaming-history schema —
-- played_at→ts, ms_played, track_uri→spotify_track_uri,
-- track_name→master_metadata_track_name, artist_name→…album_artist_name,
-- album_name→…album_album_name, reason_start/reason_end, shuffle, skipped.
-- That mapping is deliberate and worth keeping: it makes importing a
-- Spotify GDPR history export a near-direct translation, and makes exporting
-- aria's own history in a format other tools already read nearly free.
--
-- exported_at is the high-water mark for incremental outbound sync (NULL
-- until a row has been sent), so a re-push never double-counts.
--
-- NOTE: this schema groups by name, not by id, which is enough to record a
-- play and not enough to aggregate one. Migration 005 (bead aria.fm-wl67.2)
-- adds artist_uri/album_uri, the full artist list, context, source and a
-- stable uuid. Do not build aggregations against artist_name.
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
  exported_at  INTEGER,                    -- NULL until synced outbound
  created_at   INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_plays_played_at ON plays(played_at);
CREATE INDEX IF NOT EXISTS idx_plays_unexported ON plays(id) WHERE exported_at IS NULL;
