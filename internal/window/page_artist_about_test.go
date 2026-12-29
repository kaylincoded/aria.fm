package window

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// aria.fm-9ry6: the artist page's About tab, the followers in the header's
// strip, and the Now playing panel's biography.

// aboutBackend answers GetArtistAbout with about for every artist but the
// fixture's own, whose answer own replaces when set, once gate opens.
type aboutBackend struct {
	Backend
	own, other *types.ArtistAbout
	gate       chan struct{}
}

func (b *aboutBackend) GetArtistAbout(id string) (*types.ArtistAbout, error) {
	if b.gate != nil {
		holdOn(b.gate)
	}
	switch {
	case id != fixtureArtistID && b.other != nil:
		return b.other, nil
	case id == fixtureArtistID && b.own != nil:
		return b.own, nil
	}
	return b.Backend.GetArtistAbout(id)
}

func aboutShell(t *testing.T, w, h int, b *aboutBackend) (*Shell, *ui.Tester) {
	t.Helper()
	s, tt, _ := newTestShell(t, w, h, false)
	if b != nil {
		b.Backend = s.b
		s.b = b
	}
	s.navArtist(fixtureArtistID)
	restPage(tt)
	return s, tt
}

func TestArtistAboutShots(t *testing.T) {
	for _, w := range []int{1280, 820, 420, 360} {
		_, tt := aboutShell(t, w, 900, nil)
		shot(t, tt, "about-music-"+itoa(w))
		tap(t, tt, "About")
		shot(t, tt, "about-tab-"+itoa(w))
	}
	facts := *fixtureAbout
	facts.Bio, facts.BioOwn = nil, false
	_, tt := aboutShell(t, 1280, 900, &aboutBackend{own: &facts})
	tap(t, tt, "About")
	shot(t, tt, "about-no-bio")
	s, tt := aboutShell(t, 1280, 1000, nil)
	s.showPanel(panelNowPlaying)
	restPage(tt)
	shot(t, tt, "about-panel")
}

func TestTheAboutTabHoldsTheWholeOfIt(t *testing.T) {
	_, tt := aboutShell(t, 1280, 900, nil)
	if !tt.HasText("Popular") || tt.HasText("Where people listen") {
		t.Fatalf("the page doesn't open on Music: %q", tt.Texts())
	}
	tap(t, tt, "About")
	texts := tt.Texts()
	if tt.HasText("Popular") || !inOrder(texts, []string{"Written by Dayseeker", "Where people listen", "Los Angeles", "US", "21,480", "London", "UK", "Sydney", "Australia", "Links", "Instagram", "Facebook", "X"}) {
		t.Errorf("the About tab reads %q", texts)
	}
	for _, p := range fixtureAbout.Bio {
		if !strings.Contains(strings.Join(texts, "\n"), p[0].Text) {
			t.Errorf("the biography is missing %q", p[0].Text)
		}
	}
	bio, cities := place(t, tt, "Written by Dayseeker"), place(t, tt, "Where people listen")
	if cities.X <= bio.X+bio.W || cities.Y >= bio.Y {
		t.Errorf("the cities at %+v are not beside the biography ending at %+v", cities, bio)
	}
	tap(t, tt, "Music")
	if !tt.HasText("Popular") || tt.HasText("Where people listen") {
		t.Errorf("Music doesn't come back: %q", tt.Texts())
	}
}

// An artist named in the biography is a link to their page, and the page's
// links open in the browser.
func TestAboutLinksGoSomewhere(t *testing.T) {
	var opened []string
	old := openLink
	openLink = func(u string) { opened = append(opened, u) }
	t.Cleanup(func() { openLink = old })
	s, tt := aboutShell(t, 1280, 900, nil)
	tap(t, tt, "About")
	tap(t, tt, "Facebook")
	if !slices.Equal(opened, []string{"https://facebook.com/example"}) {
		t.Errorf("Facebook opened %q", opened)
	}
	tap(t, tt, "Spiritbox")
	if r := s.nav.current(); r.kind != "artist" || r.id != "ar-spiritbox" {
		t.Errorf("the name in the biography opened %+v", r)
	}
}

func TestAnArtistWithNothingToSayHasNoTabs(t *testing.T) {
	_, tt := aboutShell(t, 1280, 900, &aboutBackend{own: &types.ArtistAbout{Followers: 12}})
	if shows(tt, "Music") || shows(tt, "About") || !tt.HasText("Popular") {
		t.Errorf("tabs with nothing in them: %q", tt.Texts())
	}
	if !tt.HasText("followers") {
		t.Errorf("the followers went with the tabs: %q", tt.Texts())
	}
}

func TestAnArtistWithNoBiographyStillHasTheCities(t *testing.T) {
	facts := *fixtureAbout
	facts.Bio, facts.BioOwn = nil, false
	_, tt := aboutShell(t, 1280, 900, &aboutBackend{own: &facts})
	tap(t, tt, "About")
	if !tt.HasText("Where people listen") || !tt.HasText("Instagram") || strings.Contains(strings.Join(tt.Texts(), "\n"), "Written by") {
		t.Errorf("got %q", tt.Texts())
	}
}

// The tabs coming late, or not at all, never move the sections that drew
// before it was known.
func TestTheTabsNeverMoveTheSections(t *testing.T) {
	for name, own := range map[string]*types.ArtistAbout{"tabs": nil, "none": {}} {
		t.Run(name, func(t *testing.T) {
			b := &aboutBackend{own: own, gate: make(chan struct{})}
			_, tt := aboutShell(t, 1280, 900, b)
			before := place(t, tt, "Popular")
			if shows(tt, "About") {
				t.Fatal("tabs before the answer")
			}
			openGate(b.gate)
			restPage(tt)
			if got := shows(tt, "About"); got != (own == nil) {
				t.Errorf("tabs shown: %v", got)
			}
			if after := place(t, tt, "Popular"); after.Y != before.Y {
				t.Errorf("Popular moved from %v to %v", before.Y, after.Y)
			}
		})
	}
}

// In one column a long biography is cut short, and opens and shuts in
// place.
func TestANarrowBiographyReadsMoreInPlace(t *testing.T) {
	_, tt := aboutShell(t, 360, 1400, nil)
	tap(t, tt, "About")
	cut := place(t, tt, "Where people listen").Y
	if tt.HasText("Written by Dayseeker") || place(t, tt, "Read more").Y > cut {
		t.Fatalf("not cut short, or Read more is not under the biography: %q", tt.Texts())
	}
	tap(t, tt, "Read more")
	if !tt.HasText("Written by Dayseeker") || place(t, tt, "Where people listen").Y <= cut {
		t.Errorf("Read more didn't open it: %q", tt.Texts())
	}
	tap(t, tt, "Show less")
	if got := place(t, tt, "Where people listen").Y; got != cut {
		t.Errorf("Show less left the cities at %v, want %v", got, cut)
	}
}

func TestBioCut(t *testing.T) {
	paras := func(lines ...int) (bio []types.BioParagraph, of func(types.BioParagraph) int) {
		for _, n := range lines {
			bio = append(bio, types.BioParagraph{{Text: strings.Repeat("x", n)}})
		}
		return bio, func(p types.BioParagraph) int { return len(p[0].Text) }
	}
	for _, c := range []struct {
		lines   []int
		n, last int
		long    bool
	}{
		{nil, 0, 0, false},
		{[]int{13}, 0, 0, false},
		{[]int{14}, 1, 10, true},
		{[]int{4, 4, 5}, 0, 0, false},
		{[]int{4, 4, 6}, 3, 2, true},
		{[]int{4, 6, 9}, 2, 0, true},
		{[]int{9, 1, 1, 9}, 2, 0, true},
	} {
		bio, of := paras(c.lines...)
		if n, last, long := bioCut(bio, of); n != c.n || last != c.last || long != c.long {
			t.Errorf("%v: %d paragraphs, the last cut to %d, long %v; want %d, %d, %v", c.lines, n, last, long, c.n, c.last, c.long)
		}
	}
}

func TestBioLead(t *testing.T) {
	bio := []types.BioParagraph{{{Text: "ab\nc"}}, {{Text: "Déjà Vu", ArtistID: "1"}, {Text: "tail"}}}
	if got := bioText(bioLead(bio, 100)); got != "ab c Déjà Vutail" {
		t.Errorf("whole: %q", got)
	}
	// An artist's name is never cut in two.
	if got := bioText(bioLead(bio, 6)); got != "ab c Déjà Vu" {
		t.Errorf("cut at a name: %q", got)
	}
	if got := bioText(bioLead(bio, 2)); got != "ab" {
		t.Errorf("cut: %q", got)
	}
}

func TestCountryName(t *testing.T) {
	for code, want := range map[string]string{"US": "US", "GB": "UK", "AU": "Australia", "BR": "Brazil", "": "", "nope": "", "ZZ": ""} {
		if got := countryName(code); got != want {
			t.Errorf("%q is %q, want %q", code, got, want)
		}
	}
}

func TestBioBy(t *testing.T) {
	for want, about := range map[string]*types.ArtistAbout{
		"Written by A Critic, Agency": {BioBy: "A Critic, Agency"},
		"Written by Them":             {BioOwn: true},
		"":                            {},
	} {
		if got := bioBy(about, "Them"); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// The panel's Read more opens the artist's page on its About tab, over the
// page or beside it, and also when that page is the one in front.
func TestThePanelsReadMoreOpensAbout(t *testing.T) {
	for _, w := range []int{1280, 900} {
		for _, there := range []bool{false, true} {
			s, tt, _ := newTestShell(t, w, 1300, false)
			if there {
				s.navArtist(fixtureArtistID)
				restPage(tt)
			}
			openNowPlaying(t, s, tt)
			docked := s.docked()
			tap(t, tt, "Read more about Dayseeker")
			if r := s.nav.current(); r.kind != "artist" || r.id != fixtureArtistID || !tt.HasText("Where people listen") {
				t.Errorf("at %d, already there %v: on %+v, %q", w, there, r, tt.Texts())
			}
			if s.nowPlayingOpen != docked {
				t.Errorf("at %d, already there %v: panel open %v, docked %v", w, there, s.nowPlayingOpen, docked)
			}
		}
	}
}

func TestThePanelsCardLeavesOutWhatThereIsNone(t *testing.T) {
	for _, c := range []struct {
		name          string
		about         types.ArtistAbout
		cities, links bool
	}{
		{"nothing", types.ArtistAbout{}, false, false},
		{"one city", types.ArtistAbout{Cities: fixtureAbout.Cities[:1]}, true, false},
		{"links", types.ArtistAbout{Links: fixtureAbout.Links}, false, true},
	} {
		s, tt := aboutShell(t, 1280, 1300, &aboutBackend{own: &c.about})
		openNowPlaying(t, s, tt)
		all := strings.Join(tt.Texts(), "\n")
		if strings.Contains(all, "Read more") || strings.Contains(all, "Biggest in") != c.cities || shows(tt, "Instagram") != c.links {
			t.Errorf("%s: %q", c.name, all)
		}
	}
}

// From song to song the cards under the artist's move once at most: they
// hold while the next artist's answer is out, and then go where it puts
// them.
func TestTheCardsHoldWhileTheNextArtistIsRead(t *testing.T) {
	b := &aboutBackend{}
	s, tt := aboutShell(t, 1280, 1300, b)
	openNowPlaying(t, s, tt)
	before := place(t, tt, "CREDITS").Y
	b.gate = make(chan struct{})
	next := fixtureSongs[3]
	next.URI += "-next"
	next.Artists = []types.Artist{{ID: "ar-spiritbox", URI: "x:artist:ar-spiritbox", Name: "Spiritbox"}}
	playing(s, tt, &next, 0)
	if got := place(t, tt, "CREDITS").Y; got != before {
		t.Errorf("the credits moved from %v to %v while the artist was read", before, got)
	}
	openGate(b.gate)
	arrive(tt)
	if got := place(t, tt, "CREDITS").Y; got >= before {
		t.Errorf("the credits are at %v under an artist with nothing said, %v before", got, before)
	}
}

// Where the provider's figures and Your listening do not fit one row,
// Your listening goes under them, inside the band, and nothing is cut.
func TestYourListeningGoesUnderTheFiguresWhereItDoesNotFit(t *testing.T) {
	_, tt := aboutShell(t, 360, 900, nil)
	strip, lead, button := stripOf(t, tt), place(t, tt, "followers"), place(t, tt, "Your listening")
	// One row is 63 high; the second is a label's line and the gap over it.
	if strip.H < statStripH+18 || !within(button, strip) || !within(lead, strip) || strip.X+strip.W > 360-24 {
		t.Errorf("the band %+v, its button %+v, the followers %+v", strip, button, lead)
	}
}

// The tab in front is a light tint over the artist's picture, not a solid
// ground: the Library's solid one was a black lozenge on it.
func TestTheTabInFrontLetsThePictureThrough(t *testing.T) {
	_, tt := aboutShell(t, 1280, 900, nil)
	img, tab := tt.Image(), place(t, tt, "Music")
	y := int(tab.Y + tab.H/2)
	luma := func(x float32) int {
		r, g, b, _ := img.At(int(x), y).RGBA()
		return int(r>>8) + int(g>>8) + int(b>>8)
	}
	in, out := luma(tab.X+6), luma(tab.X-4)
	if in <= out || in-out > 3*40 {
		t.Errorf("the tab is %d over a picture of %d, want a little lighter", in, out)
	}
}
