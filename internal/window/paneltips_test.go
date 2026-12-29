package window

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// tipSong is a song whose name and artists are both too long for a side
// panel. The names are its own, so that finding one finds the panel's.
func tipSong(title string, artists ...string) types.Track {
	t := fixtureTrack(title, "Tip Album", 200_000, 5)
	t.Artists = nil
	for _, a := range artists {
		t.Artists = append(t.Artists, types.Artist{ID: "ar-" + a, Name: a})
	}
	return t
}

// A side panel is narrow and cuts what it names: resting on a song's name
// shows all of it, and resting on any of its artists shows every one, those
// the line had no room for too (aria.fm-g6ba).
func TestPanelTipsNameTheSongAndEveryArtist(t *testing.T) {
	playing := tipSong("The Playing Song With A Name Far Too Long For Any Side Panel", "Aurelia Nightingale", "Bartholomew Quince", "Cassiopeia Vandermeer")
	next := tipSong("The Following Song With A Name Far Too Long For Any Side Panel", "Desdemona Fairweather", "Ezekiel Thornbury", "Philippa Underwood")
	short := tipSong("Brief", "Gus", "Hal")
	texts := func(tt *ui.Tester, want string) (n int) {
		for _, x := range tt.Texts() {
			if x == want {
				n++
			}
		}
		return n
	}
	// rest moves the pointer to p and reports whether a tip saying want came
	// up, and that it went again as the pointer left.
	rest := func(t *testing.T, tt *ui.Tester, p ui.Point, want, name string) {
		t.Helper()
		before := texts(tt, want)
		tt.MoveTo(p)
		settle(tt)
		tt.Advance(2 * time.Second)
		settle(tt)
		if got := texts(tt, want); got != before+1 {
			t.Errorf("%s: resting there shows %q %d times, %d before", name, want, got, before)
		}
		shot(t, tt, "tip-"+strings.ReplaceAll(name, " ", "-"))
		tt.MoveTo(ui.Point{X: 500, Y: 5})
		tt.Advance(2 * time.Second)
		settle(tt)
		if got := texts(tt, want); got != before {
			t.Errorf("%s: %q still shows after the pointer left", name, want)
		}
	}
	for _, p := range []struct {
		panel string
		songs map[string]*types.Track
		// head is how far over the artists the middle of the title is, by
		// song: the panel's large title stands further off than a row's.
		head map[string]float32
	}{
		{panelQueue, map[string]*types.Track{"playing": &playing, "next": &next, "short": &short}, nil},
		{panelNowPlaying, map[string]*types.Track{"playing": &playing, "next": &next}, map[string]float32{"playing": 14}},
	} {
		s, tt, _ := newTestShell(t, 1280, 1100, false)
		arrive(tt)
		edit(s, tt, func() {
			if p.panel == panelNowPlaying {
				s.st.track = &playing
			}
			s.setQueue(&types.Queue{CurrentlyPlaying: &playing, Queue: []types.Track{next, short}})
			s.showPanel(p.panel)
		})
		settle(tt)
		// What the opening read is the fixture's queue: take ours again.
		edit(s, tt, func() {
			if p.panel == panelNowPlaying {
				s.st.track = &playing
			}
			s.setQueue(&types.Queue{CurrentlyPlaying: &playing, Queue: []types.Track{next, short}})
		})
		settle(tt)
		for name, song := range p.songs {
			first := song.Artists[0].Name
			// A row reads as one button, so its artists are found by their
			// text; the panel's own are links, and the bar, which is not in
			// the panel, has one of the same name.
			a, _ := tt.Find(first)
			for _, x := range tt.AccessAll() {
				if x.Name == first && x.Bounds.X > 1280-320 && x.Bounds.Y < 1000 && x.Bounds.W > 0 {
					a = x.Bounds
					break
				}
			}
			if a.X < 1280-320 || a.Y > 1000 {
				t.Fatalf("%s: the %s song's artist %q is at %+v, not in the panel", p.panel, name, first, a)
			}
			up := float32(10)
			if h, ok := p.head[name]; ok {
				up = h
			}
			at := ui.Point{X: a.X + 6, Y: a.Y + a.H/2}
			rest(t, tt, at, artistNames(song.Artists), p.panel+" "+name+" artist")
			rest(t, tt, ui.Point{X: a.X + 6, Y: a.Y - up}, song.Name, p.panel+" "+name+" title")
		}
		// A short name's tip belongs to the name: the space beside it is
		// the row's, and shows nothing.
		if p.panel == panelQueue {
			a := place(t, tt, "Gus")
			before := len(tt.Texts())
			tt.MoveTo(ui.Point{X: a.X + 100, Y: a.Y + a.H/2})
			tt.Advance(2 * time.Second)
			settle(tt)
			if got := len(tt.Texts()); got != before {
				t.Errorf("the space beside a short artist line shows a tip: %q", tt.Texts())
			}
		}
	}
}
