package store

import "testing"

func TestPlayLogRoundtrip(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	// plays table must exist (migration 004).
	if _, err := s.db.Exec(`SELECT 1 FROM plays LIMIT 0`); err != nil {
		t.Fatalf("plays table missing: %v", err)
	}

	short := Play{PlayedAt: 100, MsPlayed: 5_000, TrackURI: "spotify:track:short",
		TrackName: "Short", ArtistName: "A", AlbumName: "Al", DurationMs: 200_000,
		ReasonStart: "playbtn", ReasonEnd: "fwdbtn", Skipped: true}
	full := Play{PlayedAt: 200, MsPlayed: 200_000, TrackURI: "spotify:track:full",
		TrackName: "Full", ArtistName: "A", AlbumName: "Al", DurationMs: 200_000,
		ReasonStart: "trackdone", ReasonEnd: "trackdone", Shuffle: true}
	for _, p := range []Play{short, full} {
		if _, err := s.RecordPlay(p); err != nil {
			t.Fatalf("RecordPlay: %v", err)
		}
	}

	if n, _ := s.PlayCount(); n != 2 {
		t.Errorf("PlayCount = %d, want 2", n)
	}

	// UnexportedPlays with a 30s floor drops the 5s play, keeps the full one.
	un, err := s.UnexportedPlays(30_000, 100)
	if err != nil {
		t.Fatalf("UnexportedPlays: %v", err)
	}
	if len(un) != 1 || un[0].TrackURI != "spotify:track:full" {
		t.Fatalf("UnexportedPlays over 30s = %+v, want just the full play", un)
	}
	if !un[0].Shuffle {
		t.Error("shuffle bool did not round-trip")
	}

	// Mark it exported; it drops out of the queue.
	if err := s.MarkPlaysExported([]int64{un[0].ID}); err != nil {
		t.Fatalf("MarkPlaysExported: %v", err)
	}
	un2, _ := s.UnexportedPlays(30_000, 100)
	if len(un2) != 0 {
		t.Errorf("exported play still queued: %+v", un2)
	}

	// RecentPlays returns newest first.
	recent, _ := s.RecentPlays(10)
	if len(recent) != 2 || recent[0].PlayedAt != 200 {
		t.Errorf("RecentPlays order wrong: %+v", recent)
	}
}
