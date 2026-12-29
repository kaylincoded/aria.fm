package window

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// Continue listening is the Podcasts tab's first section, and can come in
// once the rest is on screen: the list keeps the row at its top where it
// is, so the section came in above the view (aria.fm-0noz).

// onTop fails unless head and the tab's first episode are in view at the
// top, over the podcasts followed.
func onTop(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	head, ok := tt.Find("Continue listening")
	tabs := place(t, tt, "Filter library")
	if !ok || head.Y < tabs.Y+tabs.H-4 {
		t.Fatalf("Continue listening is at %+v (%v), out of view above the list", head, ok)
	}
	if row, below := place(t, tt, name), place(t, tt, "Following"); row.Y < head.Y || below.Y < row.Y {
		t.Errorf("heading at %v, episode at %v, Following at %v", head.Y, row.Y, below.Y)
	}
}

func TestContinueListeningShowsWhenItComesLast(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 700, false)
	gate := make(chan struct{})
	s.b.(*fixture).holdUnderWay = gate
	poke(s, func() { s.nav.reset("library") })
	settle(tt)
	tap(t, tt, "Podcasts")
	settle(tt)
	shot(t, tt, "late-before")
	openGate(gate)
	settle(tt)
	shot(t, tt, "late-after")
	onTop(t, tt, "Who Moved the Moon (Ep. 123)")
}

// The first episode ever started, with the tab open at its top.
func TestContinueListeningShowsAsAnEpisodeStarts(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 700, false)
	poke(s, func() { s.nav.reset("library") })
	settle(tt)
	tap(t, tt, "Podcasts")
	settle(tt)
	es, _ := s.episodesUnderWay()
	poke(s, func() { s.clearProgress(&es[0]) })
	settle(tt)
	e := fixtureEpisode(fixtureShow("sh-lamp"), 0)
	e.Show = fixtureShow("sh-lamp")
	tr := e.Track()
	poke(s, func() { s.st.apply(&types.PlaybackState{Item: &tr, ProgressMs: 60_000, IsPlaying: true}, s.now) })
	settle(tt)
	shot(t, tt, "late-started")
	onTop(t, tt, e.Name)
}

// Scrolled down, the list keeps what is in view as the section comes in.
func TestContinueListeningLeavesAScrolledTabInPlace(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 500, false)
	gate := make(chan struct{})
	s.b.(*fixture).holdUnderWay = gate
	poke(s, func() { s.nav.reset("library") })
	settle(tt)
	tap(t, tt, "Podcasts")
	settle(tt)
	s.tabList("podcasts").ScrollTo(0, 200)
	settle(tt)
	was := place(t, tt, "Saved episodes")
	openGate(gate)
	settle(tt)
	if now := place(t, tt, "Saved episodes"); now.Y < was.Y-1 || now.Y > was.Y+1 {
		t.Errorf("Saved episodes moved from %v to %v", was.Y, now.Y)
	}
}

// A song liked with Liked Songs at its top shows there.
func TestASongLikedShowsAtTheTopOfLikedSongs(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 500, false)
	poke(s, func() { s.nav.reset("library") })
	settle(tt)
	set := func(names ...string) {
		p := &types.SavedTracksPage{Total: 40}
		for _, n := range names {
			tr := fixtureTrack(n, "Album", 180_000, 1)
			tr.ID, tr.URI = n, "track:"+n
			p.Items = append(p.Items, types.SavedTrack{Track: tr})
		}
		p.Total = len(p.Items)
		poke(s, func() { s.setLikedSongs(p) })
		settle(tt)
	}
	var old []string
	for i := range 40 {
		old = append(old, "Old "+itoa(i))
	}
	set(old...)
	first := place(t, tt, "Old 0")
	set(append([]string{"Just liked"}, old...)...)
	if r, ok := tt.Find("Just liked"); !ok || r.Y < first.Y-1 {
		t.Errorf("the song just liked is at %+v (%v), above where the list starts (%v)", r, ok, first.Y)
	}
}

// An album saved with the Albums tab at its top shows there, though its row
// of cards is another one now.
func TestAnAlbumSavedShowsAtTheTopOfAlbums(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 500, false)
	poke(s, func() { s.nav.reset("library") })
	settle(tt)
	tap(t, tt, "Albums")
	settle(tt)
	all, _ := peek[[]types.Album](s, "user:albums")
	// Enough of them to scroll.
	for i := range 40 {
		all = append(all, types.Album{ID: "old-" + itoa(i), Name: "Old album " + itoa(i), URI: "spotify:album:old-" + itoa(i)})
	}
	poke(s, func() { s.cache["user:albums"].v = all })
	settle(tt)
	first := place(t, tt, all[0].Name)
	next := []types.Album{}
	for i := range s.pageColumns() {
		next = append(next, types.Album{ID: "new-" + itoa(i), Name: "New album " + itoa(i), URI: "spotify:album:new-" + itoa(i)})
	}
	poke(s, func() { s.cache["user:albums"].v = append(next, all...) })
	settle(tt)
	if r, ok := tt.Find("New album 0"); !ok || r.Y < first.Y-1 {
		t.Errorf("the album just saved is at %+v (%v), above where the grid starts (%v)", r, ok, first.Y)
	}
}

// The Podcasts tab's lists are in hand before the tab is opened.
func TestThePodcastsTabIsReadBeforeItIsOpened(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 700, false)
	poke(s, func() { s.nav.reset("library") })
	settle(tt)
	if at := s.libTab(); at == "podcasts" {
		t.Fatal("setup: the tab is open")
	}
	for _, key := range []string{underWayKey, savedEpisodesKey} {
		if e := s.cache[key]; e == nil || !e.done {
			t.Errorf("%s is not read until the tab opens", key)
		}
	}
}
