package window

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The ground's wash and the lyrics view's glow, drawn without bands
// (aria.fm-4vgw.6). Each runs through some fifteen shades over the height of
// a window, and a screen of 8 bits to a color shows every one of them as a
// stripe with an edge. MyGo's gradients round to the nearest shade; here
// each pixel is rounded up or down by a fine fixed pattern, in the share
// that averages to the color between, and there is no edge to see.

// washStops is a wash's three colors, the middle one at mid of the way;
// round spreads them from a point as glowFill does, and not down the box.
type washStops struct {
	from, via, to style.Color
	mid           float32
	round         bool
}

// flat is whether there is nothing to draw: one color has no bands.
func (w washStops) flat() bool { return w.from == w.via && w.via == w.to }

// groundStops is the window's ground: the background, flat through the top
// band, where the pinned headers stand on the plain background, so no header
// shows a seam against what scrolls under it, then down to the wash's color.
func (s *Shell) groundStops() washStops {
	return washStops{from: s.k.Background, via: s.k.Background, to: s.k.Wash, mid: coverWashStart}
}

// glowStops is the lyrics view's glow.
func (s *Shell) glowStops() washStops {
	if s.k.Glow == s.k.Background {
		return washStops{}
	}
	return washStops{from: s.k.Glow, via: s.k.Wash, to: s.k.Background, mid: glowMid, round: true}
}

// fill is the same wash as MyGo's own gradient, which a renderer without a
// GPU is left with.
func (w washStops) fill() style.Attr {
	stops := []ui.GradientStop{{Color: w.from, At: 0}, {Color: w.via, At: w.mid}, {Color: w.to, At: 1}}
	if w.round {
		return ui.GradientFill(ui.RadialGradient{Center: ui.Point{X: glowX, Y: glowY}, Oklab: true, Stops: stops})
	}
	// Stops, not Start: MyGo's two-color gradient jumped at its Start in
	// the frames the tests draw.
	return ui.GradientFill(ui.LinearGradient{Angle: 180, Oklab: true, Stops: stops})
}

// glowX and glowY are the glow's center in its box, and glowMid where it
// has settled to the wash.
const glowX, glowY, glowMid = 0.5, 0.45, 0.6

var evenWash = shader.MustCompile(`package main

var From vec3
var Via vec3
var To vec3
var Mid float
var Round float  // 1 from Center outward, 0 down the box
var Center vec2

func lin(c vec3) vec3 {
	return mix(c/12.92, pow((c+0.055)/1.055, vec3(2.4)), step(vec3(0.04045), c))
}

func enc(c vec3) vec3 {
	return mix(c*12.92, 1.055*pow(max(c, vec3(0.0)), vec3(1.0/2.4))-0.055, step(vec3(0.0031308), c))
}

func lab(c vec3) vec3 {
	r := lin(c)
	m := pow(max(vec3(
		dot(r, vec3(0.4122214708, 0.5363325363, 0.0514459929)),
		dot(r, vec3(0.2119034982, 0.6806995451, 0.1073969566)),
		dot(r, vec3(0.0883024619, 0.2817188376, 0.6299787005))), vec3(0.0)), vec3(1.0/3.0))
	return vec3(
		dot(m, vec3(0.2104542553, 0.7936177850, -0.0040720468)),
		dot(m, vec3(1.9779984951, -2.4285922050, 0.4505937099)),
		dot(m, vec3(0.0259040371, 0.7827717662, -0.8086757660)))
}

func rgb(o vec3) vec3 {
	m := vec3(
		dot(o, vec3(1.0, 0.3963377774, 0.2158037573)),
		dot(o, vec3(1.0, -0.1055613458, -0.0638541728)),
		dot(o, vec3(1.0, -0.0894841775, -1.2914855480)))
	m = m * m * m
	return enc(vec3(
		dot(m, vec3(4.0767416621, -3.3077115913, 0.2309699292)),
		dot(m, vec3(-1.2684380046, 2.6097574011, -0.3413193965)),
		dot(m, vec3(-0.0041960863, -0.7034186147, 1.7076147010))))
}

// Interleaved-gradient noise, as the ambient field's dither.
func ign(p vec2) float {
	return fract(52.9829189 * fract(dot(p, vec2(0.06711056, 0.00583715))))
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	far := max(Center, 1.0-Center) * size
	t := mix(pos.y/size.y, length(pos-Center*size)/length(far), Round)
	a := mix(lab(From), lab(Via), clamp(t/Mid, 0.0, 1.0))
	col := rgb(mix(a, lab(To), clamp((t-Mid)/(1.0-Mid), 0.0, 1.0)))
	// Just under one step of 8 bits, so a flat stretch stays flat, and a
	// pattern of its own for each channel, so the three never step together.
	n := vec3(ign(dst.xy), ign(dst.xy+vec2(47.0, 17.0)), ign(dst.xy+vec2(113.0, 71.0)))
	return vec4(clamp(col+(n-0.5)*(0.98/255.0), 0.0, 1.0), 1.0)
}
`)

// evenly draws the wash stops reads over the gradient el has for a ground,
// under el's children: called first among them. Without a GPU the gradient
// stands, as a shader runs a pixel at a time there.
func (s *Shell) evenly(stops func() washStops) {
	now := bind(s, stops)
	el := ui.Box().Key("even-wash").PassThrough(true).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
	repaintOnTokens(el, now)
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		w := ui.Untrack(now)
		if w.flat() || !washAccelerated(p) {
			return
		}
		paintWash(p, r, w)
	})
}

// paintWash and washAccelerated are variables so a test can see what is
// drawn, and have it drawn on the CPU.
var (
	paintWash = func(p *ui.Painter, r ui.Rect, w washStops) {
		c := func(c style.Color) []float32 {
			return []float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
		}
		evenWash.Draw(p, r, shader.Options{Uniforms: map[string]any{
			"From": c(w.from), "Via": c(w.via), "To": c(w.to), "Mid": w.mid,
			"Round": boolFloat(w.round), "Center": []float32{glowX, glowY},
		}})
	}
	washAccelerated = (*ui.Painter).Accelerated
)
