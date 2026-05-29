package main

import (
	"embed"
	"log"
	"os"
	"time"

	"aria.fm/app"
	"aria.fm/internal/audio"
	"aria.fm/internal/auth"
	"aria.fm/internal/cache"
	"aria.fm/internal/imgproxy"
	"aria.fm/internal/librespot"
	"aria.fm/internal/settings"
	"aria.fm/internal/webapi"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

// wailsEmitter adapts the Wails runtime to app.Emitter so App can emit
// events without depending on Wails directly.
type wailsEmitter struct{ app *application.App }

func (e wailsEmitter) Emit(event string, data any) {
	e.app.Event.Emit(event, data)
}

func main() {
	wailsApp := application.New(application.Options{
		Name: "Aria",
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	mainWindow := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Aria",
		Width:  1280,
		Height: 800,
		URL:    "/",
		// Diagnostic Web Inspector. Inert in normal builds — only active when
		// ARIA_DEVTOOLS is set AND the binary is built with `-tags devtools`
		// (production builds without that tag no-op enableDevTools entirely).
		DevToolsEnabled:        os.Getenv("ARIA_DEVTOOLS") != "",
		OpenInspectorOnStartup: os.Getenv("ARIA_DEVTOOLS") != "",
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		// Opaque black. The UI paints solid black (--color-background); a
		// transparent surface forces per-frame compositor alpha-blending under
		// Hyprland and triggers backdrop-filter artifacts on NVIDIA/WebKitGTK.
		BackgroundColour: application.NewRGBA(0, 0, 0, 255),
		Linux: application.LinuxWindow{
			// webkitgtk-6.0 removed ON_DEMAND; only ALWAYS/NEVER remain. ALWAYS
			// is the accelerated path, and the GPU path is viable on this stack
			// (nvidia_drm modeset=1 + libnvidia-egl-gbm present). The real NVIDIA
			// fallback lever is WEBKIT_DISABLE_DMABUF_RENDERER=1 in the launcher,
			// not this policy. See docs/research/webkit-hyprland-performance.md.
			WebviewGpuPolicy: application.WebviewGpuPolicyAlways,
		},
	})
	mainWindow.Center()

	// Auth + Web API are always available (no native deps).
	authMgr, err := auth.New(auth.Config{
		ClientID:    auth.DefaultClientID,
		RedirectURI: auth.DefaultRedirectURI,
		Scopes:      auth.DefaultScopes,
	})
	if err != nil {
		log.Fatalf("aria: auth.New: %v", err)
	}
	apiClient := webapi.New(authMgr)

	// Librespot + audio degrade gracefully: missing cdylib or no PulseAudio
	// shouldn't prevent the UI from coming up so dev iteration on the
	// sign-in flow can happen even without the Rust side built. App.App
	// surfaces a nil-check on each call that needs them.
	var lrs *librespot.Session
	if s, err := librespot.Open(); err != nil {
		log.Printf("aria: librespot.Open: %v — Connect device will be unavailable", err)
	} else {
		lrs = s
	}

	var audioPlayer *audio.Player
	if p, err := audio.New(); err != nil {
		log.Printf("aria: audio.New: %v — playback will be silent", err)
	} else {
		audioPlayer = p
	}

	cacheRoot, err := cache.Resolve()
	if err != nil {
		log.Printf("aria: cache.Resolve: %v — librespot will run uncached", err)
		cacheRoot = ""
	}

	// Settings persist user-configurable preferences (cache cap, future
	// M6 knobs) under $XDG_CONFIG_HOME/aria.fm/settings.json. On
	// systems with HOME unset we degrade to an in-memory Store backed
	// by defaults — the app still boots, just can't persist changes.
	settingsStore, err := settings.NewStore("")
	if err != nil {
		log.Printf("aria: settings.NewStore: %v — preferences will not persist", err)
		settingsStore = nil
	}

	appInstance := app.New(wailsApp, mainWindow, authMgr, apiClient, lrs, audioPlayer, cacheRoot, settingsStore)
	// Forward App events to the Wails runtime so frontend behavior is
	// unchanged. The headless HTTP server (cmd/aria-server) passes a
	// WebSocket hub here instead.
	appInstance.SetEmitter(wailsEmitter{wailsApp})

	wailsApp.RegisterService(application.NewService(appInstance))

	// Image proxy: serves Spotify cover art from a same-origin route backed
	// by an on-disk cache (cacheRoot/images). The frontend points <img src>
	// at imgproxy.Route instead of fetching bytes into blobs + IndexedDB.
	wailsApp.RegisterService(application.NewServiceWithOptions(
		imgproxy.New(cacheRoot),
		application.ServiceOptions{Route: imgproxy.Route},
	))

	wailsApp.OnShutdown(func() {
		appInstance.Shutdown()
		if audioPlayer != nil {
			_ = audioPlayer.Close()
		}
	})

	go func() {
		time.Sleep(500 * time.Millisecond)
		appInstance.Startup()
	}()

	if err := wailsApp.Run(); err != nil {
		log.Fatal("aria: ", err.Error())
	}
}
