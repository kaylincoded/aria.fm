package window

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A side panel stands beside the page where the window has room for both,
// and over it where not (aria.fm-krzw).

// playTop is the Stats header's play button, whatever count it names.
func playTop(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "Play top ") {
			return place(t, tt, text)
		}
	}
	t.Fatalf("no play button in %q", tt.Texts())
	return ui.Rect{}
}

func TestAWideWindowDocksTheSidePanel(t *testing.T) {
	for _, name := range panelOrder {
		s, tt := statsShort(t, 1280, 800)
		before := playTop(t, tt)
		edit(s, tt, func() { s.showPanel(name) })
		settle(tt)
		if !s.docked() {
			t.Fatalf("%s at 1280 lies over the page", name)
		}
		if got, want := s.pageWidth(), s.pageWidthUndocked()-panelW; got != want {
			t.Errorf("%s docked leaves the page %v wide, want %v", name, got, want)
		}
		play := playTop(t, tt)
		if end := play.X + play.W; end > 1280-panelW+0.5 || end >= before.X+before.W {
			t.Errorf("%s docked: the play button ends at %v (was %v); the panel starts at %v", name, end, before.X+before.W, 1280-panelW)
		}
		if s.overlaid() {
			t.Errorf("%s docked counts the page as covered, so Alt+Left would not go back", name)
		}
		shot(t, tt, "dock-"+name)
		edit(s, tt, func() { s.showPanel("") })
		settle(tt)
		if after := playTop(t, tt); after != before {
			t.Errorf("closing %s leaves the play button at %+v, was %+v", name, after, before)
		}
	}
}

func TestANarrowWindowLaysThePanelOverThePage(t *testing.T) {
	for _, w := range []int{420, 640, 900} {
		s, tt := statsShort(t, w, 800)
		before := playTop(t, tt)
		edit(s, tt, func() { s.showPanel(panelQueue) })
		settle(tt)
		if s.docked() {
			t.Errorf("at %d the queue docks, leaving the page %v", w, s.pageWidthUndocked()-panelW)
		}
		if !s.overlaid() {
			t.Errorf("at %d the queue lies over the page and it does not count as covered", w)
		}
		if after := playTop(t, tt); after != before {
			t.Errorf("at %d the queue over the page moved the play button from %+v to %+v", w, before, after)
		}
		shot(t, tt, "overlay-queue-"+itoa(w))
	}
}

// Lyrics take the whole page; a panel open under them does not dock.
func TestLyricsDoNotDockThePanel(t *testing.T) {
	s, tt := statsShort(t, 1280, 800)
	edit(s, tt, func() { s.showPanel(panelQueue) })
	edit(s, tt, func() { s.lyricsOpen = true })
	if s.docked() {
		t.Error("the queue docks under the lyrics")
	}
}

// Beside a docked panel the Stats tracks take one column, as they do in a
// window as narrow as the page that is left (aria.fm-krzw).
func TestStatsTracksFollowTheDockedPage(t *testing.T) {
	s, tt := statsShort(t, 1280, 1400)
	if got := statsTracksPer(s.layoutW()); got != 2 {
		t.Fatalf("at 1280 with no panel the tracks take %d columns", got)
	}
	edit(s, tt, func() { s.showPanel(panelDevices) })
	settle(tt)
	if got := statsTracksPer(s.layoutW()); got != 1 {
		t.Errorf("beside the docked panel the tracks take %d columns", got)
	}
	shot(t, tt, "dock-stats-tracks")
}
