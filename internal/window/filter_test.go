package window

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
		t.Errorf("\"/\" focused the filter without selecting its text: typing gave %q, the 0.8.x app gives \"x\"", s.songs.filter)
	}
}

// normQuery drops the combining marks the 0.8.x app's does and no others:
// lib/libraryFilter.tsx:28-33 is toLowerCase, NFD, then a strip of U+0300
// to U+036F. Marks outside that block carry meaning in their scripts and
// stay, so Japanese, Hindi and Hebrew don't match more loosely here than
// there (aria.fm-i24e.19.49).
func TestFilterFoldsOnlyTheWebsMarks(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		// Kept, in the decomposed form NFD leaves them in.
		{"がぎぐ", "がぎぐ"},      // dakuten, U+3099
		{"パン", "パン"},          // handakuten, U+309A
		{"हिंदी", "हिंदी"},     // anusvara, U+0902
		{"שָׁלוֹם", "שָׁלוֹם"}, // Hebrew points, U+05B8 and on
		// Dropped: the Latin block's marks, precomposed or not.
		{"Beyoncé", "beyonce"},
		{"Björk", "bjork"},
		{"Lø Spirit", "lo spirit"},
		{"Straße", "strasse"},
	} {
		if got := normQuery(c.in); got != c.want {
			t.Errorf("normQuery(%q) = %q (%+q), the 0.8.x app gives %q (%+q)", c.in, got, got, c.want, c.want)
		}
	}
	if has("ばなな", normQuery("はなな")) {
		t.Error("a typed \"はなな\" matches \"ばなな\": the filter drops Japanese voicing marks, which the 0.8.x app's does not")
	}
	if !has("ばなな", normQuery("ばな")) {
		t.Error("a typed \"ばな\" doesn't match \"ばなな\"")
	}
	// The emphasized run is still cut on the source's own runes.
	if i, j := foldIndex("東京ばなな", normQuery("ばな")); i != 6 || j != 12 {
		t.Errorf("foldIndex found \"ばな\" in \"東京ばなな\" at %d to %d, want 6 to 12", i, j)
	}
	if i, j := foldIndex("Beyoncé Live", normQuery("ce l")); i != 5 || j != 10 {
		t.Errorf("foldIndex found \"ce l\" in \"Beyoncé Live\" at %d to %d, want 5 to 10", i, j)
	}
}
