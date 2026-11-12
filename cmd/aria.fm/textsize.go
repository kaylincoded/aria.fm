package main

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// A textSize is one of Tailwind's text-* classes. A named step is a font
// size and the line height that comes with it:
//
//	.text-sm{font-size:var(--text-sm);
//	         line-height:var(--tw-leading,var(--text-sm--line-height))}
//
// with --text-sm--line-height: calc(1.25 / .875), a ratio of the size.
// MyGo hugs the glyphs unless a line height is set (14px text is 18 tall,
// 20 in the frontend), so a size put on without its line draws everything
// stacked a few pixels tight (aria.fm-i24e.19.38). The two travel together
// here, and on is the only way to size text: nothing else in the package
// calls FontSize on anything but an icon (TestTextIsSizedThroughTextSize).
//
// The line is a ratio, on MyGo's side as in CSS, and it inherits as one:
// text-[10px] under a text-sm parent is 10 × 20/14 tall, and 15 under the
// body's 1.5. So an arbitrary size (textPx) sets no line of its own and
// has to sit under the element its frontend ancestor's class is ported to.
// An explicit leading-* is a LineHeight after on, which replaces the
// step's. MyGo won't draw a line shorter than the font's ascent plus
// descent (about 1.2 × the size for Creato Display), which is where
// leading-none and the sign-in headline's leading-[1.04] stop short.
type textSize struct {
	px   float32 // font-size, in DIPs
	line float32 // line-height at that size, in DIPs; 0 inherits the ratio
}

// Tailwind v4's steps as the frontend uses them, and its one bare size.
var (
	text10   = textPx(10) // text-[10px]
	textXS   = textSize{12, 16}
	textSM   = textSize{14, 20}
	textBase = textSize{16, 24}
	textLG   = textSize{18, 28}
	textXL   = textSize{20, 28}
	text2XL  = textSize{24, 32}
	text3XL  = textSize{30, 36}
	text4XL  = textSize{36, 40}
	text6XL  = textSize{60, 60}
)

// textPx is text-[Npx]: the size alone, in the line ratio it inherits.
func textPx(px float32) textSize { return textSize{px: px} }

// on puts the class on e, which is a text or anything text inherits from.
func (z textSize) on(e ui.Element) ui.Element {
	e = e.FontSize(z.px)
	if z.line > 0 {
		e = e.LineHeight(z.line / z.px)
	}
	return e
}

// baseline is how far under the top of one of z's lines its baseline is,
// as Chromium places it: Creato Display's ascent and descent (0.95 and
// 0.238 em) each rounded to a pixel, and the leading that is left split
// with the odd half pixel below.
func (z textSize) baseline() float32 {
	round := func(v float32) float32 { return float32(math.Round(float64(v))) }
	ascent, descent := round(0.95*z.px), round(0.238*z.px)
	return float32(math.Floor(float64(z.line-ascent-descent)/2)) + ascent
}

// standing is the room above and below an inline box h tall that stands on
// the baseline of one of z's lines, which is where CSS puts an inline-flex
// box of icons: `.press` in a button that is not itself a flex container
// (globals.css's .icon-press). Such an icon-only button is a whole line
// tall, 24px in the body, with its glyph above the middle of it.
func (z textSize) standing(h float32) (above, below float32) {
	return max(z.baseline()-h, 0), z.line - z.baseline()
}

// holding is the room above and below a one-line inline-block set in
// inner (a <button class="text-sm"> left inline in a block) within the
// line of z it sits in: the two baselines meet, and the taller line shows
// around the shorter. In the body's line a text-sm button has 2 above and
// 2 below, a text-xs one 5 and 3.
func (z textSize) holding(inner textSize) (above, below float32) {
	return max(z.baseline()-inner.baseline(), 0), max(z.line-z.baseline()-(inner.line-inner.baseline()), 0)
}

// bodyTracking is globals.css's `body { letter-spacing: -0.01em }`. An em
// there is the body's own 16px, and what inherits is the length it comes
// to, not the em: every text is drawn 0.16px tight whatever its size,
// until a tracking-* class replaces it (a LetterSpacing in DIPs).
const bodyTracking = -0.01 * 16

// body puts what every text inherits from the document on e, the root of
// a tree: Creato Display, the foreground, the body's 16px in preflight's
// line-height 1.5 and the body's tracking. The shell's root is one such;
// MyGo builds an overlay (the palette, a dialog, a menu, the toasts)
// outside it, so each of those is another, or its text falls back to the
// theme's and to no line and no tracking at all. An overlay or a dialog
// that doesn't call it fails TestTextIsSizedThroughTextSize.
func (s *shell) body(e ui.Element) ui.Element {
	return textBase.on(e).Font(fontSans).TextColor(s.k.foreground).LetterSpacing(bodyTracking)
}
