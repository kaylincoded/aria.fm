// Command aria-server exposes the Aria Go backend as a local
// HTTP+WebSocket server (Iris), the first step of the Wails→Electron
// migration. It constructs the same services as the Wails entrypoint
// (main.go) but drives events through a WebSocket hub instead of the Wails
// runtime, and serves the built frontend over plain HTTP.
//
// Endpoints:
//
//	GET  /                      built frontend (frontend/dist)
//	GET  /img?u=<cdn url>       image proxy (long-TTL cached)
//	GET  /health                {"ok":true}
//	GET  /ws                    WebSocket event stream
//	POST /api/<MethodName>      call an App method; JSON result, or
//	                            non-2xx {"error": msg}
//
// Only a few proof /api endpoints are wired here (getVersion,
// getSettings, getPlaybackState); the full surface lands in a later chunk.
package main

import (
	"log"
	"net/http"
	"time"

	"aria.fm/app"
	"aria.fm/internal/audio"
	"aria.fm/internal/auth"
	"aria.fm/internal/cache"
	"aria.fm/internal/imgproxy"
	"aria.fm/internal/librespot"
	"aria.fm/internal/settings"
	"aria.fm/internal/webapi"
	"aria.fm/internal/wshub"

	"github.com/kataras/iris/v12"
	icache "github.com/kataras/iris/v12/cache"
)

// addr is the fixed loopback bind address. The Electron shell will load
// http://127.0.0.1:34115.
const addr = "127.0.0.1:34115"

func main() {
	// --- Services: mirror main.go, minus the Wails app/window. ---
	authMgr, err := auth.New(auth.Config{
		ClientID:    auth.DefaultClientID,
		RedirectURI: auth.DefaultRedirectURI,
		Scopes:      auth.DefaultScopes,
	})
	if err != nil {
		log.Fatalf("aria-server: auth.New: %v", err)
	}
	apiClient := webapi.New(authMgr)

	var lrs *librespot.Session
	if s, err := librespot.Open(); err != nil {
		log.Printf("aria-server: librespot.Open: %v — Connect device will be unavailable", err)
	} else {
		lrs = s
	}

	var audioPlayer *audio.Player
	if p, err := audio.New(); err != nil {
		log.Printf("aria-server: audio.New: %v — playback will be silent", err)
	} else {
		audioPlayer = p
	}

	cacheRoot, err := cache.Resolve()
	if err != nil {
		log.Printf("aria-server: cache.Resolve: %v — librespot will run uncached", err)
		cacheRoot = ""
	}

	settingsStore, err := settings.NewStore("")
	if err != nil {
		log.Printf("aria-server: settings.NewStore: %v — preferences will not persist", err)
		settingsStore = nil
	}

	// Headless App: nil Wails app + nil window. Window ops in app are
	// nil-guarded, and events flow through the WebSocket hub.
	hub := wshub.New()
	appInstance := app.New(nil, nil, authMgr, apiClient, lrs, audioPlayer, cacheRoot, settingsStore)
	appInstance.SetEmitter(hub)

	// --- Iris app + routes. ---
	irisApp := iris.New()

	// Frontend at "/".
	irisApp.HandleDir("/", iris.Dir("frontend/dist"))

	// Image proxy at /img with a long server-side cache, matching the
	// immutable Cache-Control the proxy already sets on responses.
	irisApp.Get(imgproxy.Route, icache.Handler(24*time.Hour), iris.FromStd(imgproxy.New(cacheRoot)))

	// Health check.
	irisApp.Get("/health", func(ctx iris.Context) {
		_ = ctx.JSON(iris.Map{"ok": true})
	})

	// WebSocket event stream. Served via WrapRouter (not a normal route) so
	// the hub's handler gets the raw net/http ResponseWriter. Iris's own
	// context writer buffers the response, which breaks the hijack
	// websocket.Accept needs to write the 101 upgrade.
	irisApp.WrapRouter(func(w http.ResponseWriter, r *http.Request, router http.HandlerFunc) {
		if r.URL.Path == "/ws" {
			hub.ServeHTTP(w, r)
			return
		}
		router(w, r)
	})

	// Proof API endpoints. Convention: POST /api/<MethodName>, JSON result;
	// errors as non-2xx {"error": msg}. (GET is also accepted for these
	// no-arg getters so they're easy to poke from a browser.)
	registerProofAPI(irisApp, appInstance)

	// --- Lifecycle: mirror main.go. ---
	go func() {
		time.Sleep(500 * time.Millisecond)
		appInstance.Startup()
	}()

	iris.RegisterOnInterrupt(func() {
		appInstance.Shutdown()
		if audioPlayer != nil {
			_ = audioPlayer.Close()
		}
	})

	log.Printf("aria-server: listening on http://%s", addr)
	if err := irisApp.Listen(addr, iris.WithoutInterruptHandler); err != nil {
		log.Fatalf("aria-server: %v", err)
	}
}

// registerProofAPI wires the small set of proof endpoints. The full 67-method
// surface is deferred to a later chunk.
func registerProofAPI(irisApp *iris.Application, a *app.App) {
	get := func(name string, fn func(ctx iris.Context)) {
		irisApp.Handle("GET", "/api/"+name, fn)
		irisApp.Handle("POST", "/api/"+name, fn)
	}

	get("getVersion", func(ctx iris.Context) {
		_ = ctx.JSON(a.GetVersion())
	})

	get("getSettings", func(ctx iris.Context) {
		_ = ctx.JSON(a.GetSettings())
	})

	get("getPlaybackState", func(ctx iris.Context) {
		ps, err := a.GetPlaybackState()
		if err != nil {
			ctx.StopWithJSON(iris.StatusBadGateway, iris.Map{"error": err.Error()})
			return
		}
		_ = ctx.JSON(ps)
	})
}
