package app

import (
	"testing"
	"time"
)

// aria.fm-0hrx.12: the crossfade setting, which songs fade into which, and
// the position of a song a crossfade starts early.

func TestCrossfadeIsStoredWithinZeroToTwelveSeconds(t *testing.T) {
	a, _ := liveApp(t)
	for _, s := range []int{6, 12, 0, 1} {
		if err := a.SetCrossfade(s); err != nil {
			t.Fatalf("SetCrossfade(%d): %v", s, err)
		}
		if got := a.settings.Get().Playback.Crossfade; got != s {
			t.Fatalf("stored %d, want %d", got, s)
		}
	}
	for _, s := range []int{-1, 13} {
		if err := a.SetCrossfade(s); err == nil {
			t.Errorf("a crossfade of %d s was taken", s)
		}
	}
	if got := a.settings.Get().Playback.Crossfade; got != 1 {
		t.Errorf("a refused length changed the stored one to %d", got)
	}
}

func TestTheNextSongFadesInOnlyFromAnotherAlbum(t *testing.T) {
	albums := map[string]string{"a1": "dark-sun", "a2": "dark-sun", "b1": "sleeptalk"}
	album := func(uri string) string { return albums[uri] }
	for _, c := range []struct {
		name     string
		repeat   string
		upcoming []string
		want     bool
	}{
		{"another album follows", "off", []string{"a2", "b1"}, true},
		{"the album goes on", "off", []string{"a1", "a2"}, false},
		{"nothing follows", "off", []string{"a1"}, false},
		{"nothing at all", "off", nil, false},
		{"the song repeats", "track", []string{"a2", "b1"}, false},
		{"the list repeats into another album", "context", []string{"b1", "a1"}, true},
		{"an album not known yet", "off", []string{"a1", "x9"}, true},
	} {
		if got := crossfadeNext(c.repeat, c.upcoming, album); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCrossfadeSaysWhyItCannotWork(t *testing.T) {
	for _, c := range []struct {
		own, marks, soloist bool
		want                string
	}{
		{true, true, false, ""},
		{false, false, false, "Crossfade needs this computer's own player."},
		{true, false, false, "Crossfade needs a newer version of aria.fm's player."},
		{true, true, true, "Crossfade doesn't work while Soloist plays."},
	} {
		if got := crossfadeNote(c.own, c.marks, c.soloist); got != c.want {
			t.Errorf("own %v, marks %v, Soloist %v: %q, want %q", c.own, c.marks, c.soloist, got, c.want)
		}
	}
	// A test app has no output of its own.
	if a, _ := liveApp(t); a.CrossfadeNote() == "" {
		t.Error("no output, and no note")
	}
}

// A song a crossfade starts is told about a second before it sounds; its
// position holds at the start until then, and runs from there.
func TestASongToldBeforeItSoundsHoldsItsPositionUntilThen(t *testing.T) {
	a, _ := liveApp(t)
	now := time.Unix(1000, 0)
	a.nowFn = func() time.Time { return now }
	a.noteLocalPositionAt(`{"track":"spotify:track:x","position_ms":"0"}`, true, 800*time.Millisecond)
	at := func(d time.Duration) int {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.localPos.resolve(now.Add(d))
	}
	if got := at(500 * time.Millisecond); got != 0 {
		t.Fatalf("before it sounds: %d ms, want 0", got)
	}
	if got := at(1800 * time.Millisecond); got != 1000 {
		t.Fatalf("a second after it sounds: %d ms, want 1000", got)
	}
}
