package window

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

// The lucide glyphs come from icons_gen.go, which tools/genicons.py makes
// from the names in tools/icons.txt and a pinned lucide-react
// (aria.fm-i24e.10). A glyph is named in kebab case as the TSX named its
// component: <Mic2> is "mic-2", <MoreHorizontal> "more-horizontal". To use a
// new one, add its name to tools/icons.txt and run go generate.

//go:generate python3 -I tools/genicons.py
//go:generate gofmt -w icons_gen.go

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
		panic("native: no lucide glyph " + name + " (add it to tools/icons.txt and run go generate)")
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
		panic("native: no lucide glyph " + name + " (add it to tools/icons.txt and run go generate)")
	}
	svg := ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="` + w + `" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
	strokedIcons[key] = svg
	return svg
}
