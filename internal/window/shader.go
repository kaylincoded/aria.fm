package window

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// ShaderBackdrop.tsx: the ambient album-art gradient, the headline shader
// from docs/motion-and-shaders.md §3.1. A slow, organic color field sampled
// from the now-playing cover, so the detail backdrop "breathes" the album's
// palette.
//
// The web component is one WebGL context drawing a fullscreen triangle under
// a CSS mix-blend-mode; here one compiled shader fills the element's
// rectangle, and the blend reads what the window drew behind it
// (backdropSample), which is what mix-blend-mode composites against and what
// ui has no element property for.
//
// Perf guardrails (§5): the field only asks for frames while it is drawn, so
// a hidden backdrop costs nothing at all — an element out of view is not
// painted, and an unpainted one asks for no frame. The time delta is clamped
// so a window that stopped painting can't make the field jump on its next
// frame, and ReduceMotion freezes it to a single static frame. Where the
// frame draws on the CPU (p.Accelerated false) nothing is drawn, as the
// component leaves the static photo/scrim fallback in place without WebGL:
// package shader runs one pixel at a time there, and this covers the window.

// palette is lib/palette.ts's Palette: the three stops the field pools, each
// a 0..1 RGB triple as the shader takes it.
type palette struct {
	a, b, c [3]float32
	// mean is the whole cover averaged by area, what most of it looks like:
	// color from the cover bounds its room by it (aria.fm-kw5t.5). The
	// shader does not read it; zero where unknown.
	mean [3]float32
}

// defaultPalette is the component's DEFAULT: a calm deep slate, used before a
// palette resolves.
var defaultPalette = palette{
	a: [3]float32{0.04, 0.045, 0.06},
	b: [3]float32{0.09, 0.10, 0.14},
	c: [3]float32{0.06, 0.07, 0.10},
}

// ambientField is the component's vertex+fragment pair: Ashima 3D simplex
// noise (public domain) and the Stripe-style color pooling, with the blend
// against the backdrop that mixBlendMode did in CSS.
var ambientField = shader.MustCompile(`package main

var Time float
var Audio float   // reserved for P2 audio reactivity; 0 for now
var ColorA vec3   // dark base
var ColorB vec3   // primary accent
var ColorC vec3   // secondary accent
var Opacity float // the canvas's CSS opacity
var Screen float  // 1 for mix-blend-mode: screen, 0 for normal
var Lead vec2     // how much of the field's box lies before the rectangle drawn, in DIPs
var Trail vec2    // and how much after it

// Go has no overloading, so Ashima's two mod289 are named apart.
func mod289v3(x vec3) vec3 { return x - floor(x*(1.0/289.0))*289.0 }
func mod289v4(x vec4) vec4 { return x - floor(x*(1.0/289.0))*289.0 }
func permute(x vec4) vec4  { return mod289v4(((x*34.0)+1.0)*x) }

func taylorInvSqrt(r vec4) vec4 { return 1.79284291400159 - 0.85373472095314*r }

func snoise(v vec3) float {
	C := vec2(1.0/6.0, 1.0/3.0)
	D := vec4(0.0, 0.5, 1.0, 2.0)
	i := floor(v + dot(v, C.yyy))
	x0 := v - i + dot(i, C.xxx)
	g := step(x0.yzx, x0.xyz)
	l := 1.0 - g
	i1 := min(g.xyz, l.zxy)
	i2 := max(g.xyz, l.zxy)
	x1 := x0 - i1 + C.xxx
	x2 := x0 - i2 + C.yyy
	x3 := x0 - D.yyy
	i = mod289v3(i)
	p := permute(permute(permute(
		i.z+vec4(0.0, i1.z, i2.z, 1.0))+
		i.y+vec4(0.0, i1.y, i2.y, 1.0))+
		i.x+vec4(0.0, i1.x, i2.x, 1.0))
	n := 0.142857142857
	ns := n*D.wyz - D.xzx
	j := p - 49.0*floor(p*ns.z*ns.z)
	jx := floor(j * ns.z)
	jy := floor(j - 7.0*jx)
	x := jx*ns.x + ns.yyyy
	y := jy*ns.x + ns.yyyy
	h := 1.0 - abs(x) - abs(y)
	b0 := vec4(x.xy, y.xy)
	b1 := vec4(x.zw, y.zw)
	s0 := floor(b0)*2.0 + 1.0
	s1 := floor(b1)*2.0 + 1.0
	sh := -step(h, vec4(0.0))
	a0 := b0.xzyw + s0.xzyw*sh.xxyy
	a1 := b1.xzyw + s1.xzyw*sh.zzww
	p0 := vec3(a0.xy, h.x)
	p1 := vec3(a0.zw, h.y)
	p2 := vec3(a1.xy, h.z)
	p3 := vec3(a1.zw, h.w)
	norm := taylorInvSqrt(vec4(dot(p0, p0), dot(p1, p1), dot(p2, p2), dot(p3, p3)))
	p0 *= norm.x
	p1 *= norm.y
	p2 *= norm.z
	p3 *= norm.w
	m := max(0.6-vec4(dot(x0, x0), dot(x1, x1), dot(x2, x2), dot(x3, x3)), 0.0)
	m = m * m
	return 42.0 * dot(m*m, vec4(dot(p0, x0), dot(p1, x1), dot(p2, x2), dot(p3, x3)))
}

// Interleaved-gradient noise — one-line, texture-free dither (§3.2).
func ign(p vec2) float {
	return fract(52.9829189 * fract(dot(p, vec2(0.06711056, 0.00583715))))
}

func Fragment(dst vec4, pos vec2) vec4 {
	// The canvas is the field's whole box; what is drawn is the part of it
	// that shows (fieldPart), all of it unless Lead and Trail say otherwise.
	size := Lead + rectSize() + Trail
	uv := (pos + Lead) / size

	// Aspect-correct so pools stay round on wide windows.
	p := uv
	p.x *= size.x / size.y

	// Slow time (proposal: speed reads as premium when slow). Audio nudges it.
	t := Time * 0.05 * (1.0 + Audio*0.4)

	// Low spatial frequency, two layers at different scales/phases.
	n1 := snoise(vec3(p*1.5, t))
	n2 := snoise(vec3(p*2.4+7.3, t*0.8+3.1))

	col := ColorA

	// Sparse soft pools: smoothstep-gate then pow so accents appear in a few
	// soft blooms rather than an even wash (the Stripe recipe).
	m1 := pow(smoothstep(0.0, 0.75, n1), 3.0)
	col = mix(col, ColorB, m1*0.85)

	m2 := pow(smoothstep(0.10, 0.85, n2), 4.0)
	col = mix(col, ColorC, m2*0.65)

	// Radial fade toward the base at the edges — bleed, not a hard rectangle.
	// The CSS reads smoothstep(1.15, 0.25, d); edge0 > edge1 is undefined in
	// GLSL, so the identical descending ramp is written the defined way.
	vig := 1.0 - smoothstep(0.25, 1.15, length(uv-0.5))
	col = mix(ColorA, col, vig)

	// Reserved audio swell (no-op while Audio == 0).
	col += col * Audio * 0.12

	// Anti-banding dither: +-1/2 of one 8-bit step.
	col += (1.0/255.0)*ign(dst.xy) - (0.5 / 255.0)

	// Subtle animated film grain.
	col += (ign(dst.xy+fract(Time)*100.0) - 0.5) * 0.022

	// mix-blend-mode over the layers behind, then the canvas's opacity.
	back := backdropSample(pos).rgb
	blended := mix(col, 1.0-(1.0-back)*(1.0-col), Screen)
	return vec4(mix(back, blended, Opacity), 1.0)
}
`)

// shaderField is what the component keeps across frames in refs: the colors
// the per-frame lerp chases, where the lerp has got to, and the field's own
// clock.
type shaderField struct {
	cur    palette
	target palette
	time   float64
	last   time.Time
}

// shaderBackdrop is ShaderBackdrop.tsx. key tells one backdrop's field from
// another's, as the component's refs belong to its instance; colors is the
// target palette, followed as it changes, nil while a cover's palette is
// still resolving (the field then holds its current colors rather than
// snapping to the default); screen is blendMode "screen" rather than
// "normal", and opacity the canvas's.
func (s *Shell) shaderBackdrop(key string, colors func() *palette, screen bool, opacity float32) {
	st := featureState(s, "shader:"+key, func() *shaderField {
		return &shaderField{cur: defaultPalette, target: defaultPalette}
	})
	// pointer-events-none: the field is behind the page and takes nothing.
	field := ui.Box().Key("shader-"+key).Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0))
	// A new palette, or the window's focus changing, paints the field
	// again: a field at rest asks for no frames, so the change has to wake
	// it, as the component's wake does.
	ui.Watch(bind(s, func() shaderWake {
		w := shaderWake{blurred: s.windowBlurred}
		if p := colors(); p != nil {
			w.target, w.known = *p, true
		}
		return w
	}), func(w, _ shaderWake) {
		if w.known {
			st.target = w.target
		}
		field.Repaint()
	})
	field.Draw(func(p *ui.Painter, r ui.Rect) {
		if !fieldAccelerated(p) {
			return // the static photo/scrim fallback, as without WebGL
		}
		reduced := p.ReduceMotion()
		// "rAF paused on document.hidden and window blur": MyGo already
		// holds the frames of a window nothing of which shows, and the blur
		// is the shell's to tell (watchWindowFocus). Unfocused, the field is
		// painted as it stood and asks for nothing, where it used to run the
		// GPU at the display's rate behind whatever the listener was doing
		// instead (aria.fm-i24e.19.43).
		if s.windowBlurred {
			// No tick: the clock and the colors hold, and the delta starts
			// over when the loop does, as onFocus's `last = 0`, so the
			// field doesn't jump on the way back.
			st.last = time.Time{}
			st.draw(p, r, screen, opacity)
			return
		}
		now := p.Now()
		dt := 0.016
		if !st.last.IsZero() {
			// Clamped, so a window that stopped painting can't jump the field.
			dt = min(now.Sub(st.last).Seconds(), 0.05)
		}
		st.last = now
		if !reduced {
			st.time += dt
		}
		// Snap when reduced (no continuous loop to smooth over), else ease.
		k := float32(1)
		if !reduced {
			k = min(float32(dt)*2.5, 1)
		}
		settled := st.lerp(k)
		st.draw(p, r, screen, opacity)
		// Reduced motion: stop once the colors have settled — a new palette
		// starts the frames again (the Watch above repaints it).
		if reduced && settled {
			return
		}
		p.AnimationFrame()
	})
}

// shaderWake is what repaints a field at rest: the palette it chases, if
// one is known, and whether the window is blurred.
type shaderWake struct {
	target  palette
	known   bool
	blurred bool
}

// draw paints the field as it stands: the part of its box r that shows.
func (f *shaderField) draw(p *ui.Painter, r ui.Rect, screen bool, opacity float32) {
	part := fieldPart(r, p.Visible())
	if part.W <= 0 || part.H <= 0 {
		return
	}
	fieldPaint(p, part, shader.Options{Uniforms: map[string]any{
		"Time":    f.time,
		"ColorA":  f.cur.a[:],
		"ColorB":  f.cur.b[:],
		"ColorC":  f.cur.c[:],
		"Opacity": opacity,
		"Screen":  boolFloat(screen),
		"Lead":    []float32{part.X - r.X, part.Y - r.Y},
		"Trail":   []float32{r.X + r.W - part.X - part.W, r.Y + r.H - part.Y - part.H},
	}})
}

// fieldClear is how far short of a clip that cuts its box at the bottom the
// field stops, in DIPs.
//
// The hero's field is laid out over the window's height from the top of the
// stage, as the component's canvas is, so its box runs on under the
// now-playing bar, where the stage's clip hides it. MyGo's renderers redraw
// a frame only where its scene changed, but a shader that reads its backdrop
// is redrawn whole once a change touches the rectangle it was given, clipped
// or not (scene.Differ.AddBackdrops in v0.7.3): the seek line's two pixels
// at the bar's top edge lay inside the field's, so every frame of a playing
// track redrew the whole field, focused or not, and stopping the field for
// an unfocused window saved nothing while music played (aria.fm-i24e.19.43,
// aria.fm-i24e.24). Drawn only where it shows, and this far from the edge
// the bar begins at, the line's frames no longer reach it: a changed
// operation counts for two pixels beyond its box, five under a transform,
// and an effect's backdrop for one beyond its own. The band left out is the
// last of the scrim, which ends on the opaque page color there.
const fieldClear = 6

// fieldPart is the part of the field's box that the clip vis leaves, less
// fieldClear where vis cuts it at the bottom.
func fieldPart(box, vis ui.Rect) ui.Rect {
	x0, y0 := max(box.X, vis.X), max(box.Y, vis.Y)
	x1, y1 := min(box.X+box.W, vis.X+vis.W), min(box.Y+box.H, vis.Y+vis.H)
	if y1 < box.Y+box.H {
		y1 -= fieldClear
	}
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// fieldPaint draws the compiled field. A variable so a test can see where
// and with what it is drawn without running it a pixel at a time.
var fieldPaint = func(p *ui.Painter, r ui.Rect, o shader.Options) { ambientField.Draw(p, r, o) }

// fieldAccelerated is Painter.Accelerated: whether the field draws at all.
// A variable so a test can have it draw on the CPU and see what it asks for.
var fieldAccelerated = (*ui.Painter).Accelerated

// windowFocusEvents is what watchWindowFocus listens to of a mygo.Window.
type windowFocusEvents interface {
	OnFocus(fn func()) (off func())
	OnBlur(fn func()) (off func())
}

// watchWindowFocus is ShaderBackdrop.tsx's window blur and focus listeners:
// it keeps shell.windowBlurred, through update so what follows it (the
// field's repaint) sees the change. The listeners run on the main thread.
func watchWindowFocus(w windowFocusEvents, s *Shell, update func(func())) {
	w.OnBlur(func() { update(func() { s.windowBlurred = true }) })
	w.OnFocus(func() {
		update(func() { s.windowBlurred = false })
		// The service is asked seldom while nobody looks (aria.fm-bgo2).
		if b, ok := s.b.(interface{ LookAgain() }); ok {
			b.LookAgain()
		}
	})
}

// lerp walks each color channel k of the way to its target, and reports
// whether every one has arrived.
func (f *shaderField) lerp(k float32) bool {
	settled := true
	for _, pair := range [][2]*[3]float32{{&f.cur.a, &f.target.a}, {&f.cur.b, &f.target.b}, {&f.cur.c, &f.target.c}} {
		cur, to := pair[0], pair[1]
		for i := range 3 {
			d := to[i] - cur[i]
			if d > 0.0015 || d < -0.0015 {
				settled = false
			}
			cur[i] += d * k
		}
	}
	return settled
}

func boolFloat(b bool) float32 {
	if b {
		return 1
	}
	return 0
}
