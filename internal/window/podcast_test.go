package window

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// Podcasts and episodes through the window (aria.fm-4ppe).

func podcastShell(t *testing.T, w, h int, r route) (*Shell, *ui.Tester, chan string) {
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
	s, tt, _ := podcastShell(t, 1280, 900, route{kind: "show", id: "sh-lamp"})
	shot(t, tt, "show-1280")
	wantTexts(t, tt, "PODCAST", "Lamplight Radio", "Harbor & Pine", "124 episodes", "Following", "EPISODES", "ABOUT", "Subscribers")
	tap(t, tt, "About")
	settle(tt)
	shot(t, tt, "show-about-1280")
	wantTexts(t, tt, "Published by Harbor & Pine")
	if tt.HasText("Newest first") {
		t.Error("the About tab still has the episodes' tools")
	}
	tap(t, tt, "Episodes")
	settle(tt)
	tap(t, tt, "Newest first")
	settle(tt)
	shot(t, tt, "show-oldest")
	st := pageState(s, s.nav.current(), newShowState)
	if len(st.eps) == 0 || !strings.Contains(st.eps[0].Name, "(Ep. 1)") {
		t.Errorf("oldest first starts with %+v", st.eps[:min(1, len(st.eps))])
	}
}

func TestPodcastPageNarrow(t *testing.T) {
	_, tt, _ := podcastShell(t, 560, 900, route{kind: "show", id: "sh-lamp"})
	shot(t, tt, "show-560")
	wantTexts(t, tt, "Lamplight Radio", "Following")
}

func TestAPodcastWithNoNotesHasNoTabs(t *testing.T) {
	_, tt, _ := podcastShell(t, 1280, 800, route{kind: "show", id: "sh-bare"})
	shot(t, tt, "show-bare")
	if tt.HasText("ABOUT") {
		t.Error("a podcast that says nothing has an About tab")
	}
	wantTexts(t, tt, "Bare Feed", "1 episode")
}

func TestPodcastFilterReadsOn(t *testing.T) {
	s, tt, _ := podcastShell(t, 1280, 900, route{kind: "show", id: "sh-lamp"})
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
	s, tt, calls := podcastShell(t, 1280, 900, route{kind: "episode", id: "ep-lamp-120"})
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
	_, tt, _ := podcastShell(t, 1280, 900, route{kind: "episode", id: "ep-lamp-123"})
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
	tap(t, tt, "Podcasts")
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
		s.b.(*fixture).noPodcasts = true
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
		tap(t, tt, "Show "+l)
		settle(tt)
	}
	wantTexts(t, tt, "At least one tab stays on.")
	tap(t, tt, "Show Podcasts")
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
	tap(t, tt, "Forward 15 seconds")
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
		tap(t, tt, tab)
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
	_, tt, _ := podcastShell(t, 1280, 900, route{kind: "show", id: "sh-lamp"})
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
	_, tt, _ := podcastShell(t, 1280, 800, route{kind: "show", id: "no-podcast"})
	shot(t, tt, "show-gone")
	wantTexts(t, tt, "No podcast here.", showMissing, "Open in Spotify")
}

func TestParseNotes(t *testing.T) {
	n := parseNotes("Two friends talk.\nNew on Mondays.\n\nMara Quill:\nhttps://www.instagram.com/mara\n\nhttps://patreon.com/lamp.\nA series. https://pine.example/x\n")
	if len(n.paras) != 2 || n.paras[0] != "Two friends talk.\nNew on Mondays." || n.paras[1] != "A series." {
		t.Errorf("paragraphs %q", n.paras)
	}
	if len(n.links) != 2 || n.links[0].name != "" || n.links[1].name != "Mara Quill" {
		t.Fatalf("links %+v, want the unnamed ones first", n.links)
	}
	if l := n.links[0].links; len(l) != 2 || l[0] != (types.ArtistLink{Name: "Patreon", URL: "https://patreon.com/lamp"}) || l[1].Name != "pine.example" {
		t.Errorf("the unnamed links are %+v", l)
	}
	if !parseNotes(" \n\n").empty() {
		t.Error("blank notes say something")
	}
}

// The way many podcasts write theirs: parts under a heading with no colon.
func TestParseNotesReadsHeadedParts(t *testing.T) {
	n := parseNotes(strings.Join([]string{
		"A Pine series. https://pine.example", "", "Get MORE at our Patreon!!", "https://www.patreon.com/lamp", "",
		"0:00 The horn", "8:10 The fog", "", "More Mara Quill", "Low Tide: https://www.youtube.com/lowtide", "Instagram: https://www.instagram.com/mara", "",
		"More Tom Vale", "Night Bus:", "https://www.youtube.com/nightbus", "Instagram: https://www.instagram.com/tom", "", "The end"}, "\n"))
	if got, want := strings.Join(n.paras, "|"), "A Pine series.|Get MORE at our Patreon!!|0:00 The horn\n8:10 The fog|The end"; got != want {
		t.Errorf("paragraphs %q, want %q", got, want)
	}
	var got []string
	for _, g := range n.links {
		for _, l := range g.links {
			got = append(got, g.name+">"+l.Name)
		}
	}
	if want := ">pine.example ,>Patreon ,More Mara Quill>Low Tide ,More Mara Quill>Instagram ,More Tom Vale>Night Bus ,More Tom Vale>Instagram"; strings.Join(got, " ,") != want {
		t.Errorf("links %q", got)
	}
}

func TestNoteRunsFindTimesWithinTheEpisode(t *testing.T) {
	var got []string
	for _, r := range noteRuns("12:40 The horn, 1:02:03 end, 9:59:59 no, see www.pine.example.", 3_800_000) {
		if r.ms >= 0 || r.url != "" {
			got = append(got, r.text+"="+itoa(r.ms)+r.url)
		}
	}
	if want := "12:40=760000|1:02:03=3723000|www.pine.example=-1https://www.pine.example"; strings.Join(got, "|") != want {
		t.Errorf("pressed: %q, want %s", got, want)
	}
}

// How far the listener is stands under the hero's words, on the podcast's
// page and the episode's.
func TestTheHeroShowsHowFar(t *testing.T) {
	for _, r := range []route{{kind: "show", id: "sh-lamp"}, {kind: "episode", id: "ep-lamp-123"}} {
		s, tt, _ := podcastShell(t, 1280, 900, r)
		at, primary := place(t, tt, "Resume"), s.k.Primary
		img, found := tt.Image(), 0
		for y := int(at.Y) - 45; y < int(at.Y+at.H); y++ {
			run := 0
			for x := int(at.X); x < 1240; x++ {
				if x < int(at.X+at.W) && y >= int(at.Y) {
					continue
				}
				if r, g, b, _ := img.At(x, y).RGBA(); uint8(r>>8) == primary.R && uint8(g>>8) == primary.G && uint8(b>>8) == primary.B {
					run++
				}
			}
			if run >= 20 {
				found++
			}
		}
		if found < 2 || found > 4 {
			t.Errorf("%s: %d lines of the bar by the hero's button, want its 3", r.kind, found)
		}
	}
}

// A filter reads on through a podcast's episodes. What it has found stands
// meanwhile with no placeholders under it, which are for a list with nothing
// in it yet.
func TestAFilterReadingOnShowsOnlyWhatItFound(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	gate := make(chan struct{})
	s.b.(*fixture).holdPages = gate
	poke(s, func() { s.navigate(route{kind: "show", id: "sh-lamp"}) })
	settle(tt)
	tap(t, tt, "In progress")
	settle(tt)
	shot(t, tt, "show-in-progress-reading")
	row := place(t, tt, "Who Moved the Moon (Ep. 123)")
	below := countColor(tt.Image(), image.Rect(int(row.X), int(row.Y)+130, 1240, 780), s.k.Secondary)
	if below > 0 {
		t.Errorf("%d pixels of placeholder under the episode in progress", below)
	}
	openGate(gate)
	settle(tt)
	shot(t, tt, "show-in-progress-read")
	st := pageState(s, s.nav.current(), newShowState)
	if n := len(st.eps); n != fixtureShowTotal {
		t.Errorf("read %d episodes, want all %d", n, fixtureShowTotal)
	}
}

// Scrolled to its end, the list of every episode reads the next page, until
// it has them all, with the episodes' tab row over it and without.
func TestScrollingReadsOlderEpisodes(t *testing.T) {
	for _, about := range []bool{true, false} {
		s, tt, _ := newTestShell(t, 1280, 900, false)
		if !about {
			was := fixtureShows[0].Description
			fixtureShows[0].Description = ""
			t.Cleanup(func() { fixtureShows[0].Description = was })
		}
		poke(s, func() { s.navigate(route{kind: "show", id: "sh-lamp"}) })
		settle(tt)
		st := pageState(s, s.nav.current(), newShowState)
		if len(st.eps) >= fixtureShowTotal {
			t.Fatal("setup: every episode was read at once")
		}
		for range 4 {
			scrollToEnd(tt, st.scroll)
			settle(tt)
		}
		if n := len(st.eps); n != fixtureShowTotal {
			t.Errorf("About tab %v: %d episodes after scrolling to the end, want %d", about, n, fixtureShowTotal)
		}
	}
}

type hoursQueue struct {
	Backend
	q *types.Queue
}

func (b hoursQueue) GetQueue() (*types.Queue, error) { return b.q, nil }

// A row past an hour long counts the hours, as the bar does, on one line and
// inside the row, in the queue's dense rows too.
func TestALongRowCountsTheHours(t *testing.T) {
	for _, w := range []int{420, 1280} {
		s, tt, _ := newTestShell(t, w, 800, false)
		long := fixtureSongs[0]
		long.DurationMs = 4_539_000
		short := fixtureSongs[1]
		s.b = hoursQueue{s.b, &types.Queue{CurrentlyPlaying: &long, Queue: []types.Track{short, long}}}
		poke(s, func() { s.togglePanel(panelQueue) })
		settle(tt)
		shot(t, tt, "queue-hours-"+itoa(w))
		r := place(t, tt, "1:15:39")
		if r.H > 1.5*textXS.line || r.X+r.W > float32(w) {
			t.Errorf("at %d, the duration is at %+v", w, r)
		}
		if tt.HasText("75:39") {
			t.Errorf("at %d, a row still counts only minutes", w)
		}
	}
}
