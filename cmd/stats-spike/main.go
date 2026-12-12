// Command stats-spike is a throwaway port of the Stats page's Overview to
// mygo v1.0.0-beta.12 (aria.fm-gt8g.1). It reads an in-memory play log of
// the window package's fixture plays. Nothing here merges.
package main

import (
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	RegisterFonts()
	today := time.Now()
	store, err := statsLog(today)
	if err != nil {
		log.Fatal(err)
	}
	sh := newShell(store, today)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "aria.fm stats spike",
			Width:   1600,
			Height:  1000,
			Content: ui.View(sh.root),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// root is the window's view: the body's text defaults, and the page.
func (s *Shell) root() {
	s.body(ui.Column()).Style(s.page()).Children(s.statsPage)
}
