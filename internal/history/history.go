// Package history is the listener's own record of what they played: one row
// per finished stream, in a SQLite file that belongs to them
// (aria.fm-wl67.2).
//
// It is a separate database from the metadata cache (internal/store) on
// purpose. That one lives under the cache root and may be cleared or deleted
// at any time; this one holds data that cannot be fetched again.
package history

import (
	"aria.fm/internal/profile"
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Store wraps the history database. One writer at a time (SQLite). Construct
// with Open and Close on shutdown.
type Store struct {
	db *sql.DB
}

// DefaultPath is where the history lives when nothing overrides it: the
// user's data directory, never the cache directory.
func DefaultPath() (string, error) {
	dir, err := dataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, profile.ID(), "history.db"), nil
}

// dataDir is $XDG_DATA_HOME (or ~/.local/share) where that convention
// exists, and the OS config directory elsewhere, which on macOS and Windows
// is also where applications keep their data.
func dataDir() (string, error) {
	switch runtime.GOOS {
	case "darwin", "windows":
		return os.UserConfigDir()
	}
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("history: no home directory: %w", err)
	}
	return filepath.Join(home, ".local", "share"), nil
}

// Open opens the database at path, creating it and its directory if needed,
// and applies pending migrations. Pass ":memory:" for tests.
//
// A new file is created readable by its owner only; SQLite gives its journal
// files the same mode.
func Open(path string) (*Store, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("history: create directory: %w", err)
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, fmt.Errorf("history: create %q: %w", path, err)
		}
		if err := f.Close(); err != nil {
			return nil, fmt.Errorf("history: create %q: %w", path, err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("history: open %q: %w", path, err)
	}
	// One connection: SQLite is single-writer, and a ":memory:" database
	// exists per connection.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.Exec(
		"PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000; PRAGMA foreign_keys=ON;",
	); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("history: pragmas: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close releases the connection.
func (s *Store) Close() error { return s.db.Close() }

// migrate applies every embedded migration not yet recorded, each in its own
// transaction, in lexical order.
func (s *Store) migrate() error {
	if _, err := s.db.Exec(
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at INTEGER NOT NULL
		)`,
	); err != nil {
		return fmt.Errorf("history: migrations table: %w", err)
	}
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("history: read migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var applied int
		if err := s.db.QueryRow(
			`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, name,
		).Scan(&applied); err != nil {
			return fmt.Errorf("history: check migration %s: %w", name, err)
		}
		if applied > 0 {
			continue
		}
		body, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("history: read migration %s: %w", name, err)
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(body)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("history: apply migration %s: %w", name, err)
		}
		if _, err := tx.Exec(
			`INSERT INTO schema_migrations (version, applied_at) VALUES (?, unixepoch())`, name,
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("history: record migration %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("history: commit migration %s: %w", name, err)
		}
	}
	return nil
}
