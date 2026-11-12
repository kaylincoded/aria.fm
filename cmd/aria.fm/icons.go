package main

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// The frontend's lucide glyphs come from icons_gen.go, made from
// lucide-react by the frontend's own imports (tools/genicons.py), so a glyph
// a page uses is named as its TSX names it, in kebab case: <Mic2> is
// "mic-2", <MoreHorizontal> "more-horizontal".

var strokedIcons, filledIcons = map[string]*ui.SVG{}, map[string]*ui.SVG{}

// icon is a glyph as lucide draws it, stroked in the text color.
func icon(name string) *ui.SVG { return glyph(name, false) }

// solidIcon is the same shape filled, as fill="currentColor" draws it.
func solidIcon(name string) *ui.SVG { return glyph(name, true) }

func glyph(name string, filled bool) *ui.SVG {
	set, fill := strokedIcons, "none"
	if filled {
		set, fill = filledIcons, "currentColor"
	}
	if svg, ok := set[name]; ok {
		return svg
	}
	body, ok := lucideGen[name]
	if !ok {
		panic("native: no lucide glyph " + name + " (run tools/genicons.py after importing it in the frontend)")
	}
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="` + fill + `" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
	set[name] = svg
	return svg
}

// thinIcon is a glyph at a stroke width other than lucide's 2, as
// strokeWidth={1.25} draws it.
func thinIcon(name string, width float32) *ui.SVG {
	w := strconv.FormatFloat(float64(width), 'g', -1, 32)
	key := name + "@" + w
	if svg, ok := strokedIcons[key]; ok {
		return svg
	}
	body, ok := lucideGen[name]
	if !ok {
		panic("native: no lucide glyph " + name + " (run tools/genicons.py after importing it in the frontend)")
	}
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="` + w + `" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
	strokedIcons[key] = svg
	return svg
}
