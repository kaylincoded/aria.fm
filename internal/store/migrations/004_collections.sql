-- Whole-library collection snapshots (aria.fm-60vq). One row per
-- (user, collection): the Library tabs' full lists and the Liked Songs
-- head page, persisted so a relaunch paints the library from disk instead
-- of re-running the whole Spotify fan-out. `key` is "<spotify user id>/<kind>"
-- — user-scoped so a re-login as a different account can never read the
-- previous account's library. Rows are wiped on sign-out.
CREATE TABLE IF NOT EXISTS collections (
  key        TEXT PRIMARY KEY,
  data       TEXT NOT NULL,
  cached_at  INTEGER NOT NULL
);
