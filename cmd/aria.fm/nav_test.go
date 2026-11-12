package main

import "testing"

// Navigating to the page already in front stacks nothing: ten clicks on
// the playing track's artist while on that artist leave one Back, not ten.
// (lib/nav.tsx's navigate pushes unconditionally; its reset already has
// this guard, and navigate now does too.)
func TestNavigateToTheFrontPageIsANoOp(t *testing.T) {
	var n nav
	n.stack = []route{{kind: "library"}}
	for range 10 {
		n.navigate(route{kind: "artist", id: "ar-1"})
	}
	if len(n.stack) != 2 {
		t.Fatalf("stack %v: the same artist pushed %d times", n.stack, len(n.stack)-1)
	}
	gen := n.gen
	n.navigate(route{kind: "artist", id: "ar-1"})
	if n.gen != gen {
		t.Error("a no-op navigation still started a page transition")
	}
	// A different page still pushes, and the same page further down is fine.
	n.navigate(route{kind: "album", id: "al-1"})
	n.navigate(route{kind: "artist", id: "ar-1"})
	if len(n.stack) != 4 {
		t.Errorf("stack %v", n.stack)
	}
}

// The same album twice in the stack, as album → artist → that album makes
// it, is two pages: each keeps its own card and its own scroll handle.
// Sharing them panicked MyGo mid-build ("Handle bound to two controls in
// one build") and took playback down with the process.
func TestTheSameAlbumTwiceInTheStack(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.navigate(route{kind: "album", id: "al-2"})
	settle(tt)
	s.navigate(route{kind: "album", id: "al-1"})
	settle(tt)
	s.navigate(route{kind: "album", id: "al-2"})
	settle(tt)
	if got := len(s.nav.stack); got != 4 {
		t.Fatalf("stack %v", s.nav.stack)
	}
	front, first := s.nav.current(), s.nav.stack[1]
	if front.slot() == first.slot() {
		t.Fatalf("both copies hold slot %q", front.slot())
	}
	under := pageState(s, first, func() *albumState { return nil })
	over := pageState(s, front, func() *albumState { return nil })
	if under == nil || over == nil || under == over {
		t.Errorf("the two copies share their state: %p %p", under, over)
	}
	// Back to the first copy, which still draws.
	s.nav.back()
	settle(tt)
	s.nav.back()
	settle(tt)
	if s.nav.current().slot() != "album:al-2" || !tt.HasText("Dark Sun") {
		t.Errorf("back at %q, texts %q", s.nav.current().slot(), tt.Texts())
	}
}
