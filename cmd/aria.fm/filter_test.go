package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// "/" focuses the Library filter and SELECTS its text, so typing replaces
// what was there: LibraryPage.tsx:228-229 is focus() then select()
// (aria.fm-i24e.19.49).
func TestSlashSelectsTheFilterText(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	typeFilter(t, tt, "ember")
	// Move the focus off the field without clearing it.
	if err := tt.Click("ALBUMS"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.Focused("Filter library") {
		t.Fatal("clicking a tab left the focus in the filter")
	}
	tt.Key(0, ui.KeySlash)
	settle(tt)
	if !tt.Focused("Filter library") {
		t.Fatal("\"/\" didn't focus the filter")
	}
	if s.songs.filter != "ember" {
		t.Fatalf("\"/\" changed the filter to %q", s.songs.filter)
	}
	tt.Type("x")
	settle(tt)
	if s.songs.filter != "x" {
		t.Errorf("\"/\" focused the filter without selecting its text: typing gave %q, the web gives \"x\"", s.songs.filter)
	}
}
