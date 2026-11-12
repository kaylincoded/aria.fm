package settings

import (
	"reflect"
	"testing"
)

// Get said "callers cannot mutate" and handed out the store's own array of
// EQ gains: a caller that wrote a band into what it got changed the store
// with no save, and the next save of anything else put it in the file
// (aria.fm-i24e.33). Update closed its side of this in aria.fm-i24e.21.

func TestGetHandsOutNothingOfTheStores(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(s *Settings) {
		s.Audio.EQ = EQSettings{Enabled: true, Preset: "custom", Gains: []float64{1, 2, 3, 0, 0, 0, 0, 0, 0, 0}}
	}); err != nil {
		t.Fatal(err)
	}
	want := []float64{1, 2, 3, 0, 0, 0, 0, 0, 0, 0}

	got := s.Get()
	got.Audio.EQ.Gains[0] = 9
	if again := s.Get().Audio.EQ.Gains; !reflect.DeepEqual(again, want) {
		t.Errorf("writing into what Get returned changed the store: gains %v, want %v", again, want)
	}

	// The next save of something else must not carry it into the file.
	if err := s.Update(func(s *Settings) { s.UI.HotkeyHints = "always" }); err != nil {
		t.Fatal(err)
	}
	re, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if onDisk := re.Get().Audio.EQ.Gains; !reflect.DeepEqual(onDisk, want) {
		t.Errorf("a later save wrote what a caller did to its copy: gains %v, want %v", onDisk, want)
	}
}

// The other way in: the slice a caller hands Update stays the caller's, so
// the store must not keep that array either.
func TestUpdateKeepsNothingOfTheCallers(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mine := []float64{1, 2, 3, 0, 0, 0, 0, 0, 0, 0}
	if err := s.Update(func(s *Settings) { s.Audio.EQ.Gains = mine }); err != nil {
		t.Fatal(err)
	}
	mine[1] = 7
	if got := s.Get().Audio.EQ.Gains[1]; got != 2 {
		t.Errorf("writing into the slice Update was given changed the store: band 1 is %v, want 2", got)
	}
}
