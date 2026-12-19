package window

import "testing"

// Opening another section from a detail page shows that section as the
// detail page fades out, never the section the detail page was opened
// over. The base swapped its page with the section, but the old page, on
// its way out, stayed painted for about a hundred milliseconds as the base
// faded back in: the Library flashed going from an artist to Stats, while
// the access tree already held Stats (aria.fm-gt8g.29). The Library's
// Shuffle pill, the one red thing at its place, tells it in the pixels.
func TestASectionSwitchFromADetailPageNeverShowsTheOldSection(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 900, false)
	settle(tt)
	pill, ok := tt.Find("Shuffle")
	if !ok {
		t.Fatalf("no Shuffle on the Library: %q", tt.Texts())
	}
	red := func() bool {
		img := tt.Image()
		sc := float32(img.Bounds().Dx()) / 1280
		c := img.RGBAAt(int((pill.X+pill.W-6)*sc), int((pill.Y+pill.H/2)*sc))
		return int(c.R) > int(c.G)+60 && int(c.R) > int(c.B)+40
	}
	if !red() {
		t.Fatalf("the Shuffle pill is not red where it was found: the probe reads nothing")
	}
	s.art.put("frost:"+fixtureHeroURL, frostHero(t))
	s.navigate(route{kind: "artist", id: fixtureArtistID})
	restPage(tt)
	poke(s, func() { s.nav.reset("stats") }) // the sidebar's Stats
	for i := range 30 {
		tt.Frame()
		if red() {
			shot(t, tt, "section-switch-flash")
			t.Fatalf("frame %d of the switch from the artist to Stats paints the Library's Shuffle", i)
		}
	}
}
