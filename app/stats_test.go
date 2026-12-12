package app

import (
	"errors"
	"testing"

	"aria.fm/internal/history"
	"aria.fm/internal/settings"
)

// aria.fm-wl67.4.

func TestStatsOverviewReadsThePlayLog(t *testing.T) {
	r := newHistoryRig(t)
	h, err := r.a.playLog()
	if err != nil {
		t.Fatal(err)
	}
	at := r.now.UnixMilli()
	for i, ms := range []int64{200_000, 40_000, 5_000} { // the last is too short to count
		if _, err := h.Record(history.Play{
			Source: history.SourceApp, Provider: "test", PlayedAtMs: at + int64(i)*300_000, MsPlayed: ms,
			TrackRef: "track:a", TrackName: "A",
		}); err != nil {
			t.Fatal(err)
		}
	}
	o, err := r.a.StatsOverview(history.OverviewQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if o.Totals.Count != 2 || o.Totals.Ms != 240_000 || o.Held != 3 || len(o.Tracks) != 1 {
		t.Errorf("overview %+v, want 2 counted plays of 240 s, 3 held, one track", o)
	}
}

// Recording switched off stops new rows, not reading the ones already there.
func TestStatsOverviewStillReadsWithRecordingOff(t *testing.T) {
	r := newHistoryRig(t)
	h, _ := r.a.playLog()
	if _, err := h.Record(history.Play{
		Source: history.SourceApp, Provider: "test", PlayedAtMs: r.now.UnixMilli(), MsPlayed: 60_000,
		TrackRef: "track:a", TrackName: "A",
	}); err != nil {
		t.Fatal(err)
	}
	st, err := settings.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.a.settings = st
	if err := st.Update(func(s *settings.Settings) { s.History.Off = true }); err != nil {
		t.Fatal(err)
	}
	if r.a.HistoryEnabled() {
		t.Fatal("recording is still on")
	}
	if o, err := r.a.StatsOverview(history.OverviewQuery{}); err != nil || o.Totals.Count != 1 {
		t.Errorf("overview %+v err=%v, want the one play", o, err)
	}
}

func TestStatsOverviewWithoutAPlayLog(t *testing.T) {
	a, _, _, _ := lifecycleApp(t)
	if o, err := a.StatsOverview(history.OverviewQuery{}); !errors.Is(err, ErrNoHistory) || o != nil {
		t.Errorf("%+v, %v; want ErrNoHistory", o, err)
	}
}
