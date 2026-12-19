package window

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// NowPlayingBar.tsx:170 (aria.fm-i24e.19.18): with the compact bar's More
// sheet open, Escape closes only the sheet: its listener captures the key
// and stops it, as "without stopPropagation the global binding would also
// pop the nav stack".

func TestEscapeClosesTheMoreSheetOnly(t *testing.T) {
	s, tt, _ := newTestShell(t, 700, 800, false)
	s.navAlbum("al-1")
	retouch(s)
	settle(tt)
	if err := tt.Click("More controls"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !s.moreOpen {
		t.Fatal("the sheet didn't open")
	}
	shot(t, tt, "more-0-open")
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	shot(t, tt, "more-1-after-escape")
	if s.moreOpen {
		t.Errorf("Escape left the More sheet open")
	}
	if !s.nav.canBack() {
		t.Errorf("Escape popped the page from under the More sheet")
	}
	// The sheet gone, the next Escape is the page's again.
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.nav.canBack() {
		t.Errorf("with the sheet closed, Escape didn't pop the page")
	}
}

// The same with lyrics open under the sheet: lyrics stay.
func TestEscapeClosesTheMoreSheetOverLyrics(t *testing.T) {
	s, tt, _ := newTestShell(t, 700, 800, false)
	s.lyricsOpen = true
	retouch(s)
	s.moreOpen = true
	retouch(s)
	settle(tt)
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.moreOpen || !s.lyricsOpen {
		t.Errorf("Escape: sheet open %v, lyrics open %v; want the sheet closed and lyrics left", s.moreOpen, s.lyricsOpen)
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if s.lyricsOpen {
		t.Errorf("with the sheet closed, Escape didn't close lyrics")
	}
}
