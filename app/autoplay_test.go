package app

import (
	"context"
	"reflect"
	"testing"

	"aria.fm/pkg/types"
)

// What autoplay tells the window (aria.fm-0hrx.20): that the songs playing
// were picked to follow a list that ran out, and the name of that list.

// autoplayApp is a session whose album has just run out with two picks
// queued behind it.
func autoplayApp(t *testing.T) (*App, *fakeAPI, *recorder) {
	t.Helper()
	return autoplayAppWith(t, &radioPlayer{})
}

// autoplayAppWith is autoplayApp over the player p, for a test that
// changes what p answers.
func autoplayAppWith(t *testing.T, p *radioPlayer) (*App, *fakeAPI, *recorder) {
	t.Helper()
	f := newFakeAPI().
		returns("GetQueue", &types.Queue{Queue: []types.Track{{URI: "svc:track:p1"}, {URI: "svc:track:p2"}}}).
		returns("GetAlbum", &types.Album{ID: "al1", Name: "Dark Sun"})
	a, rec := radioApp(t, f, p)
	a.lastState = &types.PlaybackState{Context: &types.PlaybackContext{URI: "svc:album:al1"}}
	return a, f, rec
}

// since is the events rec has taken from the nth on.
func since(rec *recorder, n int) []string { return append([]string(nil), rec.events[n:]...) }

// Autoplay carrying on says so at once, and says what it is based on when
// the name has been looked up: the songs do not wait on the name.
func TestAutoplayNamesWhatItIsBasedOn(t *testing.T) {
	a, f, rec := autoplayApp(t)
	if on, _ := a.ActiveAutoplay(); on {
		t.Fatal("autoplay before any list ran out")
	}
	a.continueWithAutoplay()

	if got := playsAfter(f, 0); len(got) != 1 || len(got[0].URIs) != 2 {
		t.Fatalf("played %+v, want the two picks once", got)
	}
	want := []any{AutoplayStarted{Seed: "svc:album:al1"}, AutoplayStarted{Seed: "svc:album:al1", Name: "Dark Sun"}}
	if !reflect.DeepEqual(rec.data, want) {
		t.Fatalf("announced %#v, want %#v", rec.data, want)
	}
	if on, name := a.ActiveAutoplay(); !on || name != "Dark Sun" {
		t.Errorf("ActiveAutoplay = %v, %q", on, name)
	}
	// The play is asked for before the name is: the lookup is after it in
	// the log.
	log := f.log()
	play, album := -1, -1
	for i, call := range log {
		switch {
		case play < 0 && len(call) >= 5 && call[:5] == "Play(":
			play = i
		case album < 0 && len(call) >= 9 && call[:9] == "GetAlbum(":
			album = i
		}
	}
	if play < 0 || album < play {
		t.Errorf("the name was looked up before the songs were asked for: %v", log)
	}
}

// A batch that follows one of autoplay's own is the same autoplay: it is
// still based on the list it started from, not on its own last pick, and
// nothing is announced again.
func TestAFurtherBatchKeepsWhatAutoplayStartedFrom(t *testing.T) {
	a, _, rec := autoplayApp(t)
	a.continueWithAutoplay()
	n := len(rec.events)

	// The picks were a bare list: there is no context now, only the track
	// that stopped.
	a.lastState = &types.PlaybackState{}
	a.stoppedURI = "svc:track:p2"
	a.continueWithAutoplay()

	if got := since(rec, n); len(got) != 0 {
		t.Errorf("a further batch announced %v", got)
	}
	if on, name := a.ActiveAutoplay(); !on || name != "Dark Sun" {
		t.Errorf("ActiveAutoplay = %v, %q after a further batch", on, name)
	}
}

// A seed with no name to look up is autoplay all the same, announced once
// and without one.
func TestAutoplayFromWhatHasNoName(t *testing.T) {
	a, _, rec := autoplayApp(t)
	a.lastState = &types.PlaybackState{Context: &types.PlaybackContext{URI: "svc:show:s1"}}
	a.continueWithAutoplay()
	if want := []any{AutoplayStarted{Seed: "svc:show:s1"}}; !reflect.DeepEqual(rec.data, want) {
		t.Errorf("announced %#v, want %#v", rec.data, want)
	}
	if on, name := a.ActiveAutoplay(); !on || name != "" {
		t.Errorf("ActiveAutoplay = %v, %q", on, name)
	}
}

// Anything asked for ends autoplay's claim on what plays, as does playback
// ending here; each says so once.
func TestWhatEndsAutoplay(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(a *App, p *radioPlayer)
	}{
		{"a play", func(a *App, _ *radioPlayer) { _ = a.Play(types.PlayRequest{URIs: []string{"svc:track:x"}}) }},
		{"a play from Liked Songs", func(a *App, _ *radioPlayer) { _ = a.PlayFromLibrary("svc:track:x") }},
		{"Liked Songs shuffled", func(a *App, _ *radioPlayer) { _ = a.ShuffleLibrary() }},
		{"a station played", func(a *App, _ *radioPlayer) { _ = a.PlayStation("svc:artist:r1", []string{"svc:track:x"}) }},
		{"a radio started", func(a *App, p *radioPlayer) {
			p.ctxJSON = autoplayContext("", "svc:track:r1", "svc:track:r2")
			if err := a.StartRadio("svc:artist:r1"); err != nil {
				t.Fatalf("StartRadio: %v", err)
			}
		}},
		{"the list ending", func(a *App, _ *radioPlayer) { a.endList() }},
		{"playback going elsewhere", func(a *App, _ *radioPlayer) { a.blankPlayback() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &radioPlayer{}
			a, _, rec := autoplayAppWith(t, p)
			a.continueWithAutoplay()
			n := len(rec.events)
			tc.end(a, p)
			if on, name := a.ActiveAutoplay(); on || name != "" {
				t.Errorf("ActiveAutoplay = %v, %q afterwards", on, name)
			}
			stops := 0
			for _, ev := range since(rec, n) {
				if ev == "autoplay:stopped" {
					stops++
				}
			}
			if stops != 1 {
				t.Errorf("autoplay:stopped announced %d times in %v", stops, since(rec, n))
			}
		})
	}
	// With no autoplay to end, nothing is said.
	a, _, rec := autoplayApp(t)
	_ = a.Play(types.PlayRequest{URIs: []string{"svc:track:x"}})
	for _, ev := range rec.events {
		if ev == "autoplay:stopped" {
			t.Errorf("autoplay:stopped with no autoplay: %v", rec.events)
		}
	}
}

// renamingAPI plays something else while the album's name is being looked
// up.
type renamingAPI struct {
	*fakeAPI
	during func()
}

func (r *renamingAPI) GetAlbum(ctx context.Context, id string) (*types.Album, error) {
	r.during()
	return r.fakeAPI.GetAlbum(ctx, id)
}

// A name that comes back after autoplay gave way is not put on whatever
// plays now.
func TestALateNameIsNotPutOnWhatPlaysNow(t *testing.T) {
	a, f, rec := autoplayApp(t)
	a.api = &renamingAPI{fakeAPI: f, during: a.clearAutoplay}
	a.continueWithAutoplay()
	if want := []string{"autoplay:started", "autoplay:stopped"}; !reflect.DeepEqual(rec.events, want) {
		t.Errorf("announced %v, want %v", rec.events, want)
	}
	if on, name := a.ActiveAutoplay(); on || name != "" {
		t.Errorf("ActiveAutoplay = %v, %q", on, name)
	}
}

// The name of what a seed refers to, by its kind.
func TestSeedName(t *testing.T) {
	f := newFakeAPI().
		returns("GetTrack", &types.Track{Name: "A Track"}).
		returns("GetArtist", &types.Artist{Name: "An Artist"}).
		returns("GetAlbum", &types.Album{Name: "An Album"}).
		returns("GetPlaylist", &types.Playlist{Name: "A Playlist"})
	a, _ := radioApp(t, f, &radioPlayer{})
	for seed, want := range map[string]string{
		"svc:track:t1":           "A Track",
		"svc:artist:r1":          "An Artist",
		"svc:album:al1":          "An Album",
		"svc:playlist:pl1":       "A Playlist",
		"svc:user:u1:collection": "Liked Songs",
		"svc:show:s1":            "",
		"":                       "",
	} {
		if got := a.seedName(seed); got != want {
			t.Errorf("seedName(%q) = %q, want %q", seed, got, want)
		}
	}
	// A station's name is still its seed's with Radio after it, and Radio
	// alone for a seed with no name.
	if name, _ := a.stationMeta("svc:artist:r1"); name != "An Artist Radio" {
		t.Errorf("stationMeta = %q", name)
	}
	if name, _ := a.stationMeta("svc:show:s1"); name != "Radio" {
		t.Errorf("stationMeta of a seed with no name = %q", name)
	}
}
