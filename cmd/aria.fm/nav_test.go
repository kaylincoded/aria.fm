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
