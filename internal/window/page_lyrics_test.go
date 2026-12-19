package window

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// lyricsStateOf is the page's own state, for asserting what the frame put
// there: the active line, where the scroller is, and whether auto-follow is
// paused.
func lyricsStateOf(s *Shell) *lyricsState {
	st := featureState(s, "lyrics", func() *lyricsShowing { return &lyricsShowing{} }).cur
	if st == nil {
		return &lyricsState{scroll: ui.NewScrollState(), active: func() int { return -1 }}
	}
	return st
}

// activeOf and scrollY read the lines' bindings from outside a frame.
func activeOf(st *lyricsState) int    { return ui.Untrack(st.active) }
func scrollY(st *lyricsState) float32 { return ui.Untrack(st.scroll.Y) }

// openLyrics opens the lyrics view the way the window offers it: the
// Now playing panel's lyrics card, "Show lyrics" (aria.fm-0hrx.27; it was
// a mic button in the bar).
func openLyrics(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("Toggle now playing"); err != nil {
		t.Fatal(err)
	}
	arrive(tt)
	// In a short window the card is further down the panel than it shows:
	// the panel is scrolled to it, as a listener would.
	closer := found(t, tt, "Close now playing")
	for range 20 {
		if err := tt.Click("Show lyrics"); err == nil {
			settle(tt)
			return
		}
		tt.Scroll(ui.Point{X: closer.X - 100, Y: closer.Y + closer.H + 40}, 0, 60)
		settle(tt)
	}
	if err := tt.Click("Show lyrics"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
}

// playing puts a track on the player at ms, as a playback:state would.
func playing(s *Shell, tt *ui.Tester, track *types.Track, ms int) {
	edit(s, tt, func() {
		s.st.apply(&types.PlaybackState{Item: track, IsPlaying: true, ProgressMs: ms, RepeatState: "off"}, ttNow(tt))
	})
	settle(tt)
}

// The synced path: the lines are there, the active one follows the clock,
// and the footer names the provider.
func TestLyricsFollowProgress(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	openLyrics(t, tt)
	if !s.lyricsOpen {
		t.Fatal("the Now playing panel's Show lyrics didn't open lyrics")
	}
	// The panel's card read them, and the view shows what was read.
	if got := pbQuiet(calls); !hasCall(got, "lyrics") {
		t.Errorf("opening lyrics called %q, no lyrics among them", got)
	}
	for _, want := range []string{"Pale moonlight on the water", "Counting all the ways I lost you", "MUSIXMATCH · SYNCED"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	// The BackBar is gone while lyrics are up, and the close button is the
	// visible way out (aria.fm-df1h).
	if _, ok := tt.Find("Close lyrics"); !ok {
		t.Error("no way out of the lyrics page")
	}
	st := lyricsStateOf(s)
	// 2:30 into the fixture's track: the line that started at 2:24.5.
	if activeOf(st) != 23 {
		t.Fatalf("at 2:30 the active line is %d, want 23", activeOf(st))
	}
	was := scrollY(st)
	tt.Advance(20 * time.Second)
	settle(tt)
	if activeOf(st) <= 23 {
		t.Errorf("twenty seconds on the active line is still %d", activeOf(st))
	}
	if scrollY(st) == was {
		t.Errorf("the lyrics didn't follow: still at %v", scrollY(st))
	}
}

// A wheel while our own recentering glides is the listener's: it stops
// the glide and moves the page in one change, and pauses auto-follow as a
// wheel at rest does (aria.fm-gt8g).
func TestLyricsWheelMidGlidePausesFollow(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	openLyrics(t, tt)
	st := lyricsStateOf(s)
	for i := 0; i < 400 && !ui.Untrack(st.scroll.Scrolling); i++ {
		tt.Advance(16 * time.Millisecond)
	}
	// Partway through it.
	tt.Advance(lyricsScrollDur / 3)
	if !ui.Untrack(st.scroll.Scrolling) {
		t.Fatal("no line change glided the page in 6s")
	}
	tt.Scroll(ui.Point{X: 640, Y: 400}, 0, -240)
	settle(tt)
	if !st.autoPaused {
		t.Errorf("a wheel mid-glide didn't pause auto-follow (Y %v)", scrollY(st))
	}
}

// A manual scroll pauses auto-follow for AUTO_RESUME_MS, then it resumes.
func TestLyricsManualScrollPausesFollow(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	openLyrics(t, tt)
	st := lyricsStateOf(s)
	// Settle past the tail of the first placement, so the wheel reads as the
	// listener's rather than as our own scroll.
	tt.Advance(2 * time.Second)
	settle(tt)
	tt.Scroll(ui.Point{X: 640, Y: 400}, 0, -240)
	settle(tt)
	if !st.autoPaused {
		t.Fatalf("scrolling didn't pause auto-follow (Y %v)", scrollY(st))
	}
	parked := scrollY(st)
	// The line changes while paused, and the page stays where it was put.
	tt.Advance(lyricsAutoResume / 2)
	settle(tt)
	if !st.autoPaused {
		t.Error("auto-follow resumed early")
	}
	if scrollY(st) != parked {
		t.Errorf("paused, the page moved from %v to %v", parked, scrollY(st))
	}
	tt.Advance(lyricsAutoResume)
	settle(tt)
	if st.autoPaused {
		t.Error("auto-follow never resumed")
	}
}

// When the manual-scroll pause ends the page goes back to the active line at
// once: LyricsPage.tsx's recenter effect depends on autoPaused (:375-379),
// so it runs the moment the pause ends, not at the next line
// (aria.fm-i24e.19.49).
func TestLyricsResumeRecenters(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	// Paused, so no line boundary comes along to do the recentering.
	edit(s, tt, func() {
		s.st.apply(&types.PlaybackState{Item: &fixtureSongs[3], IsPlaying: false, ProgressMs: 150_000, RepeatState: "off"}, ttNow(tt))
	})
	edit(s, tt, func() { s.lyricsOpen = true })
	settle(tt)
	st := lyricsStateOf(s)
	tt.Advance(2 * time.Second)
	settle(tt)
	home := scrollY(st)
	tt.Scroll(ui.Point{X: 640, Y: 400}, 0, -300)
	settle(tt)
	if !st.autoPaused {
		t.Fatalf("the wheel didn't pause auto-follow (Y %.0f, then %.0f)", home, scrollY(st))
	}
	away := scrollY(st)
	if d := away - home; d < 100 && d > -100 {
		t.Fatalf("the wheel moved the page from %.0f to %.0f only", home, away)
	}
	tt.Advance(lyricsAutoResume + time.Second)
	settle(tt)
	// The scroll back rides the line fades' 900ms.
	tt.Advance(2 * time.Second)
	settle(tt)
	if st.autoPaused {
		t.Fatal("auto-follow never resumed")
	}
	if d := scrollY(st) - home; d > 2 || d < -2 {
		t.Errorf("auto-follow resumed and the page stayed where the listener left it (Y %.0f, home %.0f): it waits for the next line, which never comes while paused", scrollY(st), home)
	}
	// Going back is our own scroll, not a new manual one.
	if st.autoPaused {
		t.Error("the scroll back to the active line paused auto-follow again")
	}
}

// UNSYNCED lyrics are a plain centered list: no follow, and the footer says so.
func TestLyricsUnsynced(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	playing(s, tt, &fixtureSongs[0], 30_000)
	openLyrics(t, tt)
	for _, want := range []string{"You talk in your sleep again", "MUSIXMATCH · UNSYNCED"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	if st := lyricsStateOf(s); st.synced {
		t.Error("an UNSYNCED blob took the synced path")
	}
}

// Nothing playing, no lyrics, and a failed fetch each have their own state;
// Retry fetches again.
func TestLyricsEmptyStates(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, true)
	edit(s, tt, func() { s.lyricsOpen = true })
	settle(tt)
	if !tt.HasText("Nothing playing") || !tt.HasText("Start a track to see its lyrics here.") {
		t.Errorf("idle, texts %q", tt.Texts())
	}
	playing(s, tt, &fixtureSongs[4], 1_000) // Neon Grave: Spotify has none
	if !tt.HasText("No lyrics available") || !tt.HasText("Spotify doesn't have lyrics for this track.") {
		t.Errorf("without lyrics, texts %q", tt.Texts())
	}
	playing(s, tt, &fixtureSongs[5], 1_000) // Dreamstate: the fetch fails
	if !tt.HasText("Lyrics failed to load") || !tt.HasText("spotify 502: lyrics are unavailable right now") {
		t.Errorf("after a failure, texts %q", tt.Texts())
	}
	drain(calls)
	if err := tt.Click("Retry"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := next(t, calls); got != "lyrics" {
		t.Errorf("Retry called %q", got)
	}
}

// The close button closes the page, and the shell draws the BackBar again.
func TestLyricsClose(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	openLyrics(t, tt)
	if err := tt.Click("Close lyrics"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if s.lyricsOpen {
		t.Error("the close button left the lyrics up")
	}
	if !tt.HasText("Library") {
		t.Errorf("the page didn't come back: %q", tt.Texts())
	}
}

// drain empties the calls the fixture has recorded so far.
func drain(calls chan string) {
	for {
		select {
		case <-calls:
		default:
			return
		}
	}
}

// TestLyricsScreenshots writes the page at the widths the layout changes at.
func TestLyricsScreenshots(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{1600, 900}, {1100, 760}, {800, 700}, {622, 685}, {420, 760}} {
		s, tt, _ := newTestShell(t, sz.w, sz.h, false)
		// Below md the mic moves into the bar's More sheet; the toggle it
		// sets is the same one.
		edit(s, tt, func() { s.lyricsOpen = true })
		tt.Advance(time.Second)
		settle(tt)
		shot(t, tt, fmt.Sprintf("lyrics-%dx%d", sz.w, sz.h))
	}
	// The states, at one width each.
	s, tt, _ := newTestShell(t, 1100, 760, false)
	playing(s, tt, &fixtureSongs[0], 30_000)
	openLyrics(t, tt)
	settle(tt)
	shot(t, tt, "lyrics-unsynced")

	// Lyrics that can't be read put no card in the panel, so the view is
	// opened as it is when the song changes under it.
	s, tt, _ = newTestShell(t, 1100, 760, false)
	playing(s, tt, &fixtureSongs[5], 1_000)
	edit(s, tt, func() { s.lyricsOpen = true })
	settle(tt)
	shot(t, tt, "lyrics-error")

	s, tt, _ = newTestShell(t, 1100, 760, true)
	edit(s, tt, func() { s.lyricsOpen = true })
	settle(tt)
	shot(t, tt, "lyrics-idle")
}

// Lyrics opened from the Now playing panel go back to it when closed, by
// their X or by Escape; the page under them is as it was (aria.fm-0hrx.28).
func TestClosingLyricsBringsBackThePanelTheyCameFrom(t *testing.T) {
	for _, close := range []string{"x", "escape"} {
		t.Run(close, func(t *testing.T) {
			s, tt, _ := newTestShell(t, 1280, 800, false)
			page := s.nav.current().kind
			openLyrics(t, tt)
			if !s.lyricsOpen || s.openPanel() != "" {
				t.Fatalf("after Show lyrics: lyrics %v, panel %q", s.lyricsOpen, s.openPanel())
			}
			if close == "x" {
				if err := tt.Click("Close lyrics"); err != nil {
					t.Fatal(err)
				}
			} else {
				tt.Key(0, ui.KeyEscape)
			}
			arrive(tt)
			if s.lyricsOpen || s.openPanel() != panelNowPlaying || s.nav.current().kind != page {
				t.Errorf("after closing: lyrics %v, panel %q, page %q (was %q)", s.lyricsOpen, s.openPanel(), s.nav.current().kind, page)
			}
			if !tt.HasText("Close now playing") {
				t.Error("the Now playing panel is not drawn again")
			}
		})
	}
}
