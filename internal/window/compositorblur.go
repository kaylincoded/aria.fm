package window

import (
	"log"
	"os"

	"github.com/egoist/mygo"
)

// The compositor's blur behind the window (aria.fm-ln5s). GTK 4.24 gives
// every window an ext_background_effect_surface_v1 and tells the compositor
// a region to blur only when the window draws a backdrop blur. Hyprland
// takes an effect with no region as "do not blur this window", so with
// decoration:blur on and the window made translucent by the user's opacity
// settings, what is behind aria.fm showed through sharp.
//
// The sheet asks for the blur over the whole window. The compositor still
// decides whether there is one: a window it draws opaque has nothing behind
// it to blur.

// backdropBlurSheet's radius is the smallest GTK hands to the compositor:
// BACKGROUND_BLUR_THRESHOLD in gsk/gskblurutils.c. Under it GTK sends no
// region at all.
const backdropBlurSheet = "window { backdrop-filter: blur(20px); }"

// wantsBackdropBlur is whether the session is Hyprland's, the compositor
// that needs the region spelled out. Elsewhere GTK would draw a blur
// nobody sees.
func wantsBackdropBlur(goos string, getenv func(string) string) bool {
	return goos == "linux" && getenv("HYPRLAND_INSTANCE_SIGNATURE") != ""
}

// askForBackdropBlur loads the sheet. A GTK too old for the property (before
// 4.22) refuses it, and has no effect object for Hyprland to misread either.
func askForBackdropBlur(goos string) {
	if !wantsBackdropBlur(goos, os.Getenv) {
		return
	}
	if err := mygo.Theme.SetGTKCSS(backdropBlurSheet); err != nil {
		log.Printf("window: no blur behind the window: %v", err)
	}
}
