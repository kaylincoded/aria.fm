package theme

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
)

// Color from the cover (aria.fm-kw5t.1): the palette the window wears while
// a song plays, made from the song's cover and the theme in use.
//
// Only aria.fm's own two palettes wear it, AriaTokens and AriaLightTokens
// (aria.fm-kw5t.7): a palette someone else drew is that palette, and a red
// cover over a blue theme would be neither. The window decides which
// (withCover in internal/window).
//
// It is a re-tint, not a repaint. The theme keeps its lightness, its text
// and aria.fm's ramp; the cover gives the ground a hue, a wash for the
// ground to blend toward, and an accent. Every value is fitted by
// measurement, the way derive fits a theme, and the result is held to the
// same validator, so no cover can make the app unreadable: one that cannot
// be fitted, or that has no color to give (a gray cover), leaves the theme
// as it was.
//
// Pure: no window, no clock. The window extracts the palette beside the
// main thread and caches it per cover (albumpalette.go).

// Cover is a cover's palette as the window extracts it (vibrant.go): a dark
// base and two vibrant swatches, each sRGB 0..1.
// Mean is the whole cover averaged by area, what most of it looks like;
// zero when unknown (aria.fm-kw5t.5).
type Cover struct{ Base, Vibrant, Light, Mean RGB }

const (
	// coverMinChroma is the OKLCH chroma under which a cover is gray: a
	// tint made from it is a muddy beige or a dirty blue, and the theme's
	// own accent reads better.
	coverMinChroma = 0.04
	// coverGroundFloor is how light a dark ground is lifted to before it
	// can carry a hue at all: pure black has none to give.
	coverGroundFloor = 0.16
	// The ground's chroma: enough to name the cover's hue, not enough to
	// color the text over it. A light ground takes less than a dark one:
	// the same chroma reads several times stronger near white than near
	// black, and a page lit in the cover's color is far louder than a dark
	// one tinted with it (aria.fm-kw5t.7).
	coverGroundChromaDark, coverGroundChromaLight = 0.032, 0.027
	// coverGroundLight is how light a light ground is while it carries a
	// hue: white has none to give either.
	coverGroundLight = 0.948
	// The wash's far end sits this much lighter (darker on a light ground)
	// than the ground, at this chroma, toward the accent's hue. A light
	// one stays clear of the frame under the page: as dark as it, the foot of
	// the page ran into the sidebar (aria.fm-4vgw.5).
	coverWashLift, coverWashDropLight         = 0.05, 0.03
	coverWashChromaDark, coverWashChromaLight = 0.06, 0.058
	// coverAccentChroma caps the accent: past it a neon cover's accent
	// shouts over the whole window.
	coverAccentChroma = 0.17
	// coverBrandSlack is how much contrast the brand's rose may lose to the
	// cover's tint where it is under AA on the theme's own ground already.
	coverBrandSlack = 0.1
	// coverAA is AA with a little room, so a rounding step from 8-bit
	// sRGB can never put a pair under 4.5.
	coverAA = AAText + 0.1
	// coverTint is how much of the accent the brand-on-tint pill's ground
	// takes (the See in Stats pill, Primary at 18%).
	coverTint = 0.18
	// The glow's step above the wash on a dark ground, and its chroma:
	// enough to read as the cover's color, short of a poster.
	coverGlowLift                             = 0.07
	coverGlowChromaDark, coverGlowChromaLight = 0.1, 0.072
	// coverRoomSat is how far past the cover's own saturation (chroma over
	// lightness) the room may go: a little, so a soft cover still names its
	// color on a dark ground (coverRoomColor).
	coverRoomSat = 1.2
	// coverRoomMinL keeps a very dark cover's saturation, and a very dark
	// ground's allowance, from running away as lightness nears zero.
	coverRoomMinL = 0.25
	// coverMeanHueChroma is how colorful a cover's mean must be to give the
	// room its hue; under it the cover is mostly neutral and the room
	// takes the hue of its color instead.
	coverMeanHueChroma = 0.02
	// coverVividChroma is a vivid cover's mean chroma: at or past it the
	// room takes the full constants, under it a share in proportion.
	coverVividChroma = 0.13
	// coverRoomMinStrength keeps a cover with any color from vanishing
	// into the theme entirely; near white it takes more to be seen.
	coverRoomMinStrength, coverRoomMinStrengthLight = 0.2, 0.4
	// coverBrandLight is what the rose keeps on a light page's surfaces, as
	// a mark and a control's fill: WCAG 1.4.11's 3:1. As text the page has
	// its ink (PrimaryInk), held to AA.
	coverBrandLight = 3.0
	// coverBrandFrame is what it keeps on the frame (aria.fm-4vgw.5), about
	// the middle of what the other light themes' frames give it.
	coverBrandFrame = 2.75
)

// CoverTokens returns the palette base wears under cover, and whether the
// cover gave one. When it did not, base comes back unchanged.
func CoverTokens(base Tokens, cover Cover) (Tokens, bool) {
	vib, ok := coverHue(cover)
	if !ok {
		return base, false
	}
	g := RgbToOklch(rgbOfColor(base.Background))
	light := g.L > 0.5

	// The ground: the theme's lightness under the cover's darkest color's
	// hue, so a cover's shadows set the room and its brights the accent.
	groundHue := vib.H
	if b := RgbToOklch(cover.Base); b.C >= 0.025 {
		groundHue = b.H
	}
	// What most of the cover looks like sets the room's hue and how much
	// color it may carry: a soft cover gives a soft room (aria.fm-kw5t.5).
	room := coverRoom(cover, light)
	if room.known && room.mean.C >= coverMeanHueChroma {
		groundHue = room.mean.H
	}
	gL, gC := max(g.L, coverGroundFloor), coverGroundChromaDark
	if light {
		// A pale cover darkens the page less as well as coloring it less,
		// or it would only gray it.
		gL, gC = g.L-max(0, g.L-coverGroundLight)*room.strength(), coverGroundChromaLight
	} else {
		gC *= muddyDamp(groundHue)
	}
	gC = room.cap(gL, gC)
	if light {
		gC = inGamut(oklch{L: gL, C: gC, H: groundHue}).C
	}
	// The ramp is derive's, from the tinted ground and the theme's own
	// text, and it must pass the validator every theme passes. A tint that
	// takes the brand's rose under what the theme gives it is eased off
	// until it does not (aria.fm-kw5t.3).
	var k Tokens
	found := false
	for _, ease := range []float64{1, 0.8, 0.6, 0.45, 0.3, 0.2} {
		// Eased toward the theme's own lightness as well: a ground lifted
		// off black is what takes the rose under AA on a dark theme.
		ground := OklchToRgb(oklch{L: g.L + (gL-g.L)*ease, C: gC * ease, H: groundHue})
		derived, warnings, err := Derive(ThemeDoc{Tier: "B", Anchors: ThemeAnchors{
			Background: ToHex(ground), Foreground: hexOfColor(base.Foreground),
		}})
		if err != nil || len(warnings) > 0 || len(ValidateTokens(derived, nil)) > 0 {
			return base, false
		}
		if k, err = PaletteFrom(derived); err != nil {
			return base, false
		}
		if brandReads(base, k, light) {
			found = true
			break
		}
	}
	if !found {
		// No tint of the ground keeps the brand reading: the theme's own
		// surfaces stay, and the cover shows in the wash and the glow.
		k = base
	}
	// What derive does not make stays the theme's.
	k.Destructive, k.DestructiveFg, k.Warning = base.Destructive, base.DestructiveFg, base.Warning
	k.Mark, k.MarkDot = base.Mark, base.MarkDot

	vib = goldNotOlive(vib, light)
	roomHue := vib.H
	if room.known && room.mean.C >= coverMeanHueChroma {
		roomHue = goldNotOlive(room.mean, light).H
	}
	k.Wash = coverWash(k, base, room, gL, light, roomHue)
	accent, fg, hover, ok := coverAccent(k, vib, light)
	if !ok {
		return base, false
	}
	_, _ = fg, hover
	// The brand stays: the rose accent, the like heart and the wordmark's
	// dot are aria.fm's own and mean the same thing under every cover. The
	// cover sets the room (ground, wash, the lyrics' glow), never the brand
	// (aria.fm-kw5t.3).
	k.Primary, k.PrimaryFg, k.PrimaryHover, k.Ring, k.PrimaryInk =
		base.Primary, base.PrimaryFg, base.PrimaryHover, base.Ring, base.PrimaryInk
	glowHue := RgbToOklch(rgbOfColor(accent)).H
	if room.known && room.mean.C >= coverMeanHueChroma {
		glowHue = roomHue
	}
	k.Glow = coverGlow(k, room, accent, glowHue, light)
	// What plays now takes the cover's accent, fitted to AA on every
	// surface (coverAccent): it describes the song (aria.fm-kw5t.4).
	k.Playing = accent
	return k, true
}

// coverRoomColor is what most of a cover looks like, which bounds the
// room's color: for its lightness, the room carries no more chroma than the
// cover does (with coverRoomSat's room), so a pale, dusty cover stays dusty
// on a dark ground instead of turning deep and rich, and a vivid one keeps
// the constants above as its ceiling (aria.fm-kw5t.5).
type coverRoomColor struct {
	mean  oklch
	known bool
	light bool
}

func coverRoom(c Cover, light bool) coverRoomColor {
	if c.Mean == (RGB{}) {
		return coverRoomColor{}
	}
	return coverRoomColor{mean: RgbToOklch(c.Mean), known: true, light: light}
}

// cap is chroma, held to the cover's own saturation at lightness L.
func (r coverRoomColor) cap(L, chroma float64) float64 {
	if !r.known {
		return chroma
	}
	// As colorful as the cover is, up to a vivid one, which keeps the
	// constants; and for its lightness no more saturated than the cover.
	sat := r.mean.C / max(r.mean.L, coverRoomMinL)
	return min(chroma*r.strength(), max(L, coverRoomMinL)*sat*coverRoomSat)
}

// strength is how much of the constants the cover earns, 1 for a vivid one.
func (r coverRoomColor) strength() float64 {
	if !r.known {
		return 1
	}
	least := coverRoomMinStrength
	if r.light {
		least = coverRoomMinStrengthLight
	}
	return min(1, max(least, r.mean.C/coverVividChroma))
}

// inGamut is c with only as much chroma as sRGB holds at its lightness and
// hue. Near white that is little, and past it the channels clip: a blue glow
// came out cyan (aria.fm-kw5t.7).
func inGamut(c oklch) oklch {
	for ; c.C > 0.004; c.C -= 0.002 {
		if got := RgbToOklch(OklchToRgb(c)); math.Abs(got.L-c.L) < 0.004 && math.Abs(got.C-c.C) < 0.004 {
			break
		}
	}
	return c
}

// brandReads reports whether the brand's rose and its ink read on k's
// surfaces at AA, or as well as on the theme's own, less coverBrandSlack. On
// a light page, where the rose is under AA to begin with and holding it
// there left no tint at all, it keeps coverBrandLight and its ink AA.
func brandReads(base, k Tokens, light bool) bool {
	if light {
		for _, on := range []style.Color{k.Background, k.Card, k.Secondary} {
			if contrastColors(base.Primary, on) < coverBrandLight || contrastColors(base.PrimaryInk, on) < coverAA {
				return false
			}
		}
		// The frame has the rose's marks on it and none of its text. It is
		// deep to stand apart from the page, so they keep a little less.
		return contrastColors(base.Primary, k.Chrome) >= coverBrandFrame
	}
	for _, on := range [][2]style.Color{{k.Background, base.Background}, {k.Card, base.Card}, {k.Chrome, base.Chrome}, {k.Secondary, base.Secondary}} {
		for _, ink := range []style.Color{base.Primary, base.PrimaryInk} {
			if r := contrastColors(ink, on[0]); r < coverAA && r < contrastColors(ink, on[1])-coverBrandSlack {
				return false
			}
		}
	}
	return true
}

// muddyDamp is how much of its chroma a dark tint keeps at hue: the
// yellows and yellow-greens (OKLCH 80 to 125 degrees), which in the dark
// read as olive and mud rather than as the cover, keep less, easing in
// and out of the band so neighboring hues do not jump.
func muddyDamp(hue float64) float64 {
	const lo, hi, edge, keep = 80.0, 125.0, 15.0, 0.45
	switch {
	case hue < lo-edge || hue > hi+edge:
		return 1
	case hue < lo:
		return 1 - (1-keep)*(hue-(lo-edge))/edge
	case hue > hi:
		return 1 - (1-keep)*((hi+edge)-hue)/edge
	}
	return keep
}

// goldNotOlive keeps a yellow or olive cover's accent from reading as
// acid (aria.fm-4vgw). Yellow is only yellow when it is very light: at the
// middle lightness an accent takes on a dark ground it is chartreuse, and
// on a light ground, where the accent must be dark, olive drab. So the
// yellows (OKLCH 94 to 108 degrees, easing out to 84 and 120) turn most of
// the way to gold, as a cover in those colors reads warm to the eye, and on
// a dark ground what is still yellow after the turn is lifted and softened
// to a butter. A true chartreuse, past 120, keeps its green; the edges of
// both bands ease, so neighboring covers do not jump.
func goldNotOlive(v oklch, light bool) oklch {
	if s := easedBand(v.H, 84, 94, 108, 120); s > 0 {
		v.H += (goldHue - v.H) * s * 0.8
	}
	if !light {
		if y := easedBand(v.H, 86, 96, 118, 130); y > 0 {
			v.L = max(v.L, 0.68+0.18*y)
			v.C *= 1 - 0.15*y
		}
	}
	return v
}

// goldHue is the OKLCH hue the yellows turn toward: a deep gold, short of
// amber.
const goldHue = 78.0

// easedBand is 1 inside [b, c], 0 outside (a, d), and linear between.
func easedBand(h, a, b, c, d float64) float64 {
	switch {
	case h <= a || h >= d:
		return 0
	case h < b:
		return (h - a) / (b - a)
	case h > c:
		return (d - h) / (d - c)
	}
	return 1
}

// coverHue is the cover's color: the most chromatic of its swatches,
// preferring the vibrant one when it is nearly as colorful, as the eye
// does. False for a gray cover.
func coverHue(c Cover) (oklch, bool) {
	vib, lit, base := RgbToOklch(c.Vibrant), RgbToOklch(c.Light), RgbToOklch(c.Base)
	best := vib
	for _, o := range []oklch{lit, base} {
		if o.C > best.C*1.35 {
			best = o
		}
	}
	return best, best.C >= coverMinChroma
}

// coverWash is the wash's far end: the ground a step toward the accent's
// hue, pulled back toward the ground until the page's text still reads
// over it.
func coverWash(k, base Tokens, room coverRoomColor, gL float64, light bool, hue float64) style.Color {
	// The brand's rose sits on the wash (the hero's Shuffle, the heart): it
	// reads there at AA, or as well as on the theme's own ground, less a
	// step no eye tells apart (aria.fm-kw5t.3).
	rose := min(coverAA, contrastColors(base.Primary, base.Background)-coverBrandSlack)
	step, chroma := coverWashLift, coverWashChromaDark
	if light {
		step, chroma, rose = -coverWashDropLight*room.strength(), coverWashChromaLight, coverBrandLight
	} else {
		chroma *= muddyDamp(hue)
	}
	for i := 0; i <= 20; i++ {
		f := 1 - float64(i)/20
		L := gL + step*f
		o := oklch{L: L, C: room.cap(L, chroma) * f, H: hue}
		if light {
			o = inGamut(o)
		}
		w := colorOfRGB(OklchToRgb(o))
		if contrastColors(k.Foreground, w) >= coverAA && contrastColors(k.MutedForeground, w) >= coverAA &&
			contrastColors(base.Primary, w) >= rose {
			return w
		}
	}
	return k.Background
}

// coverGlow is the wash steeped in the accent's hue: on a dark ground a
// step lighter and much more colorful, on a light one as light and more
// colorful, so the text over it keeps its contrast. Backed off toward the
// wash until the page's text and its secondary text still read over it.
func coverGlow(k Tokens, room coverRoomColor, accent style.Color, hue float64, light bool) style.Color {
	w, a := RgbToOklch(rgbOfColor(k.Wash)), RgbToOklch(rgbOfColor(accent))
	lift, chroma := coverGlowLift, coverGlowChromaDark
	if light {
		// Hardly lighter than the wash: higher, there is no room for the
		// color.
		lift, chroma = 0.008, coverGlowChromaLight
	}
	chroma = min(chroma, a.C)
	for i := 0; i <= 20; i++ {
		f := 1 - float64(i)/20
		L := w.L + lift*f
		c := min(w.C+(chroma-w.C)*f, room.cap(L, chroma))
		o := oklch{L: L, C: c, H: hue}
		if light {
			o = inGamut(o)
		}
		g := colorOfRGB(OklchToRgb(o))
		if contrastColors(k.Foreground, g) >= coverAA && contrastColors(k.MutedForeground, g) >= coverAA {
			return g
		}
	}
	return k.Wash
}

// coverAccent fits the cover's hue as an accent: walked away from the
// ground until it reads as text on every surface it is set on, and a label
// in near-white or near-black reads on it and on its hover.
func coverAccent(k Tokens, vib oklch, light bool) (accent, fg, hover style.Color, ok bool) {
	chroma := min(vib.C, coverAccentChroma)
	ink := colorOfRGB(OklchToRgb(oklch{L: 0.17, C: 0.02, H: vib.H}))
	white := style.RGB(255, 255, 255)
	surfaces := []style.Color{k.Background, k.Wash, k.Card, k.Chrome, k.Secondary}
	reads := func(c style.Color) bool {
		for _, s := range surfaces {
			if contrastColors(c, s) < coverAA || contrastColors(c, mixColors(s, c, coverTint)) < AAText {
				return false
			}
		}
		return true
	}
	// The walk starts at the cover's own lightness, kept to a band that
	// can carry color: a yellow is only yellow when it is light, and
	// fitted from a mid-tone it comes out olive. A dark ground walks it
	// up from there; a light one walks it down.
	from, to, step := min(max(vib.L, 0.68), 0.88), 0.97, 0.01
	if light {
		from, to, step = min(max(vib.L, 0.3), 0.62), 0.25, -0.01
	}
	for L := from; (step > 0 && L <= to) || (step < 0 && L >= to); L += step {
		c := colorOfRGB(OklchToRgb(oklch{L: L, C: chroma, H: vib.H}))
		if !reads(c) {
			continue
		}
		label, hoverL := ink, L+0.04
		if contrastColors(white, c) > contrastColors(ink, c) {
			label, hoverL = white, L-0.04
		}
		h := colorOfRGB(OklchToRgb(oklch{L: hoverL, C: chroma, H: vib.H}))
		if contrastColors(label, c) >= coverAA && contrastColors(label, h) >= coverAA {
			return c, label, h, true
		}
	}
	return style.Color{}, style.Color{}, style.Color{}, false
}

// TokensHex is a palette's themeable tokens as hex, the shape derive
// returns and the validator reads. The ramp's card is the one derive made:
// on a light ground neither the card nor the frame is (raiseLight).
func TokensHex(k Tokens) map[string]string {
	out := make(map[string]string, len(TokenFields))
	for name, field := range TokenFields {
		out[name] = hexOfColor(*field(&k))
	}
	if RgbToOklch(rgbOfColor(k.Background)).L > 0.5 {
		out["card"], out["popover"] = hexOfColor(k.ramp), hexOfColor(k.ramp)
	}
	return out
}

func rgbOfColor(c style.Color) RGB {
	return RGB{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}
}

func colorOfRGB(c RGB) style.Color {
	to := func(v float64) uint8 { return uint8(math.Round(clamp01(v) * 255)) }
	return style.RGB(to(c[0]), to(c[1]), to(c[2]))
}

func hexOfColor(c style.Color) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

func contrastColors(a, b style.Color) float64 { return Contrast(rgbOfColor(a), rgbOfColor(b)) }

// mixColors is b laid over a at t, as an alpha over an opaque ground.
func mixColors(a, b style.Color, t float64) style.Color {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t)) }
	return style.RGB(l(a.R, b.R), l(a.G, b.G), l(a.B, b.B))
}
