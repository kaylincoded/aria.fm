package window

import (
	"testing"
	"time"

	"aria.fm/pkg/types"
)

// A saved-state check that fails (aria.fm-i24e.19.3). LikeButton asks once
// per mount and lib/librarySet leaves a failed batch unknown for the next
// mount; likeButton asks on every frame, and the frame a failure drew asked
// again, about every 50ms for as long as a heart was on screen. Each test
// counts the calls.

// An album page whose hearts are unknown, with the check failing: one
// CheckSavedTracks for the page however long it is left open, and one more
// when it is opened again.
func TestFailedSavedCheckIsAskedOncePerMount(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, true, nil)
	b.fail(true, "CheckSavedTracks")
	s.navigate(route{kind: "album", id: "al-0"})
	alive(tt, 2*time.Second)
	if n := b.count("CheckSavedTracks"); n != 1 {
		t.Fatalf("a failing CheckSavedTracks was sent %d times in 2s of an untouched album page, want 1", n)
	}
	a, done, _ := load(s, "album:al-0", func(b Backend) (*types.Album, error) { return b.GetAlbum("al-0") })
	if !done || a == nil || a.Tracks == nil || len(a.Tracks.Items) == 0 {
		t.Fatal("the album didn't load")
	}
	// A track of the album that Liked Songs hasn't already proved saved.
	id := ""
	for _, it := range a.Tracks.Items {
		if _, known := s.isSaved(libTrack, it.ID); !known {
			id = it.ID
			break
		}
	}
	if id == "" {
		t.Fatal("a failed check left every track known")
	}
	// The next mount asks again, and now gets its answer.
	b.fail(false, "CheckSavedTracks")
	s.nav.back()
	settle(tt)
	s.navigate(route{kind: "album", id: "al-0"})
	settle(tt)
	if n := b.count("CheckSavedTracks"); n != 2 {
		t.Errorf("opening the page again made %d checks in all, want 2", n)
	}
	if _, known := s.isSaved(libTrack, id); !known {
		t.Error("the tracks are still unknown after the backend recovered and the page was opened again")
	}
}

// The now-playing bar has a heart, so one unknown playing track was enough.
func TestFailedSavedCheckOfThePlayingTrackIsAskedOnce(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, false, nil)
	b.fail(true, "CheckSavedTracks")
	// Search has no rows: the bar's heart is the only one asking.
	s.nav.reset("search")
	settle(tt)
	s.invalidateSaved(libTrack, s.st.track.ID)
	alive(tt, time.Second)
	if n := b.count("CheckSavedTracks"); n != 1 {
		t.Fatalf("the bar's heart sent a failing check %d times in a second, want 1", n)
	}
}

// An answer shorter than the question: flushTrackChecks reads the missing
// ones as not saved (!!res[idx]). Left unknown they were asked about again
// on every frame, the same loop with no error.
func TestShortSavedCheckAnswerIsNotAskedAgain(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, true, func(b *flaky) {
		b.checks = func(ids []string) ([]bool, error) { return []bool{true}, nil }
	})
	s.navigate(route{kind: "album", id: "al-0"})
	// The answer in hand first, then the second in which it must not be
	// asked for again: under the race detector the question only goes out
	// about a second after the page opens (aria.fm-i24e.26).
	for deadline := time.Now().Add(30 * time.Second); b.count("CheckSavedTracks") == 0 || len(s.lib.inflight[libTrack]) > 0; {
		if time.Now().After(deadline) {
			t.Fatal("the saved check never came back")
		}
		settle(tt)
	}
	alive(tt, time.Second)
	if n := b.count("CheckSavedTracks"); n != 1 {
		t.Fatalf("a short answer was asked for %d times in a second, want 1", n)
	}
	a, _, _ := load(s, "album:al-0", func(b Backend) (*types.Album, error) { return b.GetAlbum("al-0") })
	items := a.Tracks.Items
	if saved, known := s.isSaved(libTrack, items[0].ID); !known || !saved {
		t.Errorf("the track the answer covered: saved=%v known=%v", saved, known)
	}
	if saved, known := s.isSaved(libTrack, items[len(items)-1].ID); !known || saved {
		t.Errorf("a track the answer left out: saved=%v known=%v, want known and not saved", saved, known)
	}
}

// The albums, artists and playlists a menu asks about: asked on every
// frame, as a menu rebuilt while it is open asks, a failing check is still
// one request, and a later mount asks again.
func TestFailedSavedAlbumCheckIsAskedOncePerMount(t *testing.T) {
	RegisterFonts()
	discardUpdates()
	b := &flaky{fixture: newFixture(), down: map[string]bool{"CheckSavedAlbums": true}, n: map[string]int{}}
	newFlight()
	s := newShell(b, func(fn func()) { testUpdates <- fn })
	testShell = s
	settlesFor(t)
	open := true
	tt := newAskingTester(s, func() {
		if open {
			defer s.asking("menu")()
			s.ensureKnown(libAlbum, "al-0")
		}
	})
	alive(tt, time.Second)
	if n := b.count("CheckSavedAlbums"); n != 1 {
		t.Fatalf("a failing CheckSavedAlbums was sent %d times in a second, want 1", n)
	}
	open = false
	frames(tt, 3)
	open = true
	settle(tt)
	if n := b.count("CheckSavedAlbums"); n != 2 {
		t.Errorf("the next mount made %d checks in all, want 2", n)
	}
}

// A check that fails tells the library set's readers nothing, as
// lib/librarySet notifies on a change only. An open context menu builds
// itself again when the set's revision moves; moved by a failure, that
// rebuild asked again for what had just failed, and with the window drawing
// frames in between each rebuild read as a new mount.
func TestFailedSavedCheckMovesNoRevision(t *testing.T) {
	s, tt, b := newFlakyShell(t, 1280, 800, true, nil)
	b.fail(true, "CheckSavedTracks", "CheckSavedAlbums")
	s.navigate(route{kind: "album", id: "al-0"})
	settle(tt)
	if b.count("CheckSavedTracks") != 1 {
		t.Fatalf("%d track checks", b.count("CheckSavedTracks"))
	}
	rev := s.lib.rev
	s.ensureKnown(libAlbum, "al-0")
	settle(tt)
	s.invalidateSaved(libTrack, "never-asked") // moves rev by one, on purpose
	s.ensureKnown(libTrack, "never-asked")
	alive(tt, 300*time.Millisecond)
	if got := s.lib.rev - rev; got != 1 {
		t.Errorf("two failed checks moved the library set's revision by %d beyond the one change made", got-1)
	}
	if n := b.count("CheckSavedAlbums"); n != 1 {
		t.Errorf("%d album checks, want 1", n)
	}
}
