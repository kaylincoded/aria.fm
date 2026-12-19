package window

import (
	"github.com/egoist/mygo/ui"

	"testing"
	"time"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// aria.fm-i24e.19.47: the seek line held while what it seeks in goes away.
// The 0.8.x app's input goes `disabled` (idle || parked), a disabled input gets no
// pointerup, so commitSeek never runs: no Seek for a track that is gone, or
// through a transport that is parked.

// pbSeeks records the positions Seek is called with.
type pbSeeks struct {
	Backend
	seeks []int
}

func (b *pbSeeks) Seek(ms int) error {
	b.seeks = append(b.seeks, ms)
	return b.Backend.Seek(ms)
}

// The last track runs out under a scrub (or another device takes over).
func TestSeekHeldWhilePlaybackEnds(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	rec := &pbSeeks{Backend: s.b}
	s.b = rec
	r, _ := tt.Find("Seek")
	x, y := r.X+r.W*0.5, r.Y+r.H/2
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.Frame()
	pbEmitter(s).Emit(app.WireEvent("playback:state", &types.PlaybackState{}))
	settle(tt)
	// Held still for a second: only the frames the window itself asks for.
	tt.Advance(time.Second)
	pbQuiet(calls)
	// The pointer wanders while held, as a hand does.
	for i := 0; i < 20; i++ {
		tt.MoveTo(ui.Point{X: x + float32(i), Y: y})
		tt.Frame()
	}
	pbQuiet(calls)
	tt.Release(ui.Point{X: x, Y: y})
	settle(tt)
	pbQuiet(calls)
	if len(rec.seeks) != 0 {
		t.Errorf("%d Seek calls went to the backend with nothing loaded: %v", len(rec.seeks), rec.seeks)
	}
	if s.st.dragging {
		t.Errorf("the bar still thinks it is being dragged")
	}
}

// The transport parks (the service stops answering) under a held line.
func TestSeekHeldWhileParking(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	rec := &pbSeeks{Backend: s.b}
	s.b = rec
	r, _ := tt.Find("Seek")
	x, y := r.X+r.W*0.5, r.Y+r.H/2
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.Frame()
	edit(s, tt, func() { s.conn.reach = lostReach(tt) })
	settle(tt)
	for i := 0; i < 20; i++ {
		tt.MoveTo(ui.Point{X: x + float32(i), Y: y})
		tt.Frame()
	}
	tt.Release(ui.Point{X: x, Y: y})
	settle(tt)
	pbQuiet(calls)
	if len(rec.seeks) != 0 {
		t.Errorf("%d Seek calls from a press held while the transport parked: %v", len(rec.seeks), rec.seeks)
	}
	if s.st.dragging {
		t.Errorf("the bar still thinks it is being dragged")
	}
}

// What must keep working: the track changing under a held line commits
// once, inside the new track; and a plain drag still seeks once.
func TestSeekHeldAcrossATrackChange(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	rec := &pbSeeks{Backend: s.b}
	s.b = rec
	r, _ := tt.Find("Seek")
	x, y := r.X+r.W*0.9, r.Y+r.H/2
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Press(ui.Point{X: x, Y: y}, 0)
	tt.Frame()
	short := fixtureSongs[0]
	short.DurationMs = 60_000
	pbEmitter(s).Emit(app.WireEvent("playback:state", &types.PlaybackState{Item: &short, IsPlaying: true, ProgressMs: 1000}))
	settle(tt)
	tt.Release(ui.Point{X: x, Y: y})
	settle(tt)
	pbQuiet(calls)
	if len(rec.seeks) != 1 || rec.seeks[0] > 60_000 {
		t.Errorf("a drag released at 90%% after the track changed to a 60s one sent seeks %v, want one inside it", rec.seeks)
	}
}
