package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"aria.fm/internal/history"
	"aria.fm/pkg/types"
)

// aria.fm-wl67.5.

const oneStream = `[{"ts":"2020-01-02T10:03:00Z","ms_played":60000,"master_metadata_track_name":"A",` +
	`"master_metadata_album_artist_name":"Ay","master_metadata_album_album_name":"Al","spotify_track_uri":"test:track:a"}]`

func importFile(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func recordedEvents(r *historyRig) int { return r.em.countOf(PlayRecorded{}.EventName()) }

func TestImportHistoryTakesEitherExport(t *testing.T) {
	r := newHistoryRig(t)
	theirs := importFile(t, "x.json", oneStream)
	if res, err := r.a.ImportHistory([]string{theirs}); err != nil || res.Added != 1 {
		t.Fatalf("the provider's export: %+v, %v", res, err)
	}
	if n := recordedEvents(r); n != 1 {
		t.Errorf("an import that added plays was announced %d times", n)
	}
	if res, err := r.a.ImportHistory([]string{theirs}); err != nil || res.Read != 1 || res.Added != 0 {
		t.Errorf("again: %+v, %v", res, err)
	}
	if n := recordedEvents(r); n != 1 {
		t.Errorf("an import that added nothing was announced")
	}
	ours := filepath.Join(t.TempDir(), "h.jsonl")
	if _, err := r.a.ExportHistory(ours); err != nil {
		t.Fatal(err)
	}
	other := newHistoryRig(t)
	if res, err := other.a.ImportHistory([]string{ours}); err != nil || res.Read != 1 || res.Added != 1 {
		t.Errorf("aria.fm's own export: %+v, %v", res, err)
	}
	if im, err := other.a.HistoryImported(); err != nil || im.Plays != 1 {
		t.Errorf("imported: %+v, %v", im, err)
	}
	if _, err := r.a.ImportHistory([]string{importFile(t, "n.json", "[]")}); !errors.Is(err, history.ErrNoStreams) {
		t.Errorf("a file with nothing in it: %v", err)
	}
	r.a.closeHistory()
	if _, err := r.a.ImportHistory([]string{theirs}); !errors.Is(err, ErrNoHistory) {
		t.Errorf("no play log: %v", err)
	}
}

func TestImportedPlaysAreLookedUp(t *testing.T) {
	r := newHistoryRig(t)
	if _, err := r.a.ImportHistory([]string{importFile(t, "x.json", oneStream)}); err != nil {
		t.Fatal(err)
	}
	// Refused, it rests, and nothing is noted as unanswered.
	r.api.fails("GetTracks", errors.New("429"))
	if n, err := r.a.learnDetails(); err == nil || n != 0 {
		t.Fatalf("a refusal: %d, %v", n, err)
	}
	delete(r.api.err, "GetTracks")
	r.now = r.now.Add(detailsRest - time.Second)
	if n, err := r.a.learnDetails(); err != nil || n != 0 || r.api.count("GetTracks") != 1 {
		t.Errorf("while resting: %d, %v, %d requests", n, err, r.api.count("GetTracks"))
	}
	r.now = r.now.Add(2 * time.Second)
	// The answer comes under the id the track has where the account is.
	r.api.returns("GetTracks", []types.Track{{
		ID: "elsewhere", DurationMs: 200_000, Album: types.Album{URI: "album:1", Name: "Al"},
		Artists: []types.Artist{{URI: "artist:1", Name: "Ay"}},
	}})
	if n, err := r.a.learnDetails(); err != nil || n != 1 {
		t.Fatalf("rested: %d, %v", n, err)
	}
	h, _ := r.a.playLog()
	plays, err := h.Recent(1, 0)
	if err != nil || plays[0].AlbumRef != "album:1" || plays[0].Artists[0].Ref != "artist:1" || plays[0].TrackRef != "test:track:a" {
		t.Errorf("filled in: %+v, %v", plays, err)
	}
	if n, err := r.a.learnDetails(); err != nil || n != 0 || r.api.count("GetTracks") != 2 {
		t.Errorf("with nothing left: %d, %v, %d requests", n, err, r.api.count("GetTracks"))
	}
}

func TestLookingUpWaitsForASession(t *testing.T) {
	r := newHistoryRig(t)
	if _, err := r.a.ImportHistory([]string{importFile(t, "x.json", oneStream)}); err != nil {
		t.Fatal(err)
	}
	r.a.sessionState = SessionReconnecting
	if n, err := r.a.learnDetails(); err != nil || n != 0 || r.api.count("GetTracks") != 0 {
		t.Errorf("reconnecting: %d, %v, %d requests", n, err, r.api.count("GetTracks"))
	}
}
