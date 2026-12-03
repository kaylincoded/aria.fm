package window

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/app"
	"aria.fm/pkg/types"
)

// aria.fm-i24e.19.40: an album opened and left before its tracks landed
// kept the row it meant to center pending, and asked for a frame on every
// frame to chase a row that, under another page, is never laid out: the
// whole view built 60 times a second, paused, until that album was in front
// again. AlbumPage.tsx's effect scrolls once, when the tracks arrive.
//
// The rule these hold is wider than that page: paused, with nothing moving,
// a surface that can't be seen asks the window for nothing.

// pbGatedAlbums holds GetAlbum for one id until the gate opens.
type pbGatedAlbums struct {
	Backend
	id   string
	gate chan struct{}
}

func (b *pbGatedAlbums) GetAlbum(id string) (*types.Album, error) {
	if id == b.id {
		holdOn(b.gate)
	}
	return b.Backend.GetAlbum(id)
}

// atRest lets every motion finish, then counts the views built over ten
// idle seconds and reports whether the window still asks for frames.
func atRest(tt *ui.Tester, builds *int) (built int, asking bool) {
	settle(tt)
	tt.Advance(6 * time.Second) // past the longest aim (240 frames)
	settle(tt)
	before := *builds
	tt.Advance(10 * time.Second)
	return *builds - before, tt.FramePending()
}

// The QA repro: the playing track's album, left for its artist before the
// album landed.
func TestBuriedAlbumAsksForNoFrames(t *testing.T) {
	s, tt, builds := newCountingShell(t, 1280, 800)
	gate := make(chan struct{})
	s.b = &pbGatedAlbums{Backend: s.b, id: "al-1", gate: gate}
	// Paused, so the bar's once-a-second tick isn't what is counted.
	s.st.playerEvent(false, tt.Now())
	settle(tt)
	album := route{kind: "album", id: "al-1"}
	s.navigate(album)
	tt.Frame()
	s.navigate(route{kind: "artist", id: "ar-dayseeker"})
	settle(tt)
	openGate(gate) // the album lands under the artist page
	if n, asking := atRest(tt, builds); n > 20 || asking {
		t.Errorf("an album buried before it loaded: the view was built %d times in 10 idle, paused seconds (still asking for frames: %v)", n, asking)
	}
	// Back on the album it comes to rest too, on its tracks.
	s.nav.back()
	n, asking := atRest(tt, builds)
	if s.nav.current() != album {
		t.Fatalf("back went to %+v", s.nav.current())
	}
	if n > 20 || asking {
		t.Errorf("back on the album: the view was built %d times in 10 idle seconds (still asking: %v)", n, asking)
	}
	if !tt.HasText("Pale Moonlight") {
		t.Errorf("back on the album, its tracks aren't drawn: %q", tt.Texts())
	}
}

// Every other way a surface ends up under something, each left the same
// way: mid-load or mid-aim, paused.
func TestBuriedSurfacesAskForNoFrames(t *testing.T) {
	gated := func(s *Shell) chan struct{} {
		gate := make(chan struct{})
		s.b = &pbGatedAlbums{Backend: s.b, id: "al-1", gate: gate}
		return gate
	}
	for _, sc := range []struct {
		name string
		bury func(s *Shell, tt *ui.Tester)
	}{
		{"an album aiming at its playing row, under an artist", func(s *Shell, tt *ui.Tester) {
			s.navigate(route{kind: "album", id: "al-1"})
			tt.Frame()
			tt.Frame()
			s.navigate(route{kind: "artist", id: "ar-dayseeker"})
		}},
		{"an album not yet loaded, under lyrics", func(s *Shell, tt *ui.Tester) {
			gate := gated(s)
			s.navigate(route{kind: "album", id: "al-1"})
			tt.Frame()
			s.lyricsOpen = true
			settle(tt)
			openGate(gate)
		}},
		{"an album not yet loaded, under the queue panel and Preferences", func(s *Shell, tt *ui.Tester) {
			gate := gated(s)
			s.navigate(route{kind: "album", id: "al-1"})
			tt.Frame()
			s.queueOpen, s.preferencesOpen = true, true
			settle(tt)
			openGate(gate)
		}},
		{"an album not yet loaded, under a blocked account", func(s *Shell, tt *ui.Tester) {
			gate := gated(s)
			s.navigate(route{kind: "album", id: "al-1"})
			tt.Frame()
			s.acct.session = string(app.SessionPremiumRequired)
			settle(tt)
			openGate(gate)
		}},
		{"the Library with its filter typed into, under an album", func(s *Shell, tt *ui.Tester) {
			tt.Key(0, ui.KeySlash)
			tt.Type("day")
			tt.Frame()
			s.navigate(route{kind: "album", id: "al-2"})
		}},
		{"Search with a query typed, under an album", func(s *Shell, tt *ui.Tester) {
			s.nav.reset("search")
			settle(tt)
			tt.Type("night")
			tt.Frame()
			s.navigate(route{kind: "album", id: "al-2"})
		}},
		{"a playlist and a station, under an album", func(s *Shell, tt *ui.Tester) {
			s.navigate(route{kind: "playlist", id: "pl-1"})
			tt.Frame()
			s.navigate(route{kind: "station", id: fixtureStationSeed})
			tt.Frame()
			s.navigate(route{kind: "album", id: "al-2"})
		}},
	} {
		s, tt, builds := newCountingShell(t, 1280, 800)
		s.st.playerEvent(false, tt.Now())
		settle(tt)
		sc.bury(s, tt)
		if n, asking := atRest(tt, builds); n > 20 || asking {
			t.Errorf("%s: the view was built %d times in 10 idle, paused seconds (still asking for frames: %v)", sc.name, n, asking)
		}
	}
}
