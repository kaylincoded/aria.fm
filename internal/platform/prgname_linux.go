package platform

import "github.com/ebitengine/purego"

// SetProgramName gives GLib the program name before MyGo starts GTK, which
// it does with no argv. GTK takes the Wayland app id and the X11 WM_CLASS
// from it, and a desktop shell matches those against the desktop file to
// find the window's icon, its launcher and its pin. Left alone the name
// follows however the process was started: `aria` through the kept
// /usr/bin/aria link, the .AppImage's file name from an AppImage, neither
// of which any desktop file has (aria.fm-i24e.19.51).
func SetProgramName(name string) {
	glib, err := purego.Dlopen("libglib-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return // MyGo reports a missing GTK itself
	}
	var gSetPrgname func(string)
	purego.RegisterLibFunc(&gSetPrgname, glib, "g_set_prgname")
	gSetPrgname(name) // GLib keeps its own copy
}
