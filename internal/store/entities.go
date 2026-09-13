package store

import (
	"database/sql"
	"fmt"
	"strings"
)

// entityTables is the allowlist of cache tables. Kind is interpolated into SQL
// (table names can't be bound parameters), so it MUST be validated against this
// set — never pass user input as kind without going through validKind.
var entityTables = map[string]bool{
	"artists": true, "albums": true, "tracks": true, "playlists": true,
	"artist_related": true, "artist_listeners": true,
}

func validKind(kind string) error {
	if !entityTables[kind] {
		return fmt.Errorf("store: unknown entity kind %q", kind)
	}
	return nil
}

// bumpAccessed refreshes accessed_at for ids in one statement. Errors are
// deliberately dropped: this is bookkeeping for an LRU eviction that does not
// exist yet, and a caller must not fail a cache read because a bookkeeping
// write did.
//
// THE COLUMN HAS NO READER. accessed_at and its three indexes were added in
// 001_init.sql "for LRU eviction", and nothing in the tree has ever selected,
// ordered by, or deleted on it. Keeping the bump correct rather than deleting
// it is a deliberate choice: dropping it would leave accessed_at equal to
// cached_at, and an eviction built on it later would silently be FIFO wearing
// the name LRU. That failure would be invisible. Paying one statement per read
// batch is not.
func (s *Store) bumpAccessed(kind string, ids []string) {
	if len(ids) == 0 {
		return
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	_, _ = s.db.Exec(
		"UPDATE "+kind+" SET accessed_at = unixepoch() WHERE id IN ("+placeholders+")",
		args...,
	)
}

// GetEntity returns the cached JSON blob for an entity, bumping accessed_at.
// ok is false on a cache miss.
func (s *Store) GetEntity(kind, id string) (data string, ok bool, err error) {
	if err = validKind(kind); err != nil {
		return "", false, err
	}
	err = s.db.QueryRow("SELECT data FROM "+kind+" WHERE id = ?", id).Scan(&data)
	switch err {
	case nil:
		_, _ = s.db.Exec("UPDATE "+kind+" SET accessed_at = unixepoch() WHERE id = ?", id)
		return data, true, nil
	case sql.ErrNoRows:
		return "", false, nil
	default:
		return "", false, err
	}
}

// PutEntity upserts an entity's JSON blob, refreshing cached_at + accessed_at.
func (s *Store) PutEntity(kind, id, name, data string) error {
	if err := validKind(kind); err != nil {
		return err
	}
	_, err := s.db.Exec(
		"INSERT INTO "+kind+" (id, name, data, cached_at, accessed_at) "+
			"VALUES (?, ?, ?, unixepoch(), unixepoch()) "+
			"ON CONFLICT(id) DO UPDATE SET name=excluded.name, data=excluded.data, "+
			"cached_at=excluded.cached_at, accessed_at=excluded.accessed_at",
		id, name, data,
	)
	return err
}

// GetEntities returns cached JSON blobs for the given ids (missing ids are
// absent from the map) and bumps accessed_at for the hits. Lets the caller
// fetch only the misses from the network.
func (s *Store) GetEntities(kind string, ids []string) (map[string]string, error) {
	if err := validKind(kind); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.db.Query(
		"SELECT id, data FROM "+kind+" WHERE id IN ("+placeholders+")", args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := make([]string, 0, len(ids))
	for rows.Next() {
		var id, data string
		if err := rows.Scan(&id, &data); err != nil {
			return nil, err
		}
		out[id] = data
		hits = append(hits, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// One statement for the whole batch, not one per hit. The previous
	// shape issued a serial UPDATE per row on a connection capped to a
	// single writer with a WAL fsync per commit, so a warm batch of 50 —
	// an ordinary album grid — paid 50 write round-trips before the read
	// could return. Measured at 431us for 50 hits against 29.5us for the
	// same query with 50 misses: the bumping was 93% of the call
	// (aria.fm-o6l).
	//
	// Best-effort, as before: accessed_at has no reader anywhere in the
	// tree, so failing to bump it cannot affect a result. See the note on
	// bumpAccessed.
	s.bumpAccessed(kind, hits)
	return out, nil
}

// Clear removes every cached entity, leaving the schema in place. Used by
// the Preferences "Clear cache" action (aria.fm-5eld), which previously
// removed the audio directory and left this database untouched while calling
// itself a cache clear.
//
// VACUUM is deliberate. Without it SQLite keeps the freed pages and the file
// on disk does not shrink, so the user would press Clear, see the number
// barely move, and be right to distrust it.
func (s *Store) Clear() error {
	for kind := range entityTables {
		if _, err := s.db.Exec("DELETE FROM " + kind); err != nil {
			return fmt.Errorf("store: clear %s: %w", kind, err)
		}
	}
	if _, err := s.db.Exec("VACUUM"); err != nil {
		return fmt.Errorf("store: vacuum: %w", err)
	}
	// VACUUM alone does not shrink the file here. The database runs in WAL
	// mode (see Open), so the rebuilt pages land in the write-ahead log and
	// metadata.db keeps its old size until a checkpoint folds them back.
	// Without this the file was byte-for-byte unchanged after clearing 400
	// rows — found by the test asserting the size, which is the only reason
	// it was found at all.
	if _, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return fmt.Errorf("store: checkpoint after vacuum: %w", err)
	}
	return nil
}
