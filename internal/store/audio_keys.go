package store

import "fmt"

// SealedKey is one row of audio_keys: an audio file's id and its key, sealed
// by internal/audiokeys. The store never sees a plain key (aria.fm-dpa4.9).
type SealedKey struct {
	File   []byte
	Sealed []byte
}

// AudioKeys returns every sealed key.
func (s *Store) AudioKeys() ([]SealedKey, error) {
	rows, err := s.db.Query("SELECT file, sealed FROM audio_keys")
	if err != nil {
		return nil, fmt.Errorf("store: audio keys: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var keys []SealedKey
	for rows.Next() {
		var k SealedKey
		if err := rows.Scan(&k.File, &k.Sealed); err != nil {
			return nil, fmt.Errorf("store: audio key row: %w", err)
		}
		keys = append(keys, k)
	}
	return keys, rows.Err()
}

// PutAudioKey keeps the sealed key of file, replacing any earlier one.
func (s *Store) PutAudioKey(file, sealed []byte) error {
	_, err := s.db.Exec(
		"INSERT INTO audio_keys (file, sealed, kept_at) VALUES (?, ?, unixepoch()) "+
			"ON CONFLICT(file) DO UPDATE SET sealed=excluded.sealed, kept_at=excluded.kept_at",
		file, sealed,
	)
	return err
}

// DeleteAudioKey drops the key of file, if there is one.
func (s *Store) DeleteAudioKey(file []byte) error {
	_, err := s.db.Exec("DELETE FROM audio_keys WHERE file = ?", file)
	return err
}

// ClearAudioKeys drops every key.
func (s *Store) ClearAudioKeys() error {
	_, err := s.db.Exec("DELETE FROM audio_keys")
	return err
}
