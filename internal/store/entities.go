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
	for _, id := range hits {
		_, _ = s.db.Exec("UPDATE "+kind+" SET accessed_at = unixepoch() WHERE id = ?", id)
	}
	return out, nil
}
