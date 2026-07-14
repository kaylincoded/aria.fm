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
	"artist_related": true, "artist_top_tracks": true, "artist_albums": true,
}

func validKind(kind string) error {
	if !entityTables[kind] {
		return fmt.Errorf("store: unknown entity kind %q", kind)
	}
	return nil
}

// Entity is one cached row: the JSON blob plus the unix timestamp it was
// written, so callers can apply per-kind freshness policy (the store itself
// has no TTL — serving stale data instantly and revalidating in the
// background is the caller's job).
type Entity struct {
	Data     string
	CachedAt int64
}

// GetEntity returns the cached JSON blob for an entity and when it was
// cached, bumping accessed_at. ok is false on a cache miss.
func (s *Store) GetEntity(kind, id string) (data string, cachedAt int64, ok bool, err error) {
	if err = validKind(kind); err != nil {
		return "", 0, false, err
	}
	err = s.db.QueryRow("SELECT data, cached_at FROM "+kind+" WHERE id = ?", id).
		Scan(&data, &cachedAt)
	switch err {
	case nil:
		_, _ = s.db.Exec("UPDATE "+kind+" SET accessed_at = unixepoch() WHERE id = ?", id)
		return data, cachedAt, true, nil
	case sql.ErrNoRows:
		return "", 0, false, nil
	default:
		return "", 0, false, err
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

// GetEntities returns cached rows for the given ids (missing ids are
// absent from the map) and bumps accessed_at for the hits. Lets the caller
// fetch only the misses from the network and revalidate the stale hits.
func (s *Store) GetEntities(kind string, ids []string) (map[string]Entity, error) {
	if err := validKind(kind); err != nil {
		return nil, err
	}
	out := make(map[string]Entity, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := s.db.Query(
		"SELECT id, data, cached_at FROM "+kind+" WHERE id IN ("+placeholders+")", args...,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := make([]string, 0, len(ids))
	for rows.Next() {
		var id, data string
		var cachedAt int64
		if err := rows.Scan(&id, &data, &cachedAt); err != nil {
			return nil, err
		}
		out[id] = Entity{Data: data, CachedAt: cachedAt}
		hits = append(hits, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range hits {
		_, _ = s.db.Exec("UPDATE "+kind+" SET accessed_at = unixepoch() WHERE id = ?", id)
	}
	return out, nil
}
