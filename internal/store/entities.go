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
	"artist_related": true, "artist_listeners": true, "artist_about": true,
}

// keptTables are the listener's own, kept beside the cache in the same form.
// Clear leaves them: nothing could fetch them again (aria.fm-4ppe).
var keptTables = map[string]bool{"episode_progress": true}

func validKind(kind string) error {
	if !entityTables[kind] && !keptTables[kind] {
		return fmt.Errorf("store: unknown entity kind %q", kind)
	}
	return nil
}

// bumpAccessed refreshes accessed_at for ids in one statement. Errors are
// deliberately dropped: a cache read must not fail on bookkeeping.
//
// accessed_at has no reader yet; it exists for a future LRU eviction. Without
// the bump it would equal cached_at and that eviction would silently be FIFO.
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

// RecentEntities returns the JSON of the kind's entities, the last written
// first, limit of them at most.
func (s *Store) RecentEntities(kind string, limit int) ([]string, error) {
	if err := validKind(kind); err != nil {
		return nil, err
	}
	rows, err := s.db.Query("SELECT data FROM "+kind+" ORDER BY cached_at DESC, rowid DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		out = append(out, data)
	}
	return out, rows.Err()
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
	defer func() { _ = rows.Close() }()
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
	// One statement for the whole batch: per-row UPDATEs on the single
	// writer dominated the call (aria.fm-o6l).
	s.bumpAccessed(kind, hits)
	return out, nil
}

// Clear removes every cached entity, leaving the schema in place. Used by
// the Preferences "Clear cache" action (aria.fm-5eld). VACUUM makes the file
// on disk actually shrink.
func (s *Store) Clear() error {
	for kind := range entityTables {
		if _, err := s.db.Exec("DELETE FROM " + kind); err != nil {
			return fmt.Errorf("store: clear %s: %w", kind, err)
		}
	}
	if _, err := s.db.Exec("VACUUM"); err != nil {
		return fmt.Errorf("store: vacuum: %w", err)
	}
	// In WAL mode (see Open) the rebuilt pages land in the write-ahead log,
	// so the file keeps its old size until a checkpoint folds them back.
	if _, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return fmt.Errorf("store: checkpoint after vacuum: %w", err)
	}
	return nil
}
