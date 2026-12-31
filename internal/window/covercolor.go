package window

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/internal/theme"
)

// Color from the cover (aria.fm-kw5t.1): while a song plays, the window
// wears its cover's colors. The ground takes the cover's hue, washing
// toward its brightest color down the window, and the lyrics view sits on
// a glow of it. The brand stays aria.fm's: the rose accent, the like heart
// and the wordmark never take the cover's color, and a tint is eased off
// wherever it would read the rose worse than the theme does
// (theme.CoverTokens, aria.fm-kw5t.3). A gray cover leaves the theme as it
// is. Preferences > Appearance turns it off.
//
// Only aria.fm and aria.fm (light) wear it. A theme someone picked for its
// colors keeps them, every surface and the playing row included, whatever
// plays (aria.fm-kw5t.7); the song is still followed, so going back to one
// of our own puts its cover on at once.
//
// Fast by construction: the palette is the one the album hero already
// extracts beside the main thread and caches per cover (albumpalette.go),
// read here from the bar's own small cover, which is already loaded; the
// tokens made from it are cached per cover and theme. When the song
// changes every token moves at once on one fade (themefade.go), and
// nothing draws while nothing changes.

const (
	// coverFadeDur is how long a song's colors take to become the next
	// song's: long enough to read as a fade, short enough to land with the
	// skip that asked for it (aria.fm-vgth). At 1800ms each 8-bit step of
	// the change stood for several frames and showed, and 800ms still
	// trailed the song.
	coverFadeDur = 400 * time.Millisecond
	// coverAhead is how many songs up next have their covers read before
	// they play.
	coverAhead = 2
	// coverCacheLimit is how many cover palettes' tokens are kept; each is
	// a few hundred bytes and costs microseconds to make again.
	coverCacheLimit = 64
	// coverWashStart is where down the ground the wash begins, as a
	// fraction of its height: below the tallest pinned header (the Stats
	// page's, at 800 tall).
	coverWashStart = 0.32
)

// coverFadeEase leaves with a touch of ease and lands softly. A symmetric
// ease-in-out moved a fiftieth of the way in its first tenth, which read as
// lag after a skip; one that makes most of the change at once read as a cut
// (aria.fm-vgth).
var coverFadeEase = ui.CubicBezier(0.25, 0.05, 0.5, 1)

// coverColor is what the feature keeps: whether it is off, and the cover
// whose colors the window wears.
type coverColor struct {
	off bool
	// url is the cover worn, and pal its palette; has is false until a
	// cover's palette has landed.
	url string
	pal palette
	has bool
	// tokens caches what a palette made of a theme's palette.
	tokens map[coverTokensKey]coverTokensHeld
}

type coverTokensKey struct {
	pal                    palette
	background, foreground style.Color
}

type coverTokensHeld struct {
	k  theme.Tokens
	ok bool
}

func (s *Shell) cover() *coverColor {
	return featureState(s, "cover-color", func() *coverColor {
		return &coverColor{tokens: map[coverTokensKey]coverTokensHeld{}}
	})
}

// coverOf is a palette as the theme package takes it.
func coverOf(p palette) theme.Cover {
	rgb := func(c [3]float32) theme.RGB { return theme.RGB{float64(c[0]), float64(c[1]), float64(c[2])} }
	// paletteStops darkened the base for the hero's depth; the hue is what
	// is read from it, which darkening keeps.
	return theme.Cover{Base: rgb(p.a), Vibrant: rgb(p.b), Light: rgb(p.c), Mean: rgb(p.mean)}
}

// withCover is base as the window wears it now: tinted by the cover
// playing, or base itself with the feature off, under a theme that is not
// aria.fm's own, or with nothing to take a color from.
func (s *Shell) withCover(base theme.Tokens) theme.Tokens {
	c := s.cover()
	if c.off || !c.has || !s.theme().native {
		return base
	}
	key := coverTokensKey{pal: c.pal, background: base.Background, foreground: base.Foreground}
	if h, ok := c.tokens[key]; ok {
		if h.ok {
			return h.k
		}
		return base
	}
	k, ok := theme.CoverTokens(base, coverOf(c.pal))
	if len(c.tokens) >= coverCacheLimit {
		clear(c.tokens)
	}
	c.tokens[key] = coverTokensHeld{k: k, ok: ok}
	if !ok {
		return base
	}
	return k
}

// coverWant is what the window should wear: whether the feature is on and
// the cover and palette to take colors from.
type coverWant struct {
	off bool
	url string
	pal palette
	has bool
}

// followCover follows the song playing and retints the window when its
// cover's palette lands. A song whose palette is still being read holds
// the colors worn, as the hero holds its backdrop, and so does nothing
// playing: pausing or stopping never drains the room.
func (s *Shell) followCover() {
	c := s.cover()
	// The fades' frame loop is made here, in the root's scope: made by
	// the watch below, it would belong to the watch's run and stop for
	// good when the watch ran again. It runs only while a fade does.
	if t := s.theme(); t.fadeLoop == nil {
		t.fadeLoop = ui.OnFrame(func(f ui.Frame) bool { return s.stepThemeFade(f.Now) })
	}
	want := bind(s, func() coverWant {
		held := coverWant{off: c.off, url: c.url, pal: c.pal, has: c.has}
		if !s.theme().booted || s.st.track == nil {
			return held
		}
		url := artURL(s.st.track.Album.Images, "small")
		if url == "" {
			return held
		}
		// Asked every revision while it resolves: the palette's landing
		// is a revision of its own.
		p := s.art.palette(url)
		if p == nil {
			return held
		}
		return coverWant{off: c.off, url: url, pal: *p, has: true}
	})
	ui.Watch(want, func(w, was coverWant) {
		if w == was {
			return
		}
		c.url, c.pal, c.has = w.url, w.pal, w.has
		s.retint()
		s.touch()
	})
	// The covers up next are read while the song before them plays, so the
	// fade starts with the song: one not seen before had to download first,
	// and the window sat in the last song's colors meanwhile.
	next := bind(s, func() [coverAhead]string {
		var urls [coverAhead]string
		// Nothing playing, the queue's state is not asked for: asking makes
		// it, and it must not outlive the session that ended.
		if s.st.track == nil || c.off || !s.theme().native {
			return urls
		}
		q := queueState(s).q
		if q == nil {
			return urls
		}
		for i := range min(coverAhead, len(q.Queue)) {
			urls[i] = artURL(q.Queue[i].Album.Images, "small")
		}
		return urls
	})
	ui.Watch(next, func(urls, _ [coverAhead]string) {
		for _, url := range urls {
			s.art.palette(url)
		}
	})
}

// retint fades the window to the palette it should wear now, from
// wherever its colors are, on the cover's clock.
func (s *Shell) retint() {
	t := s.theme()
	if !t.booted {
		return
	}
	to := s.withCover(t.base)
	if (t.fade == nil && to == s.k) || (t.fade != nil && t.fade.to == to) {
		return
	}
	s.fadeTokens(s.k, to, coverFadeDur, coverFadeEase)
}

// setCoverColor turns the feature on or off, fading the window to match.
func (s *Shell) setCoverColor(on bool) {
	c := s.cover()
	if c.off == !on {
		return
	}
	c.off = !on
	s.retint()
}

// glowFill is the lyrics view's ground under a cover: the accent-steeped
// glow behind the lines being sung, settling to the ground at the edges.
// Nothing at all without a cover, so the window's ground shows as before.
func (s *Shell) glowFill() style.Attr {
	k := &s.k
	return s.themed(func() style.Attr {
		if k.Glow == k.Background {
			return style.Background(style.Transparent)
		}
		return ui.GradientFill(ui.RadialGradient{Center: ui.Point{X: 0.5, Y: 0.45}, Oklab: true, Stops: []ui.GradientStop{
			{Color: k.Glow, At: 0}, {Color: k.Wash, At: 0.6}, {Color: k.Background, At: 1},
		}})
	})
}

// groundFill is the window's ground: the background, washing down to the
// wash's color when the cover tints it, flat when it does not.
func (s *Shell) groundFill() style.Attr {
	k := &s.k
	return s.themed(func() style.Attr {
		if k.Wash == k.Background {
			return style.Background(k.Background)
		}
		// Flat through the top band, where the pinned headers stand on
		// the plain background, so no header shows a seam against what
		// scrolls under it.
		// Stops, not Start: MyGo's two-color gradient jumped at its Start
		// in the frames the tests draw.
		return ui.GradientFill(ui.LinearGradient{Angle: 180, Oklab: true, Stops: []ui.GradientStop{
			{Color: k.Background, At: 0}, {Color: k.Background, At: coverWashStart}, {Color: k.Wash, At: 1},
		}})
	})
}
