package store

import "testing"

func TestOpenAppliesMigrations(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	for _, tbl := range []string{
		"artists", "albums", "tracks", "playlists", "saved_tracks", "schema_migrations",
	} {
		var n int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM " + tbl).Scan(&n); err != nil {
			t.Errorf("table %q not created: %v", tbl, err)
		}
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	// Re-running migrate must be a no-op (every migration already recorded).
	if err := s.migrate(); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	var applied int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	// Compare against the embedded migration files so adding a migration
	// doesn't break this test — the property under test is idempotency
	// (each applied exactly once), not a fixed count.
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		t.Fatalf("read embedded migrations: %v", err)
	}
	if applied != len(entries) {
		t.Errorf("expected %d applied migrations, got %d", len(entries), applied)
	}
}
