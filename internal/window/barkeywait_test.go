package window

import (
	"testing"
	"time"

	"aria.fm/app"
)

// aria.fm-dpa4.8. A load that runs long says why in the artist's place:
// nothing for a load of ordinary length, the line once it has run
// waitShowAfter, at once while the player says the service holds keys back,
// and gone when the song plays.
func TestALongLoadSaysItWaitsOnTheService(t *testing.T) {
	for _, w := range []int{1280, 900} {
		s, tt, _ := newTestShell(t, w, 800, false)
		e := pbEmitter(s)
		tr := s.st.track
		if tr == nil {
			t.Fatal("setup: the fixture has nothing in the bar")
		}
		want := keyWaitLine
		name := func(n string) string { return n + map[int]string{1280: "", 900: "-narrow"}[w] }
		e.Emit(app.PlayerReported{Name: "player:other", Data: `{"kind":"loading","track":"` + tr.URI + `","position_ms":"0"}`})
		settle(tt)
		tt.Advance(1 * time.Second)
		tt.Frame()
		shot(t, tt, name("keywait-1-ordinary-load"))
		if _, ok := tt.Find(want); ok {
			t.Errorf("%d: a load 1 s old already explains its wait", w)
		}
		tt.Advance(2500 * time.Millisecond)
		tt.Frame()
		shot(t, tt, name("keywait-2-long-load"))
		if _, ok := tt.Find(want); !ok {
			t.Errorf("%d: a load 3.5 s old does not explain its wait", w)
		}
		e.Emit(app.PlayerReported{Name: "player:playing", Data: `{"track":"` + tr.URI + `","position_ms":"0"}`})
		settle(tt)
		shot(t, tt, name("keywait-3-playing"))
		if _, ok := tt.Find(want); ok {
			t.Errorf("%d: the song plays and the bar still explains a wait", w)
		}

		// Keys held: said at once, not after waitShowAfter.
		e.Emit(app.KeysHeld{Held: true})
		e.Emit(app.PlayerReported{Name: "player:other", Data: `{"kind":"loading","track":"` + tr.URI + `","position_ms":"0"}`})
		settle(tt)
		tt.Advance(600 * time.Millisecond)
		tt.Frame()
		shot(t, tt, name("keywait-4-keys-held"))
		if _, ok := tt.Find(want); !ok {
			t.Errorf("%d: with keys held a load does not explain its wait at once", w)
		}
	}
}

// While the service holds keys back the player asks for as long as the song is
// chosen, so the bar holds the load past loadingMax (aria.fm-dpa4.10).
func TestALoadWaitingOnHeldKeysOutlastsTheCap(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	e := pbEmitter(s)
	tr := s.st.track
	e.Emit(app.PlayerReported{Name: "player:other", Data: `{"kind":"loading","track":"` + tr.URI + `","position_ms":"0"}`})
	e.Emit(app.KeysHeld{Held: true})
	settle(tt)
	tt.Advance(loadingMax + 30*time.Second)
	tt.Frame()
	if !s.st.isLoading(ttNow(tt)) {
		t.Fatal("keys held past loadingMax: the bar let the load go")
	}
	if _, ok := tt.Find(keyWaitLine); !ok {
		t.Error("keys held past loadingMax: the bar no longer says it waits")
	}
	e.Emit(app.KeysHeld{Held: false})
	settle(tt)
	if s.st.isLoading(ttNow(tt)) {
		t.Error("keys given back past loadingMax: the load is still believed (a lost event would hold the bar for good)")
	}
}

// Presses past the queue known keep the bar on the last song it could name,
// loading. The wait is the listener's own until the presses stop: the line
// waits waitShowAfter from the last press, not from the load (live
// 2026-12-30, Good Enough; aria.fm-dpa4.8).
func TestPressesStillComingAreNoWaitOnTheService(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	e := pbEmitter(s)
	tr := s.st.track
	e.Emit(app.SkipShown{URI: tr.URI})
	settle(tt)
	for i := 0; i < 12; i++ { // 4.8 s of presses past what is known
		tt.Advance(400 * time.Millisecond)
		e.Emit(app.SkipPressed{})
		settle(tt)
		if _, ok := tt.Find(keyWaitLine); ok {
			t.Fatalf("%.1f s into a run of presses the bar says it waits on the service", float64(i+1)*0.4)
		}
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if _, ok := tt.Find(keyWaitLine); ok {
		t.Error("2 s after the last press the bar already says it waits on the service")
	}
	tt.Advance(1500 * time.Millisecond)
	tt.Frame()
	shot(t, tt, "keywait-5-after-presses")
	if _, ok := tt.Find(keyWaitLine); !ok {
		t.Error("3.5 s after the last press, still loading, the bar does not say it waits")
	}
}
