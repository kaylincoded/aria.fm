-- Tracks whose album and artists have been asked for (aria.fm-wl67.5).
--
-- An imported play says which track it was, and only names its album and one
-- artist. The refs are asked of the provider afterwards, a batch at a time.
-- A track it has no answer for is noted here, so that it is not asked about
-- again on every pass. Deleting plays removes the notes of tracks that
-- leave with them.
CREATE TABLE IF NOT EXISTS track_details_asked (
  provider  TEXT    NOT NULL,
  track_ref TEXT    NOT NULL,
  asked_at  INTEGER NOT NULL,
  PRIMARY KEY (provider, track_ref)
) WITHOUT ROWID;

-- The plays still without an album ref: few or none, once an import has
-- been looked up.
CREATE INDEX IF NOT EXISTS idx_plays_undetailed ON plays(provider, track_ref) WHERE album_ref = '';
