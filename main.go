package main

import (
	"embed"
	"log"
	"time"

	"aria.fm/app"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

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
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
	})
	mainWindow.Center()

	appInstance := app.New(wailsApp, mainWindow)

	wailsApp.RegisterService(application.NewService(appInstance))

	wailsApp.OnShutdown(func() {
		appInstance.Shutdown()
	})

	go func() {
		time.Sleep(500 * time.Millisecond)
		appInstance.Startup()
	}()

	if err := wailsApp.Run(); err != nil {
		log.Fatal("aria: ", err.Error())
	}
}
