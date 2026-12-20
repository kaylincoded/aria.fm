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
