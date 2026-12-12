-- Genres of the artists in the history (aria.fm-wl67.23).
--
-- A play has no genre of its own: it takes the genres of the artists
-- credited on it, which the provider gives on its artist objects. They are
-- kept here, beside the plays, because they are read with every genre
-- query and because they say what was played: deleting plays removes the
-- genres of the artists that leave with them.
--
-- position keeps the provider's order, most fitting first.
CREATE TABLE IF NOT EXISTS artist_genres (
  artist_ref TEXT    NOT NULL,
  position   INTEGER NOT NULL,
  genre      TEXT    NOT NULL,
  PRIMARY KEY (artist_ref, position)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_artist_genres_genre ON artist_genres(genre, artist_ref);

-- When an artist's genres were last asked for, whether or not there were
-- any: an artist with none is not asked for again on every pass.
CREATE TABLE IF NOT EXISTS artist_genres_learned (
  artist_ref TEXT    PRIMARY KEY,
  learned_at INTEGER NOT NULL
) WITHOUT ROWID;
