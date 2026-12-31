package window

import (
	"image"
	"math"
	"slices"

	"golang.org/x/image/draw"
)

// node-vibrant 4.0.4, as lib/palette.ts runs it: the browser image scaled to
// at most 96 px a side, node-vibrant's default filter, the MMCQ quantizer at
// 64 colors and the default generator. The quantizer and the generator are
// ported line for line, quirks included, and testdata/vibrant holds the
// library's own output for the test to match: the generator's known slips
// (a LightMuted fallback that writes DarkVibrant, a Muted fallback that sets
// a lightness to a saturation target) are kept, since dropping them would
// change which colors a cover yields.

// swatch is @vibrant/color's Swatch: a color and how many pixels it stands
// for (0 for one the generator made up).
type swatch struct {
	rgb        [3]float64
	population int
	hsl        [3]float64
}

func newSwatch(rgb [3]float64, population int) *swatch {
	return &swatch{rgb: rgb, population: population, hsl: rgbToHsl(rgb)}
}

// vibrantPalette is the default generator's six swatches; nil where it found
// none.
type vibrantPalette struct {
	Vibrant, DarkVibrant, LightVibrant, Muted, DarkMuted, LightMuted *swatch
}

const (
	sigBits    = 5
	rShift     = 8 - sigBits
	colorCount = 64
)

// histogram is @vibrant/image's Histogram at 5 significant bits.
type histogram struct {
	hist                               []uint32
	rmin, rmax, gmin, gmax, bmin, bmax int
}

func colorIndex(r, g, b int) int { return r<<(2*sigBits) + g<<sigBits + b }

func newHistogram(pix []uint8) *histogram {
	h := &histogram{hist: make([]uint32, 1<<(3*sigBits)), rmin: math.MaxInt, gmin: math.MaxInt, bmin: math.MaxInt}
	for i := 0; i+3 < len(pix); i += 4 {
		if pix[i+3] == 0 {
			continue
		}
		r, g, b := int(pix[i])>>rShift, int(pix[i+1])>>rShift, int(pix[i+2])>>rShift
		h.hist[colorIndex(r, g, b)]++
		h.rmax, h.rmin = max(h.rmax, r), min(h.rmin, r)
		h.gmax, h.gmin = max(h.gmax, g), min(h.gmin, g)
		h.bmax, h.bmin = max(h.bmax, b), min(h.bmin, b)
	}
	return h
}

// vbox is @vibrant/quantizer-mmcq's VBox: a box in the 5-bit color cube.
type vbox struct {
	r1, r2, g1, g2, b1, b2 int
	h                      *histogram
	vol, cnt               int
	avgOK                  bool
	avgRGB                 [3]float64
}

func newVBox(r1, r2, g1, g2, b1, b2 int, h *histogram) *vbox {
	return &vbox{r1: r1, r2: r2, g1: g1, g2: g2, b1: b1, b2: b2, h: h, vol: -1, cnt: -1}
}

func (v *vbox) clone() *vbox { return newVBox(v.r1, v.r2, v.g1, v.g2, v.b1, v.b2, v.h) }

func (v *vbox) volume() int {
	if v.vol < 0 {
		v.vol = (v.r2 - v.r1 + 1) * (v.g2 - v.g1 + 1) * (v.b2 - v.b1 + 1)
	}
	return v.vol
}

func (v *vbox) count() int {
	if v.cnt < 0 {
		c := 0
		for r := v.r1; r <= v.r2; r++ {
			for g := v.g1; g <= v.g2; g++ {
				for b := v.b1; b <= v.b2; b++ {
					c += int(v.h.hist[colorIndex(r, g, b)])
				}
			}
		}
		v.cnt = c
	}
	return v.cnt
}

func (v *vbox) avg() [3]float64 {
	if !v.avgOK {
		const mult = 1 << (8 - sigBits)
		var ntot, rsum, gsum, bsum float64
		for r := v.r1; r <= v.r2; r++ {
			for g := v.g1; g <= v.g2; g++ {
				for b := v.b1; b <= v.b2; b++ {
					h := float64(v.h.hist[colorIndex(r, g, b)])
					if h == 0 {
						continue
					}
					ntot += h
					rsum += h * (float64(r) + 0.5) * mult
					gsum += h * (float64(g) + 0.5) * mult
					bsum += h * (float64(b) + 0.5) * mult
				}
			}
		}
		if ntot > 0 {
			v.avgRGB = [3]float64{math.Trunc(rsum / ntot), math.Trunc(gsum / ntot), math.Trunc(bsum / ntot)}
		} else {
			v.avgRGB = [3]float64{
				math.Trunc(mult * float64(v.r1+v.r2+1) / 2),
				math.Trunc(mult * float64(v.g1+v.g2+1) / 2),
				math.Trunc(mult * float64(v.b1+v.b2+1) / 2),
			}
		}
		v.avgOK = true
	}
	return v.avgRGB
}

// split cuts the box along its longest side at the median, as VBox.split:
// none for an empty box, a copy of itself for a box of one pixel.
func (v *vbox) split() []*vbox {
	count := v.count()
	if count == 0 {
		return nil
	}
	if count == 1 {
		return []*vbox{v.clone()}
	}
	rw, gw, bw := v.r2-v.r1+1, v.g2-v.g1+1, v.b2-v.b1+1
	maxw := max(rw, gw, bw)
	// The axis's bounds, and the pixels in the slab at each step along it.
	var lo, hi int
	var slab func(i int) int
	sum := func(r1, r2, g1, g2, b1, b2 int) int {
		s := 0
		for r := r1; r <= r2; r++ {
			for g := g1; g <= g2; g++ {
				for b := b1; b <= b2; b++ {
					s += int(v.h.hist[colorIndex(r, g, b)])
				}
			}
		}
		return s
	}
	axis := 'b'
	switch maxw {
	case rw:
		axis, lo, hi = 'r', v.r1, v.r2
		slab = func(i int) int { return sum(i, i, v.g1, v.g2, v.b1, v.b2) }
	case gw:
		axis, lo, hi = 'g', v.g1, v.g2
		slab = func(i int) int { return sum(v.r1, v.r2, i, i, v.b1, v.b2) }
	default:
		lo, hi = v.b1, v.b2
		slab = func(i int) int { return sum(v.r1, v.r2, v.g1, v.g2, i, i) }
	}
	accSum := make([]uint32, hi+1)
	total := 0
	for i := lo; i <= hi; i++ {
		total += slab(i)
		accSum[i] = uint32(total)
	}
	splitPoint := -1
	reverseSum := make([]uint32, len(accSum))
	for i, d := range accSum {
		if d == 0 {
			continue
		}
		if splitPoint < 0 && float64(d) > float64(total)/2 {
			splitPoint = i
		}
		reverseSum[i] = uint32(total) - d
	}
	// at reads accSum as a JS typed array does: 0 past either end.
	at := func(s []uint32, i int) uint32 {
		if i < 0 || i >= len(s) {
			return 0
		}
		return s[i]
	}
	d1, d2 := lo, hi
	left, right := splitPoint-d1, d2-splitPoint
	if left <= right {
		d2 = min(d2-1, int(float64(splitPoint)+float64(right)/2))
		d2 = max(0, d2)
	} else {
		d2 = max(d1, int(float64(splitPoint)-1-float64(left)/2))
		d2 = min(hi, d2)
	}
	for at(accSum, d2) == 0 {
		d2++
	}
	c2 := at(reverseSum, d2)
	for c2 == 0 && at(accSum, d2-1) != 0 {
		d2--
		c2 = at(reverseSum, d2)
	}
	a, b := v.clone(), v.clone()
	switch axis {
	case 'r':
		a.r2, b.r1 = d2, d2+1
	case 'g':
		a.g2, b.g1 = d2, d2+1
	default:
		a.b2, b.b1 = d2, d2+1
	}
	return []*vbox{a, b}
}

// pqueue is the quantizer's PQueue: sorted, stably as Array.sort is, only
// when read, and popped from the end.
type pqueue struct {
	contents []*vbox
	less     func(a, b *vbox) int
	sorted   bool
}

func (q *pqueue) push(v *vbox) { q.contents = append(q.contents, v); q.sorted = false }
func (q *pqueue) size() int    { return len(q.contents) }

func (q *pqueue) pop() *vbox {
	if !q.sorted {
		slices.SortStableFunc(q.contents, q.less)
		q.sorted = true
	}
	if len(q.contents) == 0 {
		return nil
	}
	v := q.contents[len(q.contents)-1]
	q.contents = q.contents[:len(q.contents)-1]
	return v
}

func splitBoxes(q *pqueue, target float64) {
	lastSize := q.size()
	for float64(q.size()) < target {
		v := q.pop()
		if v == nil || v.count() == 0 {
			break
		}
		parts := v.split()
		if len(parts) == 0 {
			break
		}
		q.push(parts[0])
		if len(parts) > 1 && parts[1].count() > 0 {
			q.push(parts[1])
		}
		if q.size() == lastSize {
			break
		}
		lastSize = q.size()
	}
}

// mmcq quantizes RGBA pixels (alpha 0 skipped) to at most colorCount
// swatches, largest box by count × volume first.
func mmcq(pix []uint8) []*swatch {
	h := newHistogram(pix)
	q := &pqueue{less: func(a, b *vbox) int { return a.count() - b.count() }}
	q.push(newVBox(h.rmin, h.rmax, h.gmin, h.gmax, h.bmin, h.bmax, h))
	splitBoxes(q, 0.75*colorCount)
	q2 := &pqueue{contents: q.contents, less: func(a, b *vbox) int { return a.count()*a.volume() - b.count()*b.volume() }}
	splitBoxes(q2, float64(colorCount-q2.size()))
	var out []*swatch
	for q2.size() > 0 {
		v := q2.pop()
		out = append(out, newSwatch(v.avg(), v.count()))
	}
	return out
}

// The default generator's targets.
const (
	targetDarkLuma          = 0.26
	maxDarkLuma             = 0.45
	minLightLuma            = 0.55
	targetLightLuma         = 0.74
	minNormalLuma           = 0.3
	targetNormalLuma        = 0.5
	maxNormalLuma           = 0.7
	targetMutesSaturation   = 0.3
	maxMutesSaturation      = 0.4
	targetVibrantSaturation = 1
	minVibrantSaturation    = 0.35
	weightSaturation        = 3
	weightLuma              = 6.5
	weightPopulation        = 0.5
)

func (p *vibrantPalette) selected(s *swatch) bool {
	return p.Vibrant == s || p.DarkVibrant == s || p.LightVibrant == s ||
		p.Muted == s || p.DarkMuted == s || p.LightMuted == s
}

func comparisonValue(sat, targetSat, luma, targetLuma float64, population, maxPopulation int) float64 {
	invert := func(v, t float64) float64 { return 1 - math.Abs(v-t) }
	var sum, weights float64
	for _, vw := range [][2]float64{
		{invert(sat, targetSat), weightSaturation},
		{invert(luma, targetLuma), weightLuma},
		{float64(population) / float64(maxPopulation), weightPopulation},
	} {
		if vw[0] == 0 || vw[1] == 0 || math.IsNaN(vw[0]) {
			continue // weightedMean's `if (!value || !weight)`
		}
		sum += vw[0] * vw[1]
		weights += vw[1]
	}
	return sum / weights
}

func (p *vibrantPalette) find(sw []*swatch, maxPop int, targetLuma, minLuma, maxLuma, targetSat, minSat, maxSat float64) *swatch {
	var best *swatch
	bestValue := 0.0
	for _, s := range sw {
		sat, l := s.hsl[1], s.hsl[2]
		if sat >= minSat && sat <= maxSat && l >= minLuma && l <= maxLuma && !p.selected(s) {
			v := comparisonValue(sat, targetSat, l, targetLuma, s.population, maxPop)
			if best == nil || v > bestValue {
				best, bestValue = s, v
			}
		}
	}
	return best
}

func defaultGenerator(sw []*swatch) *vibrantPalette {
	maxPop := 0
	for _, s := range sw {
		maxPop = max(maxPop, s.population)
	}
	p := &vibrantPalette{}
	p.Vibrant = p.find(sw, maxPop, targetNormalLuma, minNormalLuma, maxNormalLuma, targetVibrantSaturation, minVibrantSaturation, 1)
	p.LightVibrant = p.find(sw, maxPop, targetLightLuma, minLightLuma, 1, targetVibrantSaturation, minVibrantSaturation, 1)
	p.DarkVibrant = p.find(sw, maxPop, targetDarkLuma, 0, maxDarkLuma, targetVibrantSaturation, minVibrantSaturation, 1)
	p.Muted = p.find(sw, maxPop, targetNormalLuma, minNormalLuma, maxNormalLuma, targetMutesSaturation, 0, maxMutesSaturation)
	p.LightMuted = p.find(sw, maxPop, targetLightLuma, minLightLuma, 1, targetMutesSaturation, 0, maxMutesSaturation)
	p.DarkMuted = p.find(sw, maxPop, targetDarkLuma, 0, maxDarkLuma, targetMutesSaturation, 0, maxMutesSaturation)

	// _generateEmptySwatches, slips and all.
	relit := func(s *swatch, l float64) *swatch {
		return newSwatch(hslToRgb(s.hsl[0], s.hsl[1], l), 0)
	}
	if p.Vibrant == nil && p.DarkVibrant == nil && p.LightVibrant == nil {
		if p.DarkVibrant == nil && p.DarkMuted != nil {
			p.DarkVibrant = relit(p.DarkMuted, targetDarkLuma)
		}
		if p.LightVibrant == nil && p.LightMuted != nil {
			p.DarkVibrant = relit(p.LightMuted, targetDarkLuma)
		}
	}
	if p.Vibrant == nil && p.DarkVibrant != nil {
		p.Vibrant = relit(p.DarkVibrant, targetNormalLuma)
	} else if p.Vibrant == nil && p.LightVibrant != nil {
		p.Vibrant = relit(p.LightVibrant, targetNormalLuma)
	}
	if p.DarkVibrant == nil && p.Vibrant != nil {
		p.DarkVibrant = relit(p.Vibrant, targetDarkLuma)
	}
	if p.LightVibrant == nil && p.Vibrant != nil {
		p.LightVibrant = relit(p.Vibrant, targetLightLuma)
	}
	if p.Muted == nil && p.Vibrant != nil {
		p.Muted = relit(p.Vibrant, targetMutesSaturation)
	}
	if p.DarkMuted == nil && p.DarkVibrant != nil {
		p.DarkMuted = relit(p.DarkVibrant, targetMutesSaturation)
	}
	if p.LightMuted == nil && p.LightVibrant != nil {
		p.LightMuted = relit(p.LightVibrant, targetMutesSaturation)
	}
	return p
}

func rgbToHsl(rgb [3]float64) [3]float64 {
	r, g, b := rgb[0]/255, rgb[1]/255, rgb[2]/255
	mx, mn := max(r, g, b), min(r, g, b)
	var h, s float64
	l := (mx + mn) / 2
	if mx != mn {
		d := mx - mn
		if l > 0.5 {
			s = d / (2 - mx - mn)
		} else {
			s = d / (mx + mn)
		}
		switch mx {
		case r:
			h = (g - b) / d
			if g < b {
				h += 6
			}
		case g:
			h = (b-r)/d + 2
		case b:
			h = (r-g)/d + 4
		}
		h /= 6
	}
	return [3]float64{h, s, l}
}

func hslToRgb(h, s, l float64) [3]float64 {
	if s == 0 {
		return [3]float64{l * 255, l * 255, l * 255}
	}
	hue := func(p, q, t float64) float64 {
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		switch {
		case t < 1.0/6:
			return p + (q-p)*6*t
		case t < 1.0/2:
			return q
		case t < 2.0/3:
			return p + (q-p)*(2.0/3-t)*6
		}
		return p
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	return [3]float64{hue(p, q, h+1.0/3) * 255, hue(p, q, h) * 255, hue(p, q, h-1.0/3) * 255}
}

// vibrantFilter is node-vibrant's default filter: a pixel that is mostly
// transparent or nearly white is dropped (its alpha zeroed).
func vibrantFilter(pix []uint8) {
	for i := 0; i+3 < len(pix); i += 4 {
		r, g, b, a := pix[i], pix[i+1], pix[i+2], pix[i+3]
		if a < 125 || (r > 250 && g > 250 && b > 250) {
			pix[i+3] = 0
		}
	}
}

// maxDimension is lib/palette.ts's .maxDimension(96).
const maxDimension = 96

// albumPalette is lib/palette.ts's extract: the cover scaled down to at most
// 96 px a side (the browser's canvas does it bilinearly; so does this),
// quantized, and the swatches mapped onto the backdrop's three stops. ok is
// false where the cover yields no base or accent, as extract's null.
func albumPalette(img image.Image) (palette, bool) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return palette{}, false
	}
	if side := max(w, h); side > maxDimension {
		ratio := float64(maxDimension) / float64(side)
		w, h = max(1, int(float64(w)*ratio)), max(1, int(float64(h)*ratio))
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.BiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	// Before the filter, which drops the near-whites a pale cover is made
	// of: the mean is what the whole cover looks like.
	mean := coverMean(dst.Pix)
	vibrantFilter(dst.Pix)
	opaque := false
	for i := 3; i < len(dst.Pix); i += 4 {
		if dst.Pix[i] != 0 {
			opaque = true
			break
		}
	}
	if !opaque {
		return palette{}, false
	}
	p := defaultGenerator(mmcq(dst.Pix))
	out, ok := paletteStops(p)
	out.mean = mean
	return out, ok
}

// coverMean is the opaque pixels' average, in linear light so a cover half
// black and half white averages to the gray the eye sees, back in sRGB 0..1.
func coverMean(pix []uint8) [3]float32 {
	var sum [3]float64
	n := 0
	for i := 0; i+3 < len(pix); i += 4 {
		if pix[i+3] < 125 {
			continue
		}
		for c := 0; c < 3; c++ {
			sum[c] += srgbToLinear(float64(pix[i+c]) / 255)
		}
		n++
	}
	if n == 0 {
		return [3]float32{}
	}
	var out [3]float32
	for c := range out {
		out[c] = float32(linearToSrgb(sum[c] / float64(n)))
	}
	return out
}

func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func linearToSrgb(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

// paletteStops is extract's fallback chains and shaping: a darkened,
// tinted base and two accents.
func paletteStops(p *vibrantPalette) (palette, bool) {
	first := func(ss ...*swatch) *swatch {
		for _, s := range ss {
			if s != nil {
				return s
			}
		}
		return nil
	}
	base := first(p.DarkMuted, p.DarkVibrant, p.Muted)
	acc1 := first(p.Vibrant, p.LightVibrant, p.Muted)
	acc2 := first(p.LightVibrant, p.Muted, p.Vibrant)
	if base == nil || acc1 == nil || acc2 == nil {
		return palette{}, false
	}
	norm := func(s *swatch) [3]float32 {
		return [3]float32{float32(s.rgb[0] / 255), float32(s.rgb[1] / 255), float32(s.rgb[2] / 255)}
	}
	// Darken the base further for depth, then tint off black: "none of the
	// 'blacks' should be pure black".
	a := norm(base)
	for i := range a {
		a[i] = max(a[i]*0.5, 0.035)
	}
	return palette{a: a, b: norm(acc1), c: norm(acc2)}, true
}
