package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aria.fm/internal/history"
	"aria.fm/internal/settings"
)

// aria.fm-wl67.10.

// threePlays puts three plays in the rig's log, one too short to count.
func threePlays(t *testing.T, r *historyRig) {
	t.Helper()
	h, err := r.a.playLog()
	if err != nil {
		t.Fatal(err)
	}
	for i, ms := range []int64{200_000, 40_000, 5_000} {
		if _, err := h.Record(history.Play{
			Source: history.SourceApp, Provider: "test", PlayedAtMs: r.now.UnixMilli() + int64(i)*300_000, MsPlayed: ms,
			TrackRef: "track:a", TrackName: "A, the \"first\"", Artists: []history.Artist{{Ref: "artist:a", Name: "Ay"}},
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestKeepingHistoryIsTheListenersToTurnOff(t *testing.T) {
	r := newHistoryRig(t)
	st, err := settings.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.a.settings = st
	if !r.a.HistoryEnabled() {
		t.Fatal("a connected log does not record to begin with")
	}
	if err := r.a.SetKeepHistory(false); err != nil {
		t.Fatal(err)
	}
	if r.a.HistoryEnabled() || !r.a.GetSettings().History.Off {
		t.Errorf("turned off, recording is %v and the setting %+v", r.a.HistoryEnabled(), r.a.GetSettings().History)
	}
	// What is there stays, and is still read.
	threePlays(t, r)
	if n, err := r.a.HistoryCount(); err != nil || n != 3 {
		t.Errorf("with recording off the log holds %d, %v; want its 3", n, err)
	}
	if err := r.a.SetKeepHistory(true); err != nil {
		t.Fatal(err)
	}
	if !r.a.HistoryEnabled() || r.a.GetSettings().History.Off {
		t.Errorf("turned on again, recording is %v and the setting %+v", r.a.HistoryEnabled(), r.a.GetSettings().History)
	}
}

func TestExportHistoryWritesEveryPlay(t *testing.T) {
	r := newHistoryRig(t)
	threePlays(t, r)
	dir := t.TempDir()
	// A spreadsheet's file by its name: a header and a row a play, the
	// short one too.
	csv := filepath.Join(dir, "history.CSV")
	n, err := r.a.ExportHistory(csv)
	if err != nil || n != 3 {
		t.Fatalf("csv: %d, %v; want 3", n, err)
	}
	data, err := os.ReadFile(csv)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 4 || !strings.HasPrefix(lines[0], "played_at,ms_played,track,artists") || !strings.Contains(lines[1], `"A, the ""first"""`) {
		t.Errorf("csv reads %q", lines)
	}
	// Any other name is JSON Lines, which a log reads back whole.
	jsonl := filepath.Join(dir, "history.jsonl")
	if n, err := r.a.ExportHistory(jsonl); err != nil || n != 3 {
		t.Fatalf("json lines: %d, %v; want 3", n, err)
	}
	f, err := os.Open(jsonl)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	other, err := history.Open(filepath.Join(dir, "other.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()
	if read, added, err := other.Import(f); err != nil || read != 3 || added != 3 {
		t.Errorf("read back: %d read, %d added, %v; want 3 and 3", read, added, err)
	}
}

func TestAnExportThatFailsLeavesNoFile(t *testing.T) {
	r := newHistoryRig(t)
	threePlays(t, r)
	// Nowhere to write it.
	if n, err := r.a.ExportHistory(filepath.Join(t.TempDir(), "missing", "history.csv")); err == nil || n != 0 {
		t.Errorf("into a folder that is not there: %d, %v", n, err)
	}
	// The log goes away under the export: what was begun is removed.
	path := filepath.Join(t.TempDir(), "history.csv")
	h, _ := r.a.playLog()
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if n, err := r.a.ExportHistory(path); err == nil || n != 0 {
		t.Errorf("from a closed log: %d, %v", n, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the failed export left its file: %v", err)
	}
}

func TestDeleteHistoryRemovesEveryPlay(t *testing.T) {
	r := newHistoryRig(t)
	threePlays(t, r)
	if err := r.a.DeleteHistory(); err != nil {
		t.Fatal(err)
	}
	if n, err := r.a.HistoryCount(); err != nil || n != 0 {
		t.Errorf("after the delete the log holds %d, %v", n, err)
	}
	// It goes on recording: the delete is of what was, not of the log.
	if !r.a.HistoryEnabled() {
		t.Errorf("the delete turned recording off")
	}
}

// aria.fm-wl67.24. A range is counted and deleted over the same bounds,
// its end not included, and the rest stays.
func TestDeleteHistoryBetweenTakesOnlyItsRange(t *testing.T) {
	r := newHistoryRig(t)
	threePlays(t, r)
	// The plays begin at now, five minutes apart: the first two.
	from, to := r.now.UnixMilli(), r.now.UnixMilli()+600_000
	if n, err := r.a.HistoryCountBetween(from, to); err != nil || n != 2 {
		t.Fatalf("counted %d, %v; want 2", n, err)
	}
	if n, err := r.a.HistoryCountBetween(to+1, to+2); err != nil || n != 0 {
		t.Errorf("an empty range counts %d, %v", n, err)
	}
	if n, err := r.a.DeleteHistoryBetween(from, to); err != nil || n != 2 {
		t.Fatalf("deleted %d, %v; want the 2 counted", n, err)
	}
	if n, err := r.a.HistoryCount(); err != nil || n != 1 {
		t.Errorf("after the delete the log holds %d, %v; want the third play", n, err)
	}
	if n, err := r.a.HistoryCountBetween(to, to+1); err != nil || n != 1 {
		t.Errorf("the play at the range's end went with it: %d, %v", n, err)
	}
	if !r.a.HistoryEnabled() {
		t.Errorf("the delete turned recording off")
	}
}

func TestManagingHistoryWithoutAPlayLog(t *testing.T) {
	a, _, _, _ := lifecycleApp(t)
	if n, err := a.HistoryCount(); !errors.Is(err, ErrNoHistory) || n != 0 {
		t.Errorf("count: %d, %v", n, err)
	}
	path := filepath.Join(t.TempDir(), "history.csv")
	if n, err := a.ExportHistory(path); !errors.Is(err, ErrNoHistory) || n != 0 {
		t.Errorf("export: %d, %v", n, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an export with no log made a file: %v", err)
	}
	if err := a.DeleteHistory(); !errors.Is(err, ErrNoHistory) {
		t.Errorf("delete: %v", err)
	}
	if n, err := a.HistoryCountBetween(0, 1); !errors.Is(err, ErrNoHistory) || n != 0 {
		t.Errorf("count between: %d, %v", n, err)
	}
	if n, err := a.DeleteHistoryBetween(0, 1); !errors.Is(err, ErrNoHistory) || n != 0 {
		t.Errorf("delete between: %d, %v", n, err)
	}
}
