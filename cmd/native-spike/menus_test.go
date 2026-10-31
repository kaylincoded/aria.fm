package main

import (
	"testing"
)

// Two ways to queue a track, as in the TSX: a row's button and the palette
// go through App's handleAddToQueue (runQuiet: nothing said on success),
// the context menu's item through its own handler, which confirms.
func TestQueueingConfirmsOnlyFromTheMenu(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	s.addToQueue("spotify:track:x")
	if got := next(t, calls); got != "queue" {
		t.Fatalf("called %q", got)
	}
	settle(tt)
	if len(s.toasts.items) != 0 {
		t.Errorf("the row's queue toasted %q", s.toasts.items[0].msg)
	}
	for _, it := range s.trackMenu(s.st.track) {
		if it.label == "Add to queue" {
			it.onSelect()
		}
	}
	next(t, calls)
	settle(tt)
	if len(s.toasts.items) != 1 || s.toasts.items[0].msg != "Added to queue" {
		t.Errorf("the menu's queue: toasts %+v", s.toasts.items)
	}
}

// AlbumPage's own menu is built without navRadio, so it has no "Go to
// radio"; every other album menu has one.
func TestAlbumPageMenuHasNoGoToRadio(t *testing.T) {
	s, _, _ := newTestShell(t, 1280, 800, false)
	a := &s.st.track.Album
	has := func(items []menuItem) bool {
		for _, it := range items {
			if it.label == "Go to radio" {
				return true
			}
		}
		return false
	}
	if !has(s.albumMenu(a)) {
		t.Error("an album card's menu lacks Go to radio")
	}
	if has(s.albumPageMenu(a)) {
		t.Error("the album page's own menu offers Go to radio")
	}
}
