package main

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/norm"

	"aria.fm/internal/theme"
)

// themeForeground is text-foreground for the frame being built: the active
// theme's foreground, which the shell sets as each frame starts (view),
// after a theme's cross-fade has stepped. Emph steps a muted line's match
// up to it, and the spans are built by callers that hold no shell
// (aria.fm-i24e.19.36).
var themeForeground = theme.AriaTokens.Foreground

// emph is lib/libraryFilter's Emph: text with the first match of q set
// apart — semibold, or for muted text medium in the foreground color. q is
// already normalized, as normQuery leaves it.
func emph(text, q string, ink style.Color, muted bool) ui.Element {
	spans := emphSpans(text, q, ink, muted)
	if len(spans) == 1 {
		return ui.Text(text).Style(style.TextColor(ink))
	}
	return ui.Spans(spans)
}

// emphSpans is emph's spans, for the lines that carry something after the
// emphasized text — a card's release year after its artists.
func emphSpans(text, q string, ink style.Color, muted bool) []ui.Span {
	i, j := foldIndex(text, q)
	if i < 0 {
		return []ui.Span{{Text: text, Style: style.TextColor(ink)}}
	}
	hi := ui.Span{Text: text[i:j], Style: style.Of(style.TextColor(ink), style.FontWeight(600))}
	if muted {
		hi.Style = style.Of(style.TextColor(themeForeground), style.FontWeight(500))
	}
	return []ui.Span{{Text: text[:i], Style: style.TextColor(ink)}, hi, {Text: text[j:], Style: style.TextColor(ink)}}
}

// normQuery is lib/libraryFilter's: lowercased, NFD with the combining
// marks of U+0300 to U+036F dropped, and the Latin letters that decompose to
// nothing folded by hand, so "Beyoncé" matches a typed "beyonce" and
// "Lø Spirit" a typed "lo spirit" (aria.fm-d6m). Marks outside that block
// stay, decomposed as NFD leaves them: a dakuten or an anusvara is part of
// the word.
func normQuery(s string) string {
	s = strings.ToLower(s)
	if isASCII(s) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteString(foldRune(r))
	}
	return b.String()
}

// foldIndex finds q in text's normalized form and returns the bounds of
// the run that matched in text itself. Folding moves the offsets — a
// stripped mark is bytes the normalized string doesn't have — so the match
// is walked back to the source rune that produced it rather than sliced at
// the normalized index, which in Go would cut a rune in half. q must
// already be normQuery'd. It returns -1 for no match.
func foldIndex(text, q string) (start, end int) {
	if q == "" {
		return -1, -1
	}
	if isASCII(text) {
		i := strings.Index(strings.ToLower(text), q)
		if i < 0 {
			return -1, -1
		}
		return i, i + len(q)
	}
	// at[i] is the offset in text of the rune that wrote normalized byte i,
	// and after[i] the offset just past that rune.
	var folded strings.Builder
	at, after := make([]int, 0, len(text)+1), make([]int, 0, len(text)+1)
	for i, r := range text {
		f := foldRune(unicode.ToLower(r))
		folded.WriteString(f)
		for range len(f) {
			at, after = append(at, i), append(after, i+utf8.RuneLen(r))
		}
	}
	i := strings.Index(folded.String(), q)
	if i < 0 {
		return -1, -1
	}
	return at[i], after[i+len(q)-1]
}

// foldRune is normQuery for one rune, already lowercased.
func foldRune(r rune) string {
	if r < utf8.RuneSelf {
		return string(r)
	}
	if f, ok := latinFold[r]; ok {
		return f
	}
	var b strings.Builder
	for _, d := range norm.NFD.String(string(r)) {
		// v0.8.2's strip was /[\u0300-\u036f]/g, the Combining Diacritical
		// Marks block, not every nonspacing mark.
		if d >= 0x0300 && d <= 0x036F {
			continue
		}
		b.WriteRune(d)
	}
	return b.String()
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// spaceWidth is the advance of a space in the app's sans at size, in the
// body's tracking as every character is: what a text's trailing space
// would have taken, had it taken any.
func spaceWidth(size float32) float32 {
	return measure("a a", size, 0) - measure("aa", size, 0)
}

// measure is the width of one line of text in the app's sans at size and
// weight, in the body's tracking: c.MeasureText's place in 1.0 is
// ui.ShapeText, which takes a style rather than a span.
func measure(text string, size float32, weight style.Weight) float32 {
	st := style.Of(style.Font(fontSans), style.FontSize(size), style.LetterSpacing(bodyTracking))
	if weight != 0 {
		st = style.Of(st, style.FontWeight(weight))
	}
	return ui.ShapeText(text, st, 0).Width
}

// latinFold are the precomposed Latin letters with no canonical NFD
// decomposition, which the combining-mark strip therefore leaves intact.
var latinFold = map[rune]string{
	'ø': "o", 'đ': "d", 'ð': "d", 'ł': "l", 'ħ': "h",
	'ŧ': "t", 'ı': "i", 'ß': "ss", 'æ': "ae", 'œ': "oe", 'þ': "th",
}
