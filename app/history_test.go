package app

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"aria.fm/internal/history"
	"aria.fm/internal/settings"
	"aria.fm/pkg/types"
)

// aria.fm-wl67.13. These drive pollPlayback itself, not the tracker: the
// tracker has its own tests, and what can go missing here is the wiring.

// scriptedPlayback is fakeAPI with a playback state the test changes
// between polls. Its own lock, because a poll starts background work that
// reads the fake while the test writes the next state.
type scriptedPlayback struct {
	*fakeAPI
	mu sync.Mutex
	ps *types.PlaybackState
}

func (s *scriptedPlayback) GetPlaybackState(context.Context) (*types.PlaybackState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ps, nil
}

func (s *scriptedPlayback) set(ps *types.PlaybackState) {
	s.mu.Lock()
	s.ps = ps
	s.mu.Unlock()
}

// historyRig is an App that polls a scripted account on a clock the test
// moves, with a play log at path.
type historyRig struct {
	a    *App
	api  *scriptedPlayback
	now  time.Time
	path string
	// em and player are what the App emits to and plays through, for the
	// tests that watch them (aria.fm-0hrx.14).
	em     *recordingEmitter
	player *fakePlayer
}

func newHistoryRig(t *testing.T) *historyRig {
	t.Helper()
	r := &historyRig{
		api:  &scriptedPlayback{fakeAPI: newFakeAPI()},
		now:  time.UnixMilli(1_700_000_000_000),
		path: filepath.Join(t.TempDir(), "history.db"),
	}
	// lifecycleApp is signed in and has a local player, so playback on
	// another device is told apart from playback here.
	r.a, _, r.em, r.player = lifecycleApp(t)
	r.a.api = r.api
	r.a.nowFn = func() time.Time { return r.now }
	r.a.sessionState = SessionConnected
	r.a.ariaDeviceID = "aria-device"
	h, err := history.Open(r.path)
	if err != nil {
		t.Fatal(err)
	}
	ConnectHistory(r.a, h, "test")
	t.Cleanup(r.a.closeHistory)
	return r
}

// track is a 200 s track with two credited artists.
func historyTrack(id string) *types.Track {
	return &types.Track{
		URI: "track:" + id, Name: "Track " + id, DurationMs: 200_000,
		Artists: []types.Artist{{URI: "artist:1", Name: "One"}, {URI: "artist:2", Name: "Two"}},
		Album:   types.Album{URI: "album:x", Name: "X"},
	}
}

// poll advances the clock by step and polls with tr at progressMs. A nil tr
// is the account reporting nothing playing.
func (r *historyRig) poll(step time.Duration, tr *types.Track, progressMs int) {
	r.now = r.now.Add(step)
	if tr == nil {
		r.api.set(nil)
	} else {
		ps := &types.PlaybackState{
			IsPlaying: true, ShuffleState: true, ProgressMs: progressMs, Item: tr,
			Context: &types.PlaybackContext{Type: "playlist", URI: "playlist:p"},
		}
		ps.Device.ID = "aria-device"
		r.api.set(ps)
	}
	r.a.pollPlayback()
}

// listen polls tr from its start to progress toMs, every 2 s.
func (r *historyRig) listen(tr *types.Track, toMs int) {
	r.poll(2*time.Second, tr, 0)
	for ms := 2000; ms <= toMs; ms += 2000 {
		r.poll(2*time.Second, tr, ms)
	}
}

func (r *historyRig) plays(t *testing.T) []history.Play {
	t.Helper()
	r.a.historyMu.Lock()
	defer r.a.historyMu.Unlock()
	got, err := r.a.history.Recent(50, 0)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPollingThroughTwoTracksRecordsTwoPlays(t *testing.T) {
	r := newHistoryRig(t)
	if !r.a.HistoryEnabled() {
		t.Fatal("HistoryEnabled is false with a play log connected and no settings")
	}
	start := r.now.Add(2 * time.Second).UnixMilli()

	r.listen(historyTrack("a"), 200_000) // to its end
	r.listen(historyTrack("b"), 30_000)  // then half a minute of the next
	r.poll(2*time.Second, nil, 0)        // and the account reports nothing playing

	got := r.plays(t) // newest first
	if len(got) != 2 {
		t.Fatalf("recorded %d plays, want 2: %+v", len(got), got)
	}
	b, a := got[0], got[1]
	if a.TrackRef != "track:a" || a.ReasonEnd != history.ReasonTrackDone || a.Skipped.Bool || a.MsPlayed != 200_000 {
		t.Errorf("first play: ref=%q end=%q skipped=%v ms=%d", a.TrackRef, a.ReasonEnd, a.Skipped.Bool, a.MsPlayed)
	}
	if a.PlayedAtMs != start {
		t.Errorf("first play starts %d ms from the first poll, want 0", a.PlayedAtMs-start)
	}
	if a.Source != history.SourceApp || a.Provider != "test" {
		t.Errorf("source=%q provider=%q", a.Source, a.Provider)
	}
	if len(a.Artists) != 2 || a.Artists[1] != (history.Artist{Ref: "artist:2", Name: "Two"}) {
		t.Errorf("artists = %+v, want both credits with their refs", a.Artists)
	}
	if a.AlbumRef != "album:x" || a.ContextRef != "playlist:p" || a.ContextKind != "playlist" || !a.Shuffle.Bool {
		t.Errorf("album=%q context=%q/%q shuffle=%v", a.AlbumRef, a.ContextRef, a.ContextKind, a.Shuffle.Bool)
	}
	if b.TrackRef != "track:b" || b.ReasonStart != history.ReasonTrackDone || b.ReasonEnd != history.ReasonEndPlay || !b.Skipped.Bool || b.MsPlayed != 30_000 {
		t.Errorf("second play: ref=%q start=%q end=%q skipped=%v ms=%d", b.TrackRef, b.ReasonStart, b.ReasonEnd, b.Skipped.Bool, b.MsPlayed)
	}
}

// Each play written to the history is said, once, so a page showing the
// history can read it again (aria.fm-wl67.26).
func TestEachRecordedPlayIsSaid(t *testing.T) {
	r := newHistoryRig(t)
	said := func() int {
		r.em.mu.Lock()
		defer r.em.mu.Unlock()
		n := 0
		for _, e := range r.em.events {
			if e.name == "history:recorded" {
				n++
			}
		}
		return n
	}
	r.listen(historyTrack("a"), 200_000)
	if n := said(); n != 0 {
		t.Fatalf("%d plays said before any ended", n)
	}
	r.listen(historyTrack("b"), 30_000)
	r.poll(2*time.Second, nil, 0)
	if n, plays := said(), len(r.plays(t)); n != plays || n != 2 {
		t.Errorf("%d plays said for %d recorded, want 2 and 2", n, plays)
	}
}

// Playback moving to another device ends the play here: what is heard there
// is not this app's to time.
func TestPlaybackMovingToAnotherDeviceEndsThePlay(t *testing.T) {
	r := newHistoryRig(t)
	tr := historyTrack("a")
	r.listen(tr, 20_000)

	r.now = r.now.Add(2 * time.Second)
	elsewhere := &types.PlaybackState{IsPlaying: true, ProgressMs: 22_000, Item: tr}
	elsewhere.Device.ID = "a-phone"
	r.api.set(elsewhere)
	r.a.pollPlayback()
	r.now = r.now.Add(60 * time.Second)
	r.a.pollPlayback()

	got := r.plays(t)
	if len(got) != 1 || got[0].MsPlayed != 20_000 || got[0].ReasonEnd != history.ReasonEndPlay {
		t.Fatalf("plays = %+v, want one of 20 s ended by endplay", got)
	}
}

func TestTheListenerCanTurnTheHistoryOff(t *testing.T) {
	r := newHistoryRig(t)
	st, err := settings.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.a.settings = st
	if !r.a.HistoryEnabled() {
		t.Fatal("the history is off by default; it must record until turned off")
	}

	// Off partway through a track: that track is not recorded either.
	tr := historyTrack("a")
	r.listen(tr, 60_000)
	if err := st.Update(func(s *settings.Settings) { s.History.Off = true }); err != nil {
		t.Fatal(err)
	}
	if r.a.HistoryEnabled() {
		t.Error("HistoryEnabled is true after turning the history off")
	}
	for ms := 62_000; ms <= 200_000; ms += 2000 {
		r.poll(2*time.Second, tr, ms)
	}
	r.listen(historyTrack("b"), 200_000)
	r.poll(2*time.Second, nil, 0)
	if got := r.plays(t); len(got) != 0 {
		t.Fatalf("recorded %d plays with the history off: %+v", len(got), got)
	}

	// Back on: recording resumes with the next track.
	if err := st.Update(func(s *settings.Settings) { s.History.Off = false }); err != nil {
		t.Fatal(err)
	}
	r.listen(historyTrack("c"), 200_000)
	r.poll(2*time.Second, nil, 0)
	if got := r.plays(t); len(got) != 1 || got[0].TrackRef != "track:c" {
		t.Fatalf("after turning it back on: %+v, want one play of track c", got)
	}
}

// Quitting mid-track must not lose that track.
func TestShutdownRecordsThePlayInProgress(t *testing.T) {
	r := newHistoryRig(t)
	r.listen(historyTrack("a"), 40_000)
	r.a.Shutdown()

	h, err := history.Open(r.path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	got, err := h.Recent(10, 0)
	if err != nil || len(got) != 1 || got[0].MsPlayed != 40_000 {
		t.Fatalf("after Shutdown: %+v err=%v, want the 40 s play", got, err)
	}
}

// A flash of a track on the way to another is not a play.
func TestAStreamUnderASecondIsNotRecorded(t *testing.T) {
	r := newHistoryRig(t)
	r.poll(2*time.Second, historyTrack("a"), 0)
	r.poll(500*time.Millisecond, historyTrack("b"), 0)
	r.poll(2*time.Second, historyTrack("b"), 2000)
	r.poll(2*time.Second, nil, 0)
	if got := r.plays(t); len(got) != 1 || got[0].TrackRef != "track:b" {
		t.Fatalf("plays = %+v, want only track b", got)
	}
}

// An App with no play log connected runs as it did before there was one.
func TestWithoutAPlayLogNothingIsRecordedAndNothingBreaks(t *testing.T) {
	a := &App{}
	if a.HistoryEnabled() {
		t.Error("HistoryEnabled is true with no play log")
	}
	a.observePlayback(&types.PlaybackState{Item: historyTrack("a")})
	a.observeStopped()
	a.closeHistory()
}
