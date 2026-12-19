package window

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
)

// NowPlayingBar.tsx:154 (aria.fm-i24e.19.19): the glide's `playing` is
// `is_playing && transport !== "stale"`, "or the glide would invent
// progress through an outage" (aria.fm-a8t). The line freezes where it
// was, and the next poll after recovery reconciles.

// pbSeekRun is how far the seek line's played part reaches, whatever color
// it is painted in (parked, it is the brand color at 40%): the run of
// pixels from the left edge that match the leftmost one.
func pbSeekRun(tt *ui.Tester) int {
	img := tt.Image()
	b := img.Bounds()
	y := b.Max.Y - barH + 1
	first := img.RGBAAt(b.Min.X+1, y)
	near := func(a, c color.RGBA) bool {
		d := func(x, y uint8) int {
			if x > y {
				return int(x - y)
			}
			return int(y - x)
		}
		return d(a.R, c.R) <= 3 && d(a.G, c.G) <= 3 && d(a.B, c.B) <= 3
	}
	run := 0
	for x := b.Min.X + 1; x < b.Max.X; x++ {
		if !near(img.RGBAAt(x, y), first) {
			break
		}
		run++
	}
	return run
}

func lostReach(tt *ui.Tester) app.ReachStatePayload {
	return app.ReachStatePayload{State: app.ReachLost, LastOKUnixMs: ttNow(tt).UnixMilli() - 12_000}
}

func TestStaleSeekLineFreezes(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	// The line runs while the transport is live.
	live0 := pbSeekRun(tt)
	tt.Advance(10 * time.Second)
	tt.Frame()
	if moved := pbSeekRun(tt) - live0; moved < 20 {
		t.Fatalf("setup: live, the line moved %dpx in 10s", moved)
	}
	// Reachability lost, as reach:state delivers it.
	pbEmitter(s).Emit(app.WireEvent("reach:state", lostReach(tt)))
	settle(tt)
	if s.transportMode() != transportStale {
		t.Fatal("not stale")
	}
	was, pos := pbSeekRun(tt), s.st.positionMs(ttNow(tt))
	shot(t, tt, "stale-0")
	tt.Advance(30 * time.Second)
	tt.Frame()
	now, pos2 := pbSeekRun(tt), s.st.positionMs(ttNow(tt))
	shot(t, tt, "stale-1-30s-later")
	if now-was > 2 || pos2 != pos {
		t.Errorf("the seek line moved %dpx (%dms) through a 30s outage; TSX freezes it", now-was, pos2-pos)
	}
	if !s.st.playing {
		t.Errorf("the outage paused the bar: is_playing is the player's, only the glide stops")
	}
	if _, ok := tt.Find("Pause"); !ok {
		t.Errorf("stale, the play button no longer reads Pause")
	}

	// Recovery: the line runs on from where it froze.
	pbEmitter(s).Emit(app.WireEvent("reach:state", app.ReachStatePayload{State: app.ReachOK, LastOKUnixMs: ttNow(tt).UnixMilli()}))
	// Read in the frame the event landed in: each step after moves 1.0's
	// clock 16ms, which the line, running again, rightly follows.
	landUpdate(<-testUpdates)
	tt.Frame()
	// Within the one 16ms frame the line has run since it was handed the
	// event: v0.11's frames did not move the clock (aria.fm-gt8g).
	if got := s.st.positionMs(ttNow(tt)); got < pos || got > pos+16 {
		t.Errorf("recovering moved the position %d → %d before any poll", pos, got)
	}
	tt.Advance(10 * time.Second)
	tt.Frame()
	if moved := s.st.positionMs(ttNow(tt)) - pos; moved < 9000 || moved > 11000 {
		t.Errorf("10s after recovery the position moved %dms", moved)
	}
	if moved := pbSeekRun(tt) - now; moved < 20 {
		t.Errorf("10s after recovery the line moved %dpx", moved)
	}
}

// Play pressed during the outage is the listener's intent and goes to the
// backend, but the glide still has nothing to vouch for it.
func TestStaleSeekLineStaysFrozenThroughPlayAndPolls(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	edit(s, tt, func() { s.conn.reach = lostReach(tt) })
	settle(tt)
	drain(calls)
	pos := s.st.positionMs(ttNow(tt))
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Resume"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !s.st.playing {
		t.Fatal("Resume didn't set the bar playing")
	}
	// The player's own word, and a poll, both saying it plays.
	e := pbEmitter(s)
	e.Emit(app.WireEvent("player:playing", nil))
	settle(tt)
	was := pbSeekRun(tt)
	tt.Advance(20 * time.Second)
	tt.Frame()
	if moved, ms := pbSeekRun(tt)-was, s.st.positionMs(ttNow(tt))-pos; moved > 2 || ms != 0 {
		t.Errorf("stale, after pause, resume and player:playing the line moved %dpx (%dms) in 20s", moved, ms)
	}
}
