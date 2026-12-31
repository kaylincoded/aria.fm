package window

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
)

// Every window test written before color from the cover (aria.fm-kw5t.1)
// reads the theme's own palette while the fixture plays a song. Their
// fixture stores the feature off, as a listener who turned it off would,
// so each keeps its meaning; the tests below turn it on
// (newTestShellCover). The fixture the app draws with -fixture keeps the
// product's default, on.
func init() { fixtureSettings.UI.CoverColorOff = true }

// coverShell is a shell playing Pale Moonlight with color from the cover
// on, its first fade played out.
func coverShell(t *testing.T, w, h int) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls := newTestShellCover(t, w, h, false, true)
	tt.Advance(2 * coverFadeDur)
	settle(tt)
	return s, tt, calls
}

// coverWanted is what the window should wear for the cover at url over
// the theme's own palette, as the theme package makes it.
func coverWanted(t *testing.T, s *Shell, url string) theme.Tokens {
	t.Helper()
	p := s.art.palette(url)
	if p == nil {
		t.Fatalf("no palette for %s", url)
	}
	k, ok := theme.CoverTokens(s.theme().base, coverOf(*p))
	if !ok {
		t.Fatalf("the cover at %s gives no palette", url)
	}
	return k
}

// playCoverTrack makes tr the song playing, as a state from the player would.
func playCoverTrack(s *Shell, tt *ui.Tester, tr *types.Track) {
	poke(s, func() {
		s.st.apply(&types.PlaybackState{Item: tr, IsPlaying: true, ProgressMs: 1_000, RepeatState: "off"}, s.now)
	})
	settle(tt)
}

func coverURLOf(tr *types.Track) string { return artURL(tr.Album.Images, "small") }

// The window wears the playing song's cover, and the next song's once it
// plays: the ground, the wash and the lyrics' glow move, and the brand's
// rose stays (aria.fm-kw5t.3).
func TestCoverColorFollowsTheSong(t *testing.T) {
	s, tt, _ := coverShell(t, 1280, 800)
	pale := &fixtureSongs[3]
	if want := coverWanted(t, s, coverURLOf(pale)); s.k != want {
		t.Fatalf("playing %s the window wears %v as its ground, want %v", pale.Name, s.k.Background, want.Background)
	}
	if s.k.Background == theme.AriaTokens.Background {
		t.Fatal("the window still wears the theme's own ground")
	}
	if s.k.Primary != theme.AriaTokens.Primary || s.k.Ring != theme.AriaTokens.Ring {
		t.Errorf("the cover took the brand's rose: accent %v, ring %v", s.k.Primary, s.k.Ring)
	}
	if s.k.Wash == s.k.Background {
		t.Error("the ground has no wash")
	}
	shot(t, tt, "cover-rose-1280")

	// Sleeptalk's cover is blue.
	next := &fixtureSongs[0]
	playCoverTrack(s, tt, next)
	tt.Advance(2 * coverFadeDur)
	settle(tt)
	want := coverWanted(t, s, coverURLOf(next))
	if s.k != want {
		t.Fatalf("after the song changed the ground is %v, want %v", s.k.Background, want.Background)
	}
	if want.Playing.B <= want.Playing.R {
		t.Errorf("a blue cover's playing row %v is not blue", want.Playing)
	}
	if want.Glow.B <= want.Glow.R {
		t.Errorf("a blue cover's glow %v is not blue", want.Glow)
	}
	shot(t, tt, "cover-blue-1280")
}

// One clock, one curve: halfway through a change every token has moved by
// the same eased share of its way, and the change ends on time, not
// before.
func TestCoverColorMovesOnOneClock(t *testing.T) {
	s, tt, _ := coverShell(t, 1280, 800)
	from := s.k
	next := &fixtureSongs[0]
	poke(s, func() {
		s.st.apply(&types.PlaybackState{Item: next, IsPlaying: true, ProgressMs: 1_000, RepeatState: "off"}, s.now)
	})
	// The first frame after the change starts the fade.
	tt.Frame()
	start := testNow(tt)
	to := coverWanted(t, s, coverURLOf(next))
	share := func(a, b, c style.Color) []float64 {
		var out []float64
		for _, ch := range [][3]uint8{{a.R, b.R, c.R}, {a.G, b.G, c.G}, {a.B, b.B, c.B}} {
			if d := float64(ch[2]) - float64(ch[0]); math.Abs(d) >= 24 {
				out = append(out, (float64(ch[1])-float64(ch[0]))/d)
			}
		}
		return out
	}
	// A quarter of the way in, where the curve has done a little over a
	// quarter of the change (aria.fm-vgth): an instant fade, one that hurries
	// at the start or a token on a clock of its own all show here. The bound
	// was a fifth while the fade was slow and symmetric, and that start read
	// as lag; the first build made four fifths by here, and read as a cut.
	for testNow(tt).Sub(start) < coverFadeDur/4 {
		tt.Frame()
	}
	p := float32(testNow(tt).Sub(start)) / float32(coverFadeDur)
	// The fade's step reads the frame's clock, a frame either side of the
	// test's reading.
	frame := float32(16*time.Millisecond) / float32(coverFadeDur)
	lo, hi := float64(coverFadeEase(p-2*frame)), float64(coverFadeEase(p+frame))
	if hi > 0.4 {
		t.Errorf("a quarter of the way in, %.2f of the change is made: too abrupt", hi)
	}
	pairs := map[string][2]style.Color{
		"background": {from.Background, to.Background},
		"wash":       {from.Wash, to.Wash},
		"card":       {from.Card, to.Card},
		"glow":       {from.Glow, to.Glow},
		"playing":    {from.Playing, to.Playing},
	}
	got := map[string]style.Color{"background": s.k.Background, "wash": s.k.Wash, "card": s.k.Card, "glow": s.k.Glow, "playing": s.k.Playing}
	var shares []float64
	for name, pr := range pairs {
		for _, f := range share(pr[0], got[name], pr[1]) {
			shares = append(shares, f)
			if f < lo-0.03 || f > hi+0.03 {
				t.Errorf("%s is %.2f of its way at %.1f%% of the fade; the curve puts every token at %.2f–%.2f", name, f, p*100, lo, hi)
			}
		}
	}
	if len(shares) < 3 {
		t.Fatalf("only %d channels moved far enough to measure", len(shares))
	}
	if spread := slices.Max(shares) - slices.Min(shares); spread > 0.04 {
		t.Errorf("the tokens are %.2f apart on their ways: they are not on one clock (%v)", spread, shares)
	}
	if s.k == to {
		t.Fatal("the change was already over a quarter of the way in")
	}
	for testNow(tt).Sub(start) < coverFadeDur-50*time.Millisecond {
		tt.Frame()
	}
	// The curve lands within a step of 8-bit color well before its end,
	// so what ends on time is the fade itself.
	if s.theme().fade == nil {
		t.Error("the change ended early")
	}
	tt.Advance(100 * time.Millisecond)
	settle(tt)
	if s.k != to || s.theme().fade != nil {
		t.Error("the change had not ended on time")
	}
}

// The change is seamless: through its middle the wash moves on nearly every
// frame, and by a step no eye finds. Over 1800ms it stood still for a third
// of them, and a listener saw each step (aria.fm-vgth, seen live).
func TestCoverColorMovesOnEveryFrame(t *testing.T) {
	for _, ref := range []string{nativeTheme, nativeLightTheme} {
		s, tt, _ := coverShell(t, 1280, 800)
		edit(s, tt, func() { s.applyTheme(ref) })
		tt.Advance(2 * coverFadeDur)
		settle(tt)
		poke(s, func() {
			s.st.apply(&types.PlaybackState{Item: &fixtureSongs[0], IsPlaying: true, ProgressMs: 1_000, RepeatState: "off"}, s.now)
		})
		tt.Frame()
		start, last := testNow(tt), s.k.Wash
		frames, moved, jump := 0, 0, 0
		for s.theme().fade != nil {
			tt.Frame()
			step := 0
			for _, c := range [][2]uint8{{s.k.Wash.R, last.R}, {s.k.Wash.G, last.G}, {s.k.Wash.B, last.B}} {
				step = max(step, int(c[0])-int(c[1]), int(c[1])-int(c[0]))
			}
			last, jump = s.k.Wash, max(jump, step)
			if p := float64(testNow(tt).Sub(start)) / float64(coverFadeDur); p > 0.2 && p < 0.8 {
				frames++
				if step > 0 {
					moved++
				}
			}
		}
		if frames == 0 || float64(moved) < 0.85*float64(frames) || jump > 3 {
			t.Errorf("%s: the wash moved on %d of the %d middle frames, by at most %d levels", ref, moved, frames, jump)
		}
	}
}

// The switch in Appearance turns it off and back to the theme's own accent
// and ground, at once and kept, and on again.
func TestCoverColorSwitchTurnsItOff(t *testing.T) {
	s, tt, calls := coverShell(t, 1280, 800)
	edit(s, tt, func() { s.prefs().tab = "appearance"; s.preferencesOpen = true })
	settle(tt)
	if !tt.HasText(coverColorTitle) {
		t.Fatalf("no %q in Appearance: %q", coverColorTitle, tt.Texts())
	}
	shot(t, tt, "cover-prefs-1280")
	drain(calls)
	clickToggle(t, tt, 1280, coverColorTitle)
	if got := next(t, calls); got != "set-cover-color:off" {
		t.Fatalf("the switch called %q", got)
	}
	tt.Advance(2 * coverFadeDur)
	settle(tt)
	if s.k != s.theme().base {
		t.Errorf("switched off, the window wears accent %v on %v, not the theme's %v on %v", s.k.Primary, s.k.Background, s.theme().base.Primary, s.theme().base.Background)
	}
	if !s.b.(*fixture).settings.UI.CoverColorOff {
		t.Error("the setting was not kept")
	}
	clickToggle(t, tt, 1280, coverColorTitle)
	if got := next(t, calls); got != "set-cover-color:on" {
		t.Fatalf("the switch called %q", got)
	}
	tt.Advance(2 * coverFadeDur)
	settle(tt)
	if want := coverWanted(t, s, coverURLOf(&fixtureSongs[3])); s.k != want {
		t.Error("switched on again, the window does not wear the cover")
	}
}

// A listener who turned it off opens the app in the theme's colors.
func TestCoverColorOffAtLaunch(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	tt.Advance(2 * coverFadeDur)
	settle(tt)
	if s.k != theme.AriaTokens {
		t.Errorf("stored off, the window wears accent %v", s.k.Primary)
	}
}

// A gray cover has no color to give: the theme's own accent and ground.
func TestCoverColorLeavesAGrayCoverToTheTheme(t *testing.T) {
	s, tt, _ := coverShell(t, 1280, 800)
	const url = "fixture:cover:gray"
	poke(s, func() { s.art.putImage(url, grayCover()) })
	gray := fixtureSongs[0]
	gray.Album.Images = []types.Image{{URL: url}}
	playCoverTrack(s, tt, &gray)
	tt.Advance(2 * coverFadeDur)
	settle(tt)
	if s.k != theme.AriaTokens {
		t.Errorf("a gray cover tinted the window: accent %v on %v", s.k.Primary, s.k.Background)
	}
	shot(t, tt, "cover-gray-1280")
}

// grayCover is a cover with no color: a gray ramp with a pale disc.
func grayCover() image.Image {
	const n = 160
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			v := uint8(30 + 90*y/n)
			if math.Hypot(float64(x-n/2), float64(y)-n*0.4) < 26 {
				v = 230
			}
			img.Set(x, y, color.RGBA{v, v, v + 2, 255})
		}
	}
	return img
}

// A theme applied while a song's colors are still changing lands: the
// fade in flight turns toward the new theme rather than finishing on the
// old one (it once did, and a light theme picked mid-fade ended dark).
func TestThemeAppliedMidCoverFadeLands(t *testing.T) {
	s, tt, _ := coverShell(t, 1280, 800)
	poke(s, func() {
		s.st.apply(&types.PlaybackState{Item: &fixtureSongs[0], IsPlaying: true, ProgressMs: 1_000, RepeatState: "off"}, s.now)
	})
	tt.Frame()
	tt.Frame()
	if s.theme().fade == nil {
		t.Fatal("no fade in flight to apply a theme over")
	}
	edit(s, tt, func() { s.applyTheme(nativeLightTheme) })
	tt.Advance(2 * coverFadeDur)
	settle(tt)
	if want := coverWanted(t, s, coverURLOf(&fixtureSongs[0])); s.k != want {
		t.Errorf("the window landed on %v, not the light theme under the cover's %v", s.k.Background, want.Background)
	}
	if !theme.IsLight(theme.RGB{float64(s.k.Background.R) / 255, float64(s.k.Background.G) / 255, float64(s.k.Background.B) / 255}) {
		t.Error("a light theme applied mid-fade left the window dark")
	}
}

// sageCover is a pale, dusty cover drawn in a darker green line: most of it
// is a light sage, as Copacetic's is, and its most colorful swatch is the
// line, not what the eye takes the cover to be. vivid paints the field in
// the line's own green instead.
func sageCover(vivid bool) image.Image {
	const n = 160
	field := color.RGBA{0xa9, 0xc9, 0xa4, 255}
	if vivid {
		field = color.RGBA{0x2f, 0x9a, 0x40, 255}
	}
	line := color.RGBA{0x3c, 0x8c, 0x46, 255}
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			c := field
			if d := math.Hypot(float64(x-n/2), float64(y-n/2)); d > 40 && d < 46 || x%23 == 0 {
				c = line
			}
			img.Set(x, y, c)
		}
	}
	return img
}

// A pale cover gives the window a pale room, not the deep green of its
// line (aria.fm-kw5t.5, live 2026-12-31 on Knuckle Puck's Copacetic).
func TestAPaleCoverGivesAPaleRoom(t *testing.T) {
	s, tt, _ := coverShell(t, 1280, 800)
	wash := map[bool]float64{}
	for _, vivid := range []bool{false, true} {
		url := fmt.Sprintf("fixture:cover:sage:%v", vivid)
		img := sageCover(vivid)
		poke(s, func() { s.art.putImage(url, img) })
		song := fixtureSongs[0]
		song.Album.Images = []types.Image{{URL: url}}
		playCoverTrack(s, tt, &song)
		tt.Advance(2 * coverFadeDur)
		settle(tt)
		want := coverWanted(t, s, url)
		if s.k != want {
			t.Fatalf("vivid=%v: the window does not wear the cover", vivid)
		}
		c := s.k.Wash
		wash[vivid] = theme.RgbToOklch(theme.RGB{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}).C
		shot(t, tt, fmt.Sprintf("cover-sage-vivid-%v-1280", vivid))
	}
	if wash[false] > 0.6*wash[true] {
		t.Errorf("the pale cover's wash (C%.3f) is nearly as colorful as the vivid one's (C%.3f)", wash[false], wash[true])
	}
}

// The covers up next are read before their songs play, so the fade starts
// with the song and not with its cover's download (aria.fm-vgth).
func TestCoversUpNextAreReadAhead(t *testing.T) {
	s, tt, _ := coverShell(t, 1280, 800)
	urls := []string{"fixture:cover:next:0", "fixture:cover:next:1", "fixture:cover:next:2"}
	q := &types.Queue{}
	poke(s, func() {
		for i, url := range urls {
			s.art.putImage(url, warmCover("#101030", "#3040c0"))
			tr := fixtureSongs[0]
			tr.ID, tr.Album.Images = fmt.Sprint("next-", i), []types.Image{{URL: url}}
			q.Queue = append(q.Queue, tr)
		}
		s.setQueue(q)
	})
	settle(tt)
	for i, url := range urls {
		_, read := s.art.palettes[url]
		if want := i < coverAhead; read != want {
			t.Errorf("cover %d up next read = %v, want %v", i, read, want)
		}
	}
	// The song plays: its fade is under way on the next frame.
	poke(s, func() {
		s.st.apply(&types.PlaybackState{Item: &q.Queue[0], IsPlaying: true, RepeatState: "off"}, s.now)
	})
	tt.Frame()
	if s.theme().fade == nil && s.k != coverWanted(t, s, urls[0]) {
		t.Error("the song plays and its colors have not started")
	}
}
