// Native-spike is aria.fm's shell — Sidebar, BackBar, the Library's Songs
// tab and NowPlayingBar — drawn with MyGo's native UI
// (github.com/egoist/mygo/ui): no Electron, no webview, the player in the
// same process (aria.fm-bw5s). A throwaway: it answers whether the native
// path holds up, and is not part of any build.
//
//	go run .            # the real player; quit aria.fm first, they share the device
//	go run . -fixture   # a canned track, no account or network
package main

import (
	"flag"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"aria.fm/app"
)

func main() {
	fixture := flag.Bool("fixture", false, "show a canned track instead of the real player")
	flag.Parse()

	registerFonts()
	mygo.App.WhenReady(func() {
		// The window exists before anything that updates it starts: App's
		// events and the library load call win.Update from their goroutines.
		var win *mygo.Window
		update := func(fn func()) { win.Update(fn) }
		var a *app.App
		var s *shell
		if *fixture {
			s = newShell(newFixture(), update)
			loadFixture(s, time.Now(), false)
		} else {
			var err error
			if a, err = openApp(); err != nil {
				log.Fatalf("native-spike: %v", err)
			}
			s = newShell(a, update)
			s.st.volume = float64(a.GetLocalVolume())
		}
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "aria.fm",
			Width:           1280,
			Height:          800,
			MinWidth:        360,
			MinHeight:       480,
			BackgroundColor: "#000000",
			Content:         ui.View(s.view),
		})
		if a != nil {
			a.SetEmitter(&emitter{update: update, s: s, a: a})
			go a.Startup()
			loadLive(a, s, update)
			mygo.App.OnQuit(a.Shutdown)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
