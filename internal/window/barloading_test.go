package window

import (
	"testing"
	"time"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// aria.fm-a3xu. The player says it is loading a song before it plays it,
// and can take seconds (asking again after failed fetches) or give up. The
// Web API names the song playing all the while; the bar shows it loading,
// its clock held, until the player says it plays or that it cannot.
func TestTheBarShowsASongLoadingUntilThePlayerPlaysIt(t *testing.T) {
	for _, end := range []string{"player:playing", "player:unavailable"} {
		t.Run(end, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 800, false)
			e := pbEmitter(s)
			tr := s.st.track
			if tr == nil {
				t.Fatal("setup: the fixture has nothing in the bar")
			}
			poll := func(ms int) {
				e.Emit(app.WireEvent("playback:state", &types.PlaybackState{IsPlaying: true, ProgressMs: ms, Item: tr}))
				settle(tt)
			}
			e.Emit(app.PlayerReported{Name: "player:other", Data: `{"kind":"loading","track":"` + tr.URI + `","position_ms":"0"}`})
			poll(0)
			pos := s.st.positionMs(ttNow(tt))
			for i := 1; i <= 3; i++ {
				tt.Advance(2 * time.Second)
				poll(2000 * i) // the Web API's word: playing, and moving
			}
			shot(t, tt, "bar-loading")
			if _, ok := tt.Find("Loading"); !ok {
				t.Errorf("while the player loads the song the play button does not read Loading")
			}
			if _, ok := tt.Find("Pause"); ok {
				t.Errorf("while the player loads the song the play button reads Pause, as if it played")
			}
			if got := s.st.positionMs(ttNow(tt)); got != pos {
				t.Errorf("while the player loads the song its clock ran %d → %d ms", pos, got)
			}

			payload := `{"track":"` + tr.URI + `"}`
			if end == "player:playing" {
				payload = `{"track":"` + tr.URI + `","position_ms":"0"}`
			}
			e.Emit(app.PlayerReported{Name: end, Data: payload})
			settle(tt)
			if _, ok := tt.Find("Loading"); ok {
				t.Errorf("after %s the play button still reads Loading", end)
			}
			if end == "player:playing" {
				if _, ok := tt.Find("Pause"); !ok {
					t.Errorf("after player:playing the play button does not read Pause")
				}
				at := s.st.positionMs(ttNow(tt))
				tt.Advance(2 * time.Second)
				tt.Frame()
				if got := s.st.positionMs(ttNow(tt)); got-at < 1500 {
					t.Errorf("after player:playing the clock moved %d ms in 2 s", got-at)
				}
			}
		})
	}
}

// The player says it is loading at every change of song, a moment before
// it plays a song it had ready: a load that quick never shows, or the
// button would flash at each change (aria.fm-a3xu).
func TestAQuickLoadDoesNotFlashTheButton(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	e := pbEmitter(s)
	tr := s.st.track
	e.Emit(app.PlayerReported{Name: "player:other", Data: `{"kind":"loading","track":"` + tr.URI + `","position_ms":"0"}`})
	settle(tt)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	if _, ok := tt.Find("Loading"); ok {
		t.Errorf("100 ms into a load the play button reads Loading; a song the player had ready plays sooner than that")
	}
	e.Emit(app.PlayerReported{Name: "player:playing", Data: `{"track":"` + tr.URI + `","position_ms":"0"}`})
	settle(tt)
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("Loading"); ok {
		t.Errorf("after player:playing the play button reads Loading")
	}
}

// aria.fm-dpa4.2. A burst of skips can leave the service refusing the audio
// key for a while, and the player asks again for up to a minute before the
// song plays. The Web API has called the new song playing since the skip,
// its progress running. The bar kept the load only 20 s and then took the
// Web API's word: its clock ran on with no sound, and jumped back to 0:00
// when the music came. The load holds until the player settles it, and a
// song first seen during its load starts where the load starts.
func TestASlowLoadHoldsTheBarUntilThePlayerPlays(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	e := pbEmitter(s)
	next := fixtureSongs[5]
	if s.st.track != nil && s.st.track.URI == next.URI {
		t.Fatal("setup: the next song is already in the bar")
	}
	poll := func(ms int) {
		e.Emit(app.WireEvent("playback:state", &types.PlaybackState{IsPlaying: true, ProgressMs: ms, Item: &next}))
		settle(tt)
	}
	e.Emit(app.PlayerReported{Name: "player:other", Data: `{"kind":"loading","track":"` + next.URI + `","position_ms":"0"}`})
	poll(600) // the Web API names the new song at once, already moving
	for sec := 4; sec <= 40; sec += 4 {
		tt.Advance(4 * time.Second)
		poll(sec*1000 + 600)
		if s.st.track == nil || s.st.track.URI != next.URI {
			t.Fatalf("%ds into the load the bar shows %v, want the song loading", sec, s.st.track)
		}
		if got := s.st.positionMs(ttNow(tt)); got != 0 {
			t.Fatalf("%ds into the load, with no sound yet, the clock reads %d ms, want 0", sec, got)
		}
		if _, ok := tt.Find("Loading"); !ok {
			t.Fatalf("%ds into the load the play button does not read Loading", sec)
		}
	}
	e.Emit(app.PlayerReported{Name: "player:playing", Data: `{"track":"` + next.URI + `","position_ms":"0"}`})
	settle(tt)
	// Events are stamped by the wall clock and the tester's runs ahead of
	// it, so the clock is read for how far it moves.
	at := s.st.positionMs(ttNow(tt))
	tt.Advance(2 * time.Second)
	tt.Frame()
	if got := s.st.positionMs(ttNow(tt)) - at; got < 1500 || got > 2500 {
		t.Errorf("the clock moved %d ms in the 2 s after the music started, want about 2000", got)
	}
	if _, ok := tt.Find("Loading"); ok {
		t.Errorf("after player:playing the play button still reads Loading")
	}
}

// A load whose end never arrives (an event lost on the way) is let go once
// it has outlasted every wait the player has, so the bar is not held
// forever; short of that it holds (aria.fm-dpa4.2). The state's own clock
// is the events', so this drives it directly.
func TestALoadThatNeverEndsLetsTheBarGo(t *testing.T) {
	tr := fixtureSongs[5]
	t0 := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	ps := func(ms int) *types.PlaybackState {
		return &types.PlaybackState{IsPlaying: true, ProgressMs: ms, Item: &tr}
	}
	var st nowPlaying
	st.apply(ps(0), t0)
	st.playerLoading(tr.URI, 0, t0)
	st.apply(ps(30_000), t0.Add(30*time.Second))
	if !st.isLoading(t0.Add(30*time.Second)) || st.playing {
		t.Errorf("30 s into a load the bar let it go: loading %q, playing %v", st.loading, st.playing)
	}
	late := t0.Add(loadingMax + time.Second)
	st.apply(ps(int(loadingMax/time.Millisecond)), late)
	if st.loading != "" || !st.playing {
		t.Errorf("%v into a load with no end the bar still holds it: loading %q, playing %v", loadingMax+time.Second, st.loading, st.playing)
	}
}

// The session going away mid-load ends the load: nothing is left to settle
// it, and the reconnect starts the song again (aria.fm-dpa4.2).
func TestALoadEndsWithItsSession(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	e := pbEmitter(s)
	tr := s.st.track
	e.Emit(app.PlayerReported{Name: "player:other", Data: `{"kind":"loading","track":"` + tr.URI + `","position_ms":"0"}`})
	settle(tt)
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("Loading"); !ok {
		t.Fatal("setup: a second into the load the play button does not read Loading")
	}
	edit(s, tt, func() { s.applySession(app.SessionStatePayload{State: app.SessionReconnecting}, time.Now()) })
	if s.st.loading != "" {
		t.Errorf("with the session gone the bar still holds the load of %q", s.st.loading)
	}
}

// A press on Next shows the song it goes to at once: the app says the
// press is loading it, then that it plays. The bar takes it as a song
// loading, at its start, its clock held, the button reading Loading once a
// quick load would have been over (aria.fm-dpa4.1).
func TestAPressShowsItsSongLoadingAtOnce(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	e := pbEmitter(s)
	next := fixtureSongs[5]
	e.Emit(app.SkipShown{URI: next.URI})
	e.Emit(app.WireEvent("playback:state", &types.PlaybackState{IsPlaying: true, ProgressMs: 0, Item: &next}))
	settle(tt)
	if s.st.track == nil || s.st.track.URI != next.URI {
		t.Fatalf("after the press the bar shows %v, want %s", s.st.track, next.Name)
	}
	if _, ok := tt.Find(next.Name); !ok {
		t.Errorf("the bar does not name %q", next.Name)
	}
	at := s.st.positionMs(ttNow(tt))
	tt.Advance(time.Second)
	tt.Frame()
	if got := s.st.positionMs(ttNow(tt)); got != 0 || at != 0 {
		t.Errorf("a second into the load the clock reads %d ms (%d at the press), want 0", got, at)
	}
	if _, ok := tt.Find("Loading"); !ok {
		t.Errorf("a second into the load the play button does not read Loading")
	}
	shot(t, tt, "bar-press-loading")
}

// Previous a minute into a song starts it again: a seek. The player says
// "seeked" and nothing else, playing or paused; the bar goes to the start
// at once and never shows a load (aria.fm-dpa4.1).
func TestPreviousStartingTheSongAgainMovesTheBarToItsStart(t *testing.T) {
	for _, playing := range []bool{true, false} {
		name := map[bool]string{true: "playing", false: "paused"}[playing]
		t.Run(name, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 800, false)
			e := pbEmitter(s)
			tr := fixtureSongs[5]
			e.Emit(app.WireEvent("playback:state", &types.PlaybackState{IsPlaying: playing, ProgressMs: 75_000, Item: &tr}))
			ev := map[bool]string{true: "player:playing", false: "player:paused"}[playing]
			e.Emit(app.PlayerReported{Name: ev, Data: `{"track":"` + tr.URI + `","position_ms":"75000"}`})
			settle(tt)
			if got := s.st.positionMs(ttNow(tt)); got < 60_000 {
				t.Fatalf("setup: the bar reads %d ms, want about 75 s", got)
			}

			// What the press sends the bar, then the player's word.
			e.Emit(app.WireEvent("playback:state", &types.PlaybackState{IsPlaying: playing, ProgressMs: 0, Item: &tr}))
			e.Emit(app.PlayerReported{Name: "player:other", Data: `{"kind":"seeked","track":"` + tr.URI + `","position_ms":"0"}`})
			settle(tt)
			tt.Advance(time.Second)
			tt.Frame()
			if got := s.st.positionMs(ttNow(tt)); got > 5_000 {
				t.Errorf("a second after the song started again the bar reads %d ms, want its start", got)
			}
			if _, ok := tt.Find("Loading"); ok {
				t.Errorf("starting the song again shows the button loading")
			}
			want := map[bool]string{true: "Pause", false: "Resume"}[playing]
			if _, ok := tt.Find(want); !ok {
				t.Errorf("after starting the song again the button does not read %s", want)
			}
			shot(t, tt, "bar-restart-"+name)
		})
	}
}
