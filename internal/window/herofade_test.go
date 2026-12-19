package window

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// HeroBackdropLayer's cross-fade: the incoming hero is placed at gone and
// rises on the next build, over the outgoing one, which stays full until
// the fade ends; a hero with nothing to fade from shows at once; going dark
// fades the last one out.
func TestHeroFade(t *testing.T) {
	t0 := time.Unix(0, 0)
	var f heroFade
	f.want("a", t0)
	if from, to, again := f.poses(t0, false); to != 0 || again != 0 || f.from != "" {
		t.Fatalf("first hero: from %v to %v again %v, want it at once", from, to, again)
	}
	f.want("b", t0)
	from, to, again := f.poses(t0, false)
	if f.from != "a" || from != 0 || to != 1 || again <= 0 {
		t.Fatalf("at the switch: from %q %v, to %v, again %v", f.from, from, to, again)
	}
	from, to, again = f.poses(t0.Add(time.Millisecond), false)
	if from != 0 || to != 0 || again <= 0 {
		t.Fatalf("the rise: from %v to %v, again %v", from, to, again)
	}
	if _, _, again = f.poses(t0.Add(heroCrossfade+100*time.Millisecond), false); f.from != "" || again != 0 {
		t.Fatalf("after: from %q still up, again %v", f.from, again)
	}
	// The same hero again is no change: shared heroes hold still across
	// artist <-> album navigation.
	f.want("b", t0.Add(time.Second))
	if f.from != "" {
		t.Fatal("re-wanting the shown hero started a fade")
	}
	// Going dark fades the last hero out.
	t1 := t0.Add(2 * time.Second)
	f.want("", t1)
	if from, _, again := f.poses(t1, false); f.from != "b" || from != 1 || again <= 0 {
		t.Fatalf("going dark: from %q %v, again %v", f.from, from, again)
	}
	// Reduced motion: no transition, the change is instant.
	var r heroFade
	r.want("a", t0)
	r.want("b", t0)
	if _, to, _ := r.poses(t0, true); r.from != "" || to != 0 {
		t.Fatalf("reduced: from %q, to %v", r.from, to)
	}
}

// From one artist to another the backdrop cross-fades: at the switch the
// window still shows the old hero, mid-fade a blend, and once the fade ends
// only the new one, with the outgoing layer dropped.
func TestHeroCrossfadesBetweenArtists(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
	settle(tt)
	tt.Advance(time.Second)
	old := heroTint(tt)
	// ERRA's cover is orange where Dayseeker's hero is pink. The fade
	// starts with the push, so the clock must not walk through the slide
	// (settle would) before the switch is looked at.
	//
	// v0.11 ran the frames that landed the new artist on a clock that stood
	// still, and the switch painted the fade's first pose. Every 1.0 tester
	// frame moves the clock 16ms, after the handler that starts the fade,
	// so the first frame that shows it is 16ms in, and the incoming layer's
	// ease-out (0.16, 1, 0.3, 1) is about 14% risen there. The loads land
	// one frame at a time until the fade starts, and the switch may move
	// that first step of the way to the new hero, not more: a cut moves all
	// of it (aria.fm-gt8g).
	h := s.hero()
	onShell(s, tt, func() { s.navigate(route{kind: "artist", id: "ar-erra"}) })
	for deadline := time.Now().Add(10 * time.Second); h.fade.from == "" && time.Now().Before(deadline); {
		select {
		case fn := <-testUpdates:
			landUpdate(fn)
			tt.Frame()
		case <-time.After(20 * time.Millisecond):
		}
	}

	if h.fade.from != fixtureHeroURL || h.fade.to == "" || h.fade.to == fixtureHeroURL {
		t.Fatalf("no fade from %q to %q", h.fade.from, h.fade.to)
	}
	switched := heroTint(tt)
	tt.Advance(20 * time.Millisecond)
	mid := heroTint(tt)
	shot(t, tt, "hero-crossfade-mid")
	tt.Advance(time.Second)
	tt.Frame()
	if h.fade.from != "" {
		t.Fatalf("the outgoing hero %q outlived the fade", h.fade.from)
	}
	// The page's other loads (the stats pill) land, as v0.11's
	// frameWithoutClock had landed them all before the switch was looked
	// at: the end is the settled page (aria.fm-gt8g.26).
	settle(tt)
	end := heroTint(tt)
	shot(t, tt, "hero-crossfade-end")
	if d, step := switched-old, 3+0.2*math.Abs(end-old); d > step || d < -step {
		t.Errorf("at the switch the backdrop jumped from %.1f to %.1f, toward %.1f: a cut", old, switched, end)
	}
	if !(mid > min(old, end)+1 && mid < max(old, end)-1) {
		t.Errorf("mid-fade %.1f isn't between the old %.1f and the new %.1f", mid, old, end)
	}
}

// frameWithoutClock runs frames and the finished loads until neither leaves
// more, on a clock that stands still.
func frameWithoutClock(tt *ui.Tester) {
	tt.Frame()
	for quiet := 0; quiet < 3; {
		select {
		case fn := <-testUpdates:
			landUpdate(fn)
			tt.Frame()
			quiet = 0
		case <-time.After(20 * time.Millisecond):
			quiet++
		}
	}
}

// heroTint is the backdrop's green minus blue at a patch right of the
// header, where only the hero shows: pink reads low, orange higher.
func heroTint(tt *ui.Tester) float64 {
	img := tt.Image()
	sum, n := 0.0, 0
	for y := 60; y < 100; y++ {
		for x := 900; x < 1200; x++ {
			p := img.RGBAAt(x, y)
			sum += float64(p.G) - float64(p.B)
			n++
		}
	}
	return sum / float64(n)
}

// object-position: center 20%: the hero covers its box with the image's
// overflow split 20/80 top to bottom (and centered across), where ui.Cover
// splits it evenly. The frost panel crops the same way, so the two line up.
func TestCoverAnchored(t *testing.T) {
	box := ui.Rect{X: 10, Y: 0, W: 1000, H: 800}
	// A square image covering a wide box overflows vertically by 200.
	got := coverAnchored(box, 1000, 1000, 0.2)
	if got != (ui.Rect{X: 10, Y: -40, W: 1000, H: 1000}) {
		t.Errorf("tall overflow: %v, want 20%% of the 200 above the box", got)
	}
	// A wide image overflows across, centered.
	got = coverAnchored(ui.Rect{W: 400, H: 400}, 800, 400, 0.2)
	if got != (ui.Rect{X: -200, Y: 0, W: 800, H: 400}) {
		t.Errorf("wide overflow: %v, want it centered", got)
	}
}

// Artist, back to the Library, another artist: the Library has no hero, so
// the next one has nothing to fade from and shows at once — the first
// artist's photo never comes back for the crossfade (HeroBackdropLayer
// takes undefined from a route that registers none).
func TestHeroDoesNotOutliveThePrimaryRoute(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
	settle(tt)
	tt.Advance(time.Second)
	onShell(s, tt, func() { s.nav.back() })
	settle(tt)
	tt.Advance(time.Second)
	settle(tt)
	onShell(s, tt, func() { s.navigate(route{kind: "artist", id: "ar-erra"}) })
	frameWithoutClock(tt)
	h := s.hero()
	if h.fade.from == fixtureHeroURL {
		t.Errorf("the new artist's hero fades in from the previous one's (%q)", h.fade.from)
	}
	if h.fade.to == "" || h.fade.to == fixtureHeroURL {
		t.Errorf("the hero is %q, not ERRA's", h.fade.to)
	}
}
