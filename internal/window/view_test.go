package window

import (
	"aria.fm/app"
	"aria.fm/pkg/types"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"fmt"
	"testing"
	"time"
)

func TestShowsTheShell(t *testing.T) {
	_, tt, _ := newTestShell(t, 1280, 800, false)
	for _, want := range []string{"aria", "Library", "Search", "Liked Songs · 412 tracks", "SONGS", "Neon Grave"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
	if got := barTime(tt); got != "2:30 / 3:40" {
		t.Errorf("readout %q among %q", got, tt.Texts())
	}
}

func TestClockMovesWhilePlaying(t *testing.T) {
	_, tt, _ := newTestShell(t, 1280, 800, false)
	tt.Advance(5 * time.Second)
	tt.Frame()
	if barTime(tt) != "2:35 / 3:40" {
		t.Errorf("five seconds on, texts %q", tt.Texts())
	}
}

func TestPauseAndLike(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	if err := tt.Click("Pause"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "pause" || s.st.playing {
		t.Errorf("after Pause: call %q, playing %v", got, s.st.playing)
	}
	// Paused, the clock holds still and the window asks for no frames.
	tt.Advance(5 * time.Second)
	if barTime(tt) != "2:30 / 3:40" || tt.FrameRequested() {
		t.Errorf("paused five seconds: texts %q, frame pending %v", tt.Texts(), tt.FrameRequested())
	}
	// The first heart is the first row's: Sleeptalk.
	if err := tt.Click("Remove from Liked Songs"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "unlike" {
		t.Errorf("after unliking: call %q", got)
	}
	settle(tt)
	if saved, _ := s.isSaved(libTrack, fixtureSongs[0].ID); saved {
		t.Error("still saved after unliking")
	}
}

// Idle, the bar is the 40px strip: the label, the queue and the volume.
func TestIdleStrip(t *testing.T) {
	_, tt, _ := newTestShell(t, 1280, 800, true)
	if !tt.HasText("Nothing playing") {
		t.Errorf("idle, texts %q", tt.Texts())
	}
	if _, ok := tt.Find("Pause"); ok {
		t.Error("idle strip shows the transport")
	}
}

// Below xs the sidebar is gone and the BackBar's hamburger opens it.
func TestNarrowDrawer(t *testing.T) {
	_, tt, _ := newTestShell(t, 420, 760, false)
	if tt.HasText("sign out") {
		t.Error("sidebar docked below xs")
	}
	if err := tt.Click("Open navigation"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("sign out") {
		t.Errorf("drawer didn't open: %q", tt.Texts())
	}
	shot(t, tt, "drawer-420")
	// Full height over the content row: its footer at the bottom, just
	// above the bar, which the drawer leaves uncovered and live.
	out, _ := tt.Find("Sign out")
	bar, _ := tt.Find("Pause")
	if gap := bar.Y - (out.Y + out.H); gap < 0 || gap > 120 {
		t.Errorf("drawer footer sits %v above the bar's controls; the drawer should run the content row's full height", gap)
	}
	if err := tt.Click("Pause"); err != nil {
		t.Errorf("the bar under an open drawer: %v", err)
	}
}

// An artist's name is a link to the artist; Back returns.
func TestArtistLinkNavigates(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	if err := tt.Click("Neon Grave"); err != nil { // the title links to its album
		t.Fatal(err)
	}
	settle(tt)
	if r := s.nav.current(); r.kind != "album" || r.id != "al-2" {
		t.Fatalf("title went to %+v", r)
	}
	if err := tt.Click("Back"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("Dayseeker"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if r := s.nav.current(); r.kind != "artist" || r.id != "ar-dayseeker" {
		t.Fatalf("artist went to %+v", r)
	}
}

// Right-clicking a row opens the track menu; its items act.
func TestTrackMenu(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	if err := tt.RightClick("Neon Grave"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	shot(t, tt, "menu-1280")
	for _, want := range []string{"Remove from Liked Songs", "Add to playlist", "Add to queue", "Start radio", "Go to radio", "Go to artist", "Go to album", "Copy link to song"} {
		if !tt.HasText(want) {
			t.Errorf("menu lacks %q: %q", want, tt.Texts())
		}
	}
	// Start radio is the menu's alone ("Add to queue" is every row's too).
	// The pointer rests on the row's title link, which warms its album.
	drain(calls)
	if err := tt.Click("Start radio"); err != nil {
		t.Fatal(err)
	}
	if got := next(t, calls); got != "radio" {
		t.Errorf("Start radio called %q", got)
	}
	settle(tt)
	if s.menu.open || !tt.HasText("Starting radio…") {
		t.Errorf("after Start radio: menu open %v, texts %q", s.menu.open, tt.Texts())
	}
}

// TestScreenshots writes frames at the widths the layout changes at into
// $ARIA_SHOTS, for looking at.
func TestScreenshots(t *testing.T) {
	for _, sz := range []struct {
		w, h int
		idle bool
	}{{1600, 900, false}, {1100, 760, false}, {800, 700, false}, {622, 685, true}, {622, 685, false}, {420, 760, false}} {
		_, tt, _ := newTestShell(t, sz.w, sz.h, sz.idle)
		tt.Advance(time.Second)
		name := fmt.Sprintf("%dx%d", sz.w, sz.h)
		if sz.idle {
			name += "-idle"
		}
		shot(t, tt, name)
	}
}

// Buttons and links keep the arrow, as Tailwind v4's preflight leaves a
// <button>; only what the 0.8.x app gives cursor-pointer (a playable row,
// an album card, a palette row, the sliders) shows the hand.
func TestCursorStaysOnButtons(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "album", id: "al-1"})
	settle(tt)
	at := func(label string) style.CursorShape {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q among %q", label, tt.Texts())
		}
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Frame()
		return tt.Cursor()
	}
	for _, label := range []string{"Back", "Pause", "Next", "Library", "Collapse sidebar", "Toggle queue", "Dayseeker"} {
		if got := at(label); got == style.CursorPointer {
			t.Errorf("%s shows the hand; buttons keep the arrow", label)
		}
	}
	s.nav.back()
	settle(tt)
	r, _ := tt.Find("Sleeptalk")
	tt.MoveTo(ui.Point{X: r.X + r.W - 20, Y: r.Y + r.H/2}) // the row's duration, not its title link
	tt.Frame()
	if tt.Cursor() != style.CursorPointer {
		t.Errorf("a playable row: cursor %v, want the hand (cursor-pointer)", tt.Cursor())
	}
}

// A click on the seek line seeks once, however long the button is held:
// the 0.8.x app's bar commits on pointerup. Each frame of a held press used to send
// its own Seek, and librespot restarted the same spot over and over.
func TestSeekClickSeeksOnce(t *testing.T) {
	_, tt, calls := newTestShell(t, 1280, 800, false)
	r, ok := tt.Find("Seek")
	if !ok {
		t.Fatalf("no seek line: %q", tt.Texts())
	}
	x, y := r.X+r.W*0.25, r.Y+r.H/2
	tt.Press(ui.Point{X: x, Y: y}, 0)
	for range 12 { // a click held for a moment, the clock running under it
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	tt.Release(ui.Point{X: x, Y: y})
	settle(tt)
	seeks := 0
	for {
		select {
		case c := <-calls:
			if c == "seek" {
				seeks++
			}
			continue
		case <-time.After(100 * time.Millisecond):
		}
		break
	}
	if seeks != 1 {
		t.Errorf("one click on the seek line sent %d seeks, want 1", seeks)
	}
}

// Space is the transport's after a click anywhere: on the seek line, which
// must not keep the focus, and on a button, which must not be clicked
// again by it. Typed into the filter, it is a space.
func TestSpacePausesWhateverWasClicked(t *testing.T) {
	expectPause := func(t *testing.T, s *Shell, tt *ui.Tester, calls chan string, what string) {
		t.Helper()
		tt.Key(0, ui.KeySpace)
		settle(tt)
		if s.st.playing {
			t.Errorf("Space after clicking %s didn't pause", what)
		}
		for {
			select {
			case c := <-calls:
				if c != "pause" && c != "seek" {
					t.Errorf("Space after clicking %s also did %q", what, c)
				}
				continue
			case <-time.After(50 * time.Millisecond):
			}
			break
		}
	}

	t.Run("seek line", func(t *testing.T) {
		s, tt, calls := newTestShell(t, 1280, 800, false)
		r, _ := tt.Find("Seek")
		tt.ClickAt(ui.Point{X: r.X + r.W*0.4, Y: r.Y + r.H/2})
		settle(tt)
		if tt.Focused("Seek") {
			t.Error("a click left the seek line holding the focus")
		}
		expectPause(t, s, tt, calls, "the seek line")
	})

	t.Run("a button", func(t *testing.T) {
		s, tt, calls := newTestShell(t, 1280, 800, false)
		if err := tt.Click("Shuffle"); err != nil { // the Library's, a plain button
			t.Fatal(err)
		}
		settle(tt)
		for len(calls) > 0 {
			<-calls
		}
		expectPause(t, s, tt, calls, "Shuffle")
	})

	t.Run("typing in the filter", func(t *testing.T) {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		if err := tt.Click("Filter library"); err != nil {
			t.Fatal(err)
		}
		tt.Type("pale moon")
		settle(tt)
		if s.songs.filter != "pale moon" || !s.st.playing {
			t.Errorf("typing a space in the filter: filter %q, playing %v", s.songs.filter, s.st.playing)
		}
	})
}

// Below md the sidebar starts as a rail, and its expand button shows the
// labels anyway: over the page, as the drawer, since beside it they would
// leave the page too little room (aria.fm-0hrx.33). It used to be forced
// to a rail there, the button a dead control.
func TestRailExpandsBelowMd(t *testing.T) {
	_, tt, _ := newTestShell(t, 700, 800, false)
	if tt.HasText("sign out") {
		t.Fatal("below md the sidebar should start as a rail")
	}
	if err := tt.Click("Expand sidebar"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("sign out") {
		t.Errorf("Expand sidebar did nothing below md: %q", tt.Texts())
	}
	if err := tt.Click("Close navigation"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("sign out") {
		t.Error("Close navigation left the labels up")
	}
}

// librespot's pause is the truth at once; the Web API's polls keep saying
// playing for a couple of seconds after, and must not flip the bar back
// (App.tsx's player-event authority window). Past the window, a poll
// stands again.
func TestPauseHoldsAgainstStalePolls(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	e := &emitter{update: func(fn func()) { testUpdates <- fn }, s: s}
	stale := func() *types.PlaybackState {
		return &types.PlaybackState{Item: &fixtureSongs[3], IsPlaying: true, ProgressMs: 152_000, RepeatState: "off"}
	}
	e.Emit(app.WireEvent("player:paused", nil))
	settle(tt)
	e.Emit(app.WireEvent("playback:state", stale())) // the poll that still says playing
	settle(tt)
	if s.st.playing || !tt.HasText("Resume") {
		t.Errorf("a stale poll flipped the bar back to playing: playing %v", s.st.playing)
	}
	// After the window, the poll is the truth again.
	s.st.apply(stale(), s.st.lastPlayerEvent.Add(playerAuthority+time.Second))
	if !s.st.playing {
		t.Error("past the window, a poll should stand")
	}
}

// A track's artists read "Ninth Key, Ekoh, Lø Spirit": a comma and a space
// between names. A text element's trailing space takes no width, which ran
// them together as "Ninth Key'Ekoh".
func TestArtistNamesAreSpaced(t *testing.T) {
	s, tt, _ := newTestShell(t, 900, 300, true)
	tr := fixtureSongs[0]
	tr.Name = "DARK TIME SUNSHINE"
	tr.Artists = []types.Artist{{ID: "a1", Name: "Ninth Key"}, {ID: "a2", Name: "Ekoh"}, {ID: "a3", Name: "Lø Spirit"}}
	s.songs.tracks = []types.Track{tr}
	settle(tt)
	shot(t, tt, "artists-comma")
	a, _ := tt.Find("Ninth Key")
	b, _ := tt.Find("Ekoh")
	// A comma and a space at 12px are 5.3 DIPs, 4.9 in the body's tracking
	// (0.16 off each); a comma alone, 2.
	if gap := b.X - (a.X + a.W); gap < 4 {
		t.Errorf("%.1f DIPs between two artists: the comma's space is missing", gap)
	}
}

// show and episode have no page yet: App.tsx's DetailPlaceholder, word for
// word.
func TestDetailPlaceholder(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "show", id: "sh-1"})
	settle(tt)
	for _, want := range []string{"SHOW", "Coming soon", "id: sh-1", "This show page lands in a follow-up. Press Esc or Alt+← to go back."} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
}

// Below xs the back bar's menu button is "Open navigation" to assistive
// technology and "Navigation" as its tooltip, as BackBar's aria-label and
// title.
func TestOpenNavigationLabel(t *testing.T) {
	_, tt, _ := newTestShell(t, 420, 760, false)
	if _, ok := tt.Find("Open navigation"); !ok {
		t.Errorf("no Open navigation: %q", tt.Texts())
	}
}

// TrackRow's title link is sized to its text, NOT block: its tooltip sits
// over the title, not the middle of the row, and the space beside a short
// title still plays the row. (The row is labeled with the title too, so the
// link's box can't be read by name: the click says where it ends.)
func TestRowTitleHugsItsText(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	row, ok := tt.Find("Sleeptalk")
	if !ok {
		t.Fatal("no Sleeptalk row")
	}
	drain(calls)
	// The title's line, well right of "Sleeptalk" but inside its column.
	tt.ClickAt(ui.Point{X: row.X + 0.35*row.W, Y: row.Y + 16})
	settle(tt)
	if r := s.nav.current(); r.kind == "album" {
		t.Fatal("a click beside the title opened the album instead of playing the row")
	}
	if got := takeCalls(tt, calls); !hasCall(got, "play-library") && !hasCall(got, "play") {
		t.Errorf("a click beside the title didn't play the row: %q", got)
	}
}
