package store

import "database/sql"

// GetCollection returns a persisted library-collection snapshot (see
// migrations/004_collections.sql). ok is false on a miss.
func (s *Store) GetCollection(key string) (data string, cachedAt int64, ok bool, err error) {
	err = s.db.QueryRow(
		"SELECT data, cached_at FROM collections WHERE key = ?", key,
	).Scan(&data, &cachedAt)
	switch err {
	case nil:
		return data, cachedAt, true, nil
	case sql.ErrNoRows:
		return "", 0, false, nil
	default:
		return "", 0, false, err
	}
}

// PutCollection upserts a collection snapshot, refreshing cached_at.
func (s *Store) PutCollection(key, data string) error {
	_, err := s.db.Exec(
		"INSERT INTO collections (key, data, cached_at) VALUES (?, ?, unixepoch()) "+
			"ON CONFLICT(key) DO UPDATE SET data=excluded.data, cached_at=excluded.cached_at",
		key, data,
	)
	return err
}

// DeleteAllCollections wipes every snapshot — the sign-out path. Rows are
// user-keyed so this is belt-and-braces, but a signed-out machine should
// not keep a library on disk at all.
func (s *Store) DeleteAllCollections() error {
	_, err := s.db.Exec("DELETE FROM collections")
	return err
}
