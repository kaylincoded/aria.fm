package window

import (
	"math"
	"strings"

	"github.com/egoist/mygo/style"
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
// 20 in a browser), so a size put on without its line draws everything
// stacked a few pixels tight (aria.fm-i24e.19.38). The two travel together
// here, and on is the only way to size text: nothing else in the package
// calls FontSize on anything but an icon (TestTextIsSizedThroughTextSize).
//
// The line is a ratio, on MyGo's side as in CSS, and it inherits as one:
// text-[10px] under a text-sm parent is 10 × 20/14 tall, and 15 under the
// body's 1.5. So an arbitrary size (textPx) sets no line of its own and
// has to sit under the element its TSX ancestor's class is ported to.
// An explicit leading-* is a LineHeight after on, which replaces the
// step's. MyGo won't draw a line shorter than the font's ascent plus
// descent (about 1.2 × the size for Creato Display), which is where
// leading-none stops short, and why the sign-in headline is set by
// setLines instead.
type textSize struct {
	px   float32 // font-size, in DIPs
	line float32 // line-height at that size, in DIPs; 0 inherits the ratio
}

// Tailwind v4's steps as the 0.8.x app used them, and its one bare size.
var (
	text10   = textPx(10) // text-[10px]
	textXS   = textSize{12, 16}
	textSM   = textSize{14, 20}
	textBase = textSize{16, 24}
	textLG   = textSize{18, 28}
	textXL   = textSize{20, 28}
	text2XL  = textSize{24, 32}
	text4XL  = textSize{36, 40}
	text6XL  = textSize{60, 60}
)

// textPx is text-[Npx]: the size alone, in the line ratio it inherits.
func textPx(px float32) textSize { return textSize{px: px} }

// on puts the class on e, which is a text or anything text inherits from.
func (z textSize) on(e ui.Element) ui.Element {
	if z.line > 0 {
		return e.Style(style.Font(fontFor(z.px)), style.FontSize(z.px), style.LineHeight(z.line/z.px))
	}
	return e.Style(style.Font(fontFor(z.px)), style.FontSize(z.px))
}

// onBy is on for a class that follows state, such as a step that changes
// at a breakpoint: size is read in a binding, and the line height follows
// it. The sizes it returns are named steps, each with its line
// (aria.fm-gt8g).
func onBy(e ui.Element, size func() textSize) ui.Element {
	return e.Style(style.Font(func() string { return fontFor(size().px) }), style.FontSize(func() float32 { return size().px }), style.LineHeight(func() float32 {
		z := size()
		return z.line / z.px
	}))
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

// setLines is the one exception to on: it draws text in lines exactly
// z.line apart, which no setting asks of MyGo. A line there is never
// shorter than its fonts' ascent plus descent
//
//	line.Height = max(m.lineHeight, line.Ascent+line.Descent)
//
// (internal/text/layout.go, v0.7.3 and still in v0.8.3), and on Linux the
// two are whole pixels rounded up. So the sign-in headline's
// leading-[1.04] came out 60 a line at 50px for the 0.8.x app's 52
// (aria.fm-i24e.28). It is for a known text in a known place, that
// headline, and not another way to size text. The same floor under a run in a fallback font (a CJK name in
// a text-sm row) stays MyGo's.
//
// The lines are the engine's own: the text is shaped at wrap, the width it
// would wrap at as an element, and broken where the engine breaks it. Each
// line then has a box z.line tall, with its baseline where Chromium puts
// one, as read off its renders of both stages (aria.fm-i24e.28):
//
//   - the leading, negative here, is split above and below the font's
//     ascent and descent (baseline), at the size the text is zoomed to: a
//     zoomed page is a larger font, with its own rounded ascent;
//   - the top of the text is rounded to a pixel of the zoomed page before
//     it is painted, and the baseline is a whole ascent under that;
//   - a display's scale magnifies the result: at 2x the baseline is twice
//     where it is at 1x, not the larger font's own.
//
// MyGo snaps the baseline it is given instead, each system's engine its
// own way (down on Linux, up on macOS), so it is handed one that is on a
// device pixel already.
//
// What comes back is one box the lines are painted into, labeled with the
// whole text: a single heading to assistive technology and to a test's
// HasText, as the <h2> is. sp carries the font, weight, tracking and
// color in its Style; its Text and size are set here.
//
// The lines are shaped once, as the element is made: a caller whose text or
// wrap follows the window makes it anew as they change (aria.fm-gt8g).
func (z textSize) setLines(text string, wrap float32, sp ui.Span) ui.Element {
	c := ui.Current()
	sp.Text, sp.Style = text, style.Of(sp.Style, style.FontSize(z.px))
	// The base is the span's own font: a line's ascent is the larger of the
	// base's and its runs', so a size alone, in the system font, made the
	// rise too tall and set the lines 0.84 DIP high, a device pixel on a
	// HiDPI Mac (aria.fm-gt8g.22).
	base := sp.Style
	type line struct {
		sp   ui.Span
		rise float32 // from the top of the line as MyGo draws it to its baseline
	}
	var lines []line
	var width float32
	runes := []rune(text)
	for _, l := range ui.ShapeRichText([]ui.Span{sp}, base, wrap).Lines {
		ls := sp
		// The space a line was broken at takes no room. A line's Start and
		// End count runes.
		ls.Text = strings.TrimRight(string(runes[l.Start:l.End]), " ")
		m := ui.ShapeRichText([]ui.Span{ls}, base, 0)
		width = max(width, m.Width)
		// MyGo centers a line's ascent and descent in its height.
		lines = append(lines, line{ls, (m.Height-l.Ascent-l.Descent)/2 + l.Ascent})
	}
	halfUp := func(v float32) float32 { return float32(math.Floor(float64(v) + 0.5)) }
	return ui.Column().Label(text).Style(style.NoShrink(true), style.Width(width), style.Height(float32(len(lines))*z.line)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			// r is in the content's DIPs: zoom of the page's pixels to
			// one, and scale device pixels. The zoom is read as it paints:
			// a zoom step lays the page out, and so paints it, again.
			zoom := ui.Untrack(c.Zoom)
			scale := p.Scale()
			under := textSize{z.px * zoom, z.line * zoom}.baseline()
			for i, l := range lines {
				onPage := halfUp((r.Y+float32(i)*z.line)*zoom) + under
				p.RichText(r.X, halfUp(onPage*scale/zoom)/scale-l.rise, 0, l.sp)
			}
		})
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
func (s *Shell) body(e ui.Element) ui.Element {
	k := &s.k
	return textBase.on(e).Style(style.TextColor(s.color(func() style.Color { return k.Foreground })), style.LetterSpacing(bodyTracking))
}

// hoverFill is a background of base that turns hover under the pointer,
// both theme colors read in one binding: a state's attributes are
// constants, so the Hover is remade as the theme moves (aria.fm-gt8g). A
// nil base leaves the element clear until it is hovered.
func (s *Shell) hoverFill(base, hover func() style.Color) style.Attr {
	return style.Dynamic(bind(s, func() style.Attr {
		if base == nil {
			return style.Hover(style.Background(hover()))
		}
		return style.Of(style.Background(base()), style.Hover(style.Background(hover())))
	}))
}

// themed is style.Dynamic of attributes made from Shell state, the theme's
// colors most of all, for the states (Hover, GroupHover) whose attributes
// must be constants (aria.fm-gt8g).
func (s *Shell) themed(fn func() style.Attr) style.Attr {
	return style.Dynamic(bind(s, fn))
}
