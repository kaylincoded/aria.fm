package window

import (
	"embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

// The app's two faces, decompressed from the 0.8.x app's WOFF2 files
// (v0.8.2's frontend/src/assets/fonts; MyGo registers TrueType). Creato
// Display is the app's sans; Louis George Café is the sidebar wordmark and
// nothing else.
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

const (
	fontSans = "Creato Display"
	// fontSansText is Creato Display with a wider word space, for the
	// 13px text fontFor gives it: at 13px the face's quarter-em space is hinted
	// to 3px and the body's tracking takes from it, so "Play top 24" and
	// "All time" read as one word. Its space is 0.33em, a pixel wider
	// than the face's at 13px at every page zoom. The SIL OFL
	// keeps the name Creato Display for the face as published, so the
	// changed copy is named aria.fm Sans Text (aria.fm-5ne8).
	fontSansText = "aria.fm Sans Text"
	fontWordmark = "Louis George Cafe"
	// fontMono is Tailwind's font-mono stack, which the 0.8.x app left at
	// the default: the system's monospace.
	fontMono = "monospace"
)

func RegisterFonts() { fontsOnce.Do(registerFontsOnce) }

// fontFor is the sans for text px tall, px being the size before the
// page's zoom: the wider-spaced copy for the sizes between text-xs and
// text-sm, the TSX's text-[13px] among them, else the face. At 12 and 14px
// Creato Display's own space is hinted as wide as the 0.8.x app drew it
// (2.84 and 3.84 DIPs against Chromium's 2.88 and 3.36); at 13px it is
// hinted down to the same 2.84 against 3.12, which is the space that went
// missing. Widening it at the other sizes moved line breaks and cut names
// that fit in that app (aria.fm-5ne8).
func fontFor(px float32) string {
	if px > textXS.px && px < textSM.px {
		return fontSansText
	}
	return fontSans
}

// fontsOnce registers the faces once a process: MyGo keeps every face
// registered and loads them all into each text system it makes, a Tester's
// own among them since v0.9.0, so registering them per Tester piled the
// same five faces up test after test (aria.fm-pq56).
var fontsOnce sync.Once

func registerFontsOnce() {
	for file, family := range map[string]string{
		"fonts/creato-display-300.ttf":    fontSans,
		"fonts/creato-display-400.ttf":    fontSans,
		"fonts/creato-display-500.ttf":    fontSans,
		"fonts/creato-display-700.ttf":    fontSans,
		"fonts/aria-fm-sans-text-300.ttf": fontSansText,
		"fonts/aria-fm-sans-text-400.ttf": fontSansText,
		"fonts/aria-fm-sans-text-500.ttf": fontSansText,
		"fonts/aria-fm-sans-text-700.ttf": fontSansText,
		"fonts/louis-george-cafe-400.ttf": fontWordmark,
	} {
		data, err := fontFiles.ReadFile(file)
		if err == nil {
			err = ui.RegisterFont(data, family)
		}
		if err != nil {
			uiLog.Warn("font", "file", file, "err", err)
		}
	}
}
