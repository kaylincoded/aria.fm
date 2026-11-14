package main

import (
	"embed"
	"log"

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
	fontSans     = "Creato Display"
	fontWordmark = "Louis George Cafe"
	// fontMono is Tailwind's font-mono stack, which the 0.8.x app left at
	// the default: the system's monospace.
	fontMono = "monospace"
)

func registerFonts() {
	for file, family := range map[string]string{
		"fonts/creato-display-300.ttf":    fontSans,
		"fonts/creato-display-400.ttf":    fontSans,
		"fonts/creato-display-500.ttf":    fontSans,
		"fonts/creato-display-700.ttf":    fontSans,
		"fonts/louis-george-cafe-400.ttf": fontWordmark,
	} {
		data, err := fontFiles.ReadFile(file)
		if err == nil {
			err = ui.RegisterFont(data, family)
		}
		if err != nil {
			log.Printf("aria.fm: font %s: %v", file, err)
		}
	}
}
