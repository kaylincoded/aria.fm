package window

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// Podcasts and episodes through the window (aria.fm-4ppe).

func spokenShell(t *testing.T, w, h int, r route) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := newTestShell(t, w, h, false)
	poke(s, func() { s.navigate(r) })
	settle(tt)
	return s, tt, calls
}

func wantTexts(t *testing.T, tt *ui.Tester, want ...string) {
	t.Helper()
	for _, w := range want {
		if !tt.HasText(w) {
			t.Errorf("no %q on screen; there is %q", w, tt.Texts())
		}
	}
}

func TestPodcastPage(t *testing.T) {
	s, tt, _ := spokenShell(t, 1280, 900, route{kind: "show", id: "sh-lamp"})
	shot(t, tt, "show-1280")
	wantTexts(t, tt, "PODCAST", "Lamplight Radio", "Harbor & Pine", "124 episodes", "Following", "EPISODES", "ABOUT", "Subscribers")
	tt.Click("About")
	settle(tt)
	shot(t, tt, "show-about-1280")
	wantTexts(t, tt, "Published by Harbor & Pine")
	if tt.HasText("Newest first") {
		t.Error("the About tab still has the episodes' tools")
	}
	tt.Click("Episodes")
	settle(tt)
	tt.Click("Newest first")
	settle(tt)
	shot(t, tt, "show-oldest")
	st := pageState(s, s.nav.current(), newShowState)
	if len(st.eps) == 0 || !strings.Contains(st.eps[0].Name, "(Ep. 1)") {
		t.Errorf("oldest first starts with %+v", st.eps[:min(1, len(st.eps))])
	}
}

func TestPodcastPageNarrow(t *testing.T) {
	_, tt, _ := spokenShell(t, 560, 900, route{kind: "show", id: "sh-lamp"})
	shot(t, tt, "show-560")
	wantTexts(t, tt, "Lamplight Radio", "Following")
}

func TestAPodcastWithNoNotesHasNoTabs(t *testing.T) {
	_, tt, _ := spokenShell(t, 1280, 800, route{kind: "show", id: "sh-bare"})
	shot(t, tt, "show-bare")
	if tt.HasText("ABOUT") {
		t.Error("a podcast that says nothing has an About tab")
	}
	wantTexts(t, tt, "Bare Feed", "1 episode")
}

func TestPodcastFilterReadsOn(t *testing.T) {
	s, tt, _ := spokenShell(t, 1280, 900, route{kind: "show", id: "sh-lamp"})
	st := pageState(s, s.nav.current(), newShowState)
	poke(s, func() { st.filter = "(Ep. 3)" })
	settle(tt)
	shot(t, tt, "show-filter")
	if len(st.eps) != fixtureShowTotal {
		t.Errorf("the filter looked through %d episodes of %d", len(st.eps), fixtureShowTotal)
	}
	wantTexts(t, tt, "(Ep. 3)")
	poke(s, func() { st.filter = "zzz" })
	settle(tt)
	wantTexts(t, tt, "No episodes for “zzz”")
}

func TestASubscribersEpisodeDoesNotPlay(t *testing.T) {
	s, tt, calls := spokenShell(t, 1280, 900, route{kind: "episode", id: "ep-lamp-120"})
	shot(t, tt, "episode-locked")
	wantTexts(t, tt, subscribersOnly)
	if texts := tt.Texts(); slices.Contains(texts, "Play") || tt.HasText("Join") {
		t.Error("a locked episode offers to play, or to be paid for")
	}
	e := s.episodeData(s.nav.current()).e
	for len(calls) > 0 {
		<-calls
	}
	poke(s, func() { s.playEpisode(e); s.queueEpisode(e) })
	settle(tt)
	for len(calls) > 0 {
		if c := <-calls; strings.HasPrefix(c, "play") || strings.HasPrefix(c, "queue") {
			t.Errorf("a locked episode was sent: %s", c)
		}
	}
}

func TestEpisodePage(t *testing.T) {
	_, tt, _ := spokenShell(t, 1280, 900, route{kind: "episode", id: "ep-lamp-123"})
	shot(t, tt, "episode-1280")
	wantTexts(t, tt, "PODCAST EPISODE", "Lamplight Radio", "More from Lamplight Radio")
}

func TestLibraryPodcasts(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	poke(s, func() { s.nav.reset("library") })
	settle(tt)
	wantTexts(t, tt, "PODCASTS")
	if got := s.libTabs(); strings.Join(got, " ") != "songs albums artists playlists podcasts" {
		t.Errorf("tabs %v", got)
	}
	tt.Click("Podcasts")
	settle(tt)
	shot(t, tt, "library-podcasts")
	wantTexts(t, tt, "Continue listening", "Following", "Lamplight Radio", "Saved episodes")
	// The tab in front is switched off: the page goes to one there is.
	poke(s, func() { s.toggleLibraryTab(s.prefs(), "podcasts") })
	settle(tt)
	if s.libTab() != "songs" || tt.HasText("PODCASTS") {
		t.Errorf("tab %q after its switch went off", s.libTab())
	}
}

func TestLibraryPodcastsNarrow(t *testing.T) {
	s, tt, _ := newTestShell(t, 480, 800, false)
	poke(s, func() { s.nav.reset("library"); s.tab = "podcasts" })
	settle(tt)
	shot(t, tt, "library-podcasts-480")
}

func TestNoPodcastsNoTab(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	poke(s, func() {
		s.b.(*fixture).noSpoken = true
		s.forget(savedShowsKey)
		s.libTabPrefs().podcasts = false
		s.nav.reset("library")
	})
	settle(tt)
	if tt.HasText("PODCASTS") {
		t.Errorf("tabs with nothing in them: %v", s.libTabs())
	}
}

func TestLibraryPreferences(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	poke(s, func() { s.preferencesOpen = true; s.openPreferences(s.prefs()); s.prefs().tab = "library" })
	settle(tt)
	shot(t, tt, "prefs-library")
	wantTexts(t, tt, "Library tabs", "Appears once you follow a podcast.")
	for _, l := range []string{"Songs", "Albums", "Artists", "Playlists"} {
		tt.Click("Show " + l)
		settle(tt)
	}
	wantTexts(t, tt, "At least one tab stays on.")
	tt.Click("Show Podcasts")
	settle(tt)
	if got := s.libTabs(); len(got) != 1 || got[0] != "podcasts" {
		t.Errorf("tabs %v, want podcasts alone", got)
	}
}

func TestAnEpisodePlaying(t *testing.T) {
	s, tt, calls := newTestShell(t, 1440, 900, false)
	e := fixtureEpisode(fixtureShow("sh-lamp"), 1)
	e.Show = fixtureShow("sh-lamp")
	poke(s, func() {
		tr := e.Track()
		s.st.track, s.st.playing = &tr, true
		s.st.clk = startClock(600_000, s.now, true)
		s.showPanel(panelNowPlaying)
	})
	settle(tt)
	shot(t, tt, "episode-playing")
	wantTexts(t, tt, "PODCAST", "THIS EPISODE", "15")
	for len(calls) > 0 {
		<-calls
	}
	tt.Click("Forward 15 seconds")
	settle(tt)
	if ms := s.st.positionMs(testNow(tt)); ms < 614_000 || ms > 620_000 {
		t.Errorf("at %s after 15 seconds forward from 10:00", time.Duration(ms)*time.Millisecond)
	}
	if tt.HasText("Lyrics aren't available for this song.") {
		t.Error("an episode has a lyrics card")
	}
}

func TestSearchFindsPodcasts(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 1000, false)
	poke(s, func() { s.searchCatalog("lamp") })
	settle(tt)
	tt.Advance(searchDebounce)
	settle(tt)
	shot(t, tt, "search-all")
	wantTexts(t, tt, "PODCASTS", "EPISODES", "Lamplight Radio")
	for _, tab := range []string{"Podcasts", "Episodes"} {
		tt.Click(tab)
		settle(tt)
		shot(t, tt, "search-"+strings.ToLower(tab))
	}
}

func TestPaletteFindsPodcasts(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	poke(s, s.openPalette)
	settle(tt)
	tt.Type("lamp")
	settle(tt)
	tt.Advance(paletteDebounce)
	settle(tt)
	shot(t, tt, "palette-lamp")
	wantTexts(t, tt, "Lamplight Radio")
	_ = types.ShowURI
}

func TestThePodcastTabsLetThePictureThrough(t *testing.T) {
	_, tt, _ := spokenShell(t, 1280, 900, route{kind: "show", id: "sh-lamp"})
	img, tab := tt.Image(), place(t, tt, "Episodes")
	luma := func(x float32) int {
		r, g, b, _ := img.At(int(x), int(tab.Y+tab.H/2)).RGBA()
		return int(r>>8) + int(g>>8) + int(b>>8)
	}
	if in, out := luma(tab.X+6), luma(tab.X-4); in <= out || in-out > 3*40 {
		t.Errorf("the tab is %d over a picture of %d, want a little lighter", in, out)
	}
}

// An address with no podcast says what may be there, and the way to it.
func TestNoPodcastAtAnAddress(t *testing.T) {
	_, tt, _ := spokenShell(t, 1280, 800, route{kind: "show", id: "no-podcast"})
	shot(t, tt, "show-gone")
	wantTexts(t, tt, "No podcast here.", showMissing, "Open in Spotify")
}
