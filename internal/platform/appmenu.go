package platform

import (
	"strings"

	"aria.fm/internal/work"
	"github.com/egoist/mygo"
)

// AppMenu is electron/main.js's application menu. macOS needs a real one:
// without it there are no Cmd-Q or clipboard accelerators (aria.fm-tkl), so
// it keeps to app, Edit and Window with standard roles only. Elsewhere there
// is none, as Electron's setApplicationMenu(null).
func AppMenu(goos, version string) *mygo.Menu {
	if goos != "darwin" {
		return nil
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "aria.fm", Submenu: []*mygo.MenuItem{
			{Label: "About aria.fm", Click: func(*mygo.MenuItem, *mygo.Window) {
				mygo.App.ShowAboutPanel(aboutOptions(version))
			}},
			{Label: "aria.fm Website", Click: func(*mygo.MenuItem, *mygo.Window) {
				work.Go(uiLog, "open the website", func() {
					if err := mygo.Shell.OpenExternal("https://aria.fm"); err != nil {
						uiLog.Warn("open aria.fm website", "err", err)
					}
				})
			}},
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Label: "Edit", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleUndo},
			{Role: mygo.RoleRedo},
			mygo.Separator(),
			{Role: mygo.RoleCut},
			{Role: mygo.RoleCopy},
			{Role: mygo.RolePaste},
			{Role: mygo.RoleSelectAll},
		}},
		{Label: "Window", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleMinimize},
			{Role: mygo.RoleClose},
			mygo.Separator(),
			{Role: mygo.RoleFront},
		}},
	})
}

// aboutOptions is Electron's setAboutPanelOptions (aria.fm-air): project
// attribution, not the packager's identity; FOSS, so the license and the
// site and no copyright line.
func aboutOptions(version string) mygo.AboutPanelOptions {
	return mygo.AboutPanelOptions{
		ApplicationName:    "aria.fm",
		ApplicationVersion: strings.TrimPrefix(version, "v"),
		Version:            "", // no redundant "(build)" parenthetical
		Credits:            "https://aria.fm",
		Copyright:          "Cmdly — MIT License",
	}
}
