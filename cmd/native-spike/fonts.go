package main

import (
	"embed"
	"log"

	"github.com/egoist/mygo/ui"
)

// The frontend's two faces, decompressed from frontend/src/assets/fonts
// (MyGo registers TrueType, not WOFF2). Creato Display is the app's sans;
// Louis George Café is the sidebar wordmark and nothing else.
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

const (
	fontSans     = "Creato Display"
	fontWordmark = "Louis George Cafe"
	// fontMono is Tailwind's font-mono stack, which the frontend leaves at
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
			log.Printf("native-spike: font %s: %v", file, err)
		}
	}
}
