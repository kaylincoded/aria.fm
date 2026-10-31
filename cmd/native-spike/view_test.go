package main

import (
	"github.com/egoist/mygo/ui"

	"fmt"
	"testing"
	"time"
)

func TestShowsTheShell(t *testing.T) {
	_, tt, _ := newTestShell(t, 1280, 800, false)
	for _, want := range []string{"aria", "Library", "Search", "Liked Songs · 412 tracks", "SONGS", "Neon Grave", "2:30 / 3:40"} {
		if !tt.HasText(want) {
			t.Errorf("no %q among %q", want, tt.Texts())
		}
	}
}

func TestClockMovesWhilePlaying(t *testing.T) {
	_, tt, _ := newTestShell(t, 1280, 800, false)
	tt.Advance(5 * time.Second)
	tt.Frame()
	if !tt.HasText("2:35 / 3:40") {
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
	if !tt.HasText("2:30 / 3:40") || tt.FramePending() {
		t.Errorf("paused five seconds: texts %q, frame pending %v", tt.Texts(), tt.FramePending())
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
	if err := tt.Click("Navigation"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("sign out") {
		t.Errorf("drawer didn't open: %q", tt.Texts())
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
// $SPIKE_SHOTS, for looking at.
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
// <button>; only what the frontend gives cursor-pointer (a playable row,
// an album card, a palette row, the sliders) shows the hand.
func TestCursorStaysOnButtons(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "album", id: "al-1"})
	settle(tt)
	at := func(label string) ui.Cursor {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q among %q", label, tt.Texts())
		}
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		tt.Frame()
		return tt.Cursor()
	}
	for _, label := range []string{"Back", "Pause", "Next", "Library", "Collapse sidebar", "Toggle queue", "Dayseeker"} {
		if got := at(label); got == ui.CursorPointer {
			t.Errorf("%s shows the hand; buttons keep the arrow", label)
		}
	}
	s.nav.back()
	settle(tt)
	r, _ := tt.Find("Sleeptalk")
	tt.Move(r.X+r.W-20, r.Y+r.H/2) // the row's duration, not its title link
	tt.Frame()
	if tt.Cursor() != ui.CursorPointer {
		t.Errorf("a playable row: cursor %v, want the hand (cursor-pointer)", tt.Cursor())
	}
}

// A click on the seek line seeks once, however long the button is held:
// the web bar commits on pointerup. Each frame of a held press used to send
// its own Seek, and librespot restarted the same spot over and over.
func TestSeekClickSeeksOnce(t *testing.T) {
	_, tt, calls := newTestShell(t, 1280, 800, false)
	r, ok := tt.Find("Seek")
	if !ok {
		t.Fatalf("no seek line: %q", tt.Texts())
	}
	x, y := r.X+r.W*0.25, r.Y+r.H/2
	tt.Press(x, y)
	for range 12 { // a click held for a moment, the clock running under it
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	tt.Release(x, y)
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
