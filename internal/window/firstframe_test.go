package window

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"aria.fm/internal/settings"
)

// signedOutBackend is the fixture with nobody signed in.
type signedOutBackend struct{ *fixture }

func (signedOutBackend) IsSignedIn() bool { return false }

// firstFrame is the shell main makes the window on (liveShell), one frame
// in: nothing that answers beside the main thread (loadLive, a load)
// has landed yet.
func firstFrame(t *testing.T, b Backend) (*Shell, *ui.Tester) {
	t.Helper()
	RegisterFonts()
	newFlight()
	s := liveShell(b, func(fn func()) { testUpdates <- fn })
	testShell = s
	tt := ui.NewTester(s.view, 1280, 800)
	t.Cleanup(tt.Close)
	tt.Frame()
	return s, tt
}

// The first frame knows who is there. The shell was built signed out and
// learned otherwise only when loadLive's goroutine landed, after
// GetCacheStats had walked the cache directories: until then a signed-in
// listener was shown the sign-in stage, with a live button. App.tsx seeds
// signedIn from aria.wasSignedIn "so a signed-in user doesn't see a
// SignInStage flash before IsSignedIn answers"; in-process the answer is a
// read of memory, so main asks before the window exists (liveShell,
// aria.fm-i24e.19.34).
func TestFirstFrameOfASignedInUser(t *testing.T) {
	s, tt := firstFrame(t, newFixture())
	shot(t, tt, "first-frame-signed-in")
	if tt.HasText(signInPrimary) {
		t.Errorf("the first frame of a run is the sign-in stage, with a live %q button, whoever is signed in (signedIn=%v until loadLive's goroutine lands)", signInPrimary, s.acct.signedIn)
	}
	if !s.acct.signedIn {
		t.Error("the shell starts signed out with a signed-in backend")
	}
	// The version too: the sidebar's readout and the macOS About panel read
	// it before anything has landed.
	if want := newFixture().GetVersion(); s.acct.version != want {
		t.Errorf("the first frame's version is %q, want %q", s.acct.version, want)
	}
	if !tt.HasText("Library") {
		t.Errorf("the first frame of a signed-in run isn't the app: %q", tt.Texts())
	}
}

// And a signed-out listener still gets the stage at once, not the app's
// chrome around an empty library.
func TestFirstFrameOfASignedOutUser(t *testing.T) {
	s, tt := firstFrame(t, signedOutBackend{newFixture()})
	shot(t, tt, "first-frame-signed-out")
	if !tt.HasText(signInPrimary) || s.acct.signedIn {
		t.Errorf("signed out, the first frame isn't the sign-in stage (signedIn=%v): %q", s.acct.signedIn, tt.Texts())
	}
}

// lightBackend is the fixture with a light theme saved.
type lightBackend struct{ *fixture }

func (b lightBackend) GetSettings() settings.Settings {
	cfg := b.fixture.GetSettings()
	cfg.UI.Theme = "builtin:catppuccin-latte"
	return cfg
}

// The first frame wears the saved theme. The theme was applied only after
// the settings had been read beside the main thread, and the window was
// made on black, so a light theme opened on black for a moment
// (aria.fm-4vgw.1). The settings are a read of memory, as who is signed in
// is, so the shell knows its theme before the window exists.
func TestFirstFrameWearsTheSavedTheme(t *testing.T) {
	s, tt := firstFrame(t, lightBackend{newFixture()})
	shot(t, tt, "first-frame-light")
	want := resolveTheme("builtin:catppuccin-latte", resolveContext{}).application.k.Background
	if got := hexOf(s.k.Background); got != hexOf(want) {
		t.Errorf("the first frame's ground is %s, want the saved theme's %s", got, hexOf(want))
	}
	if got := windowGround(s); got != hexOf(want) {
		t.Errorf("the window is made on %s, want the saved theme's %s", got, hexOf(want))
	}
	// What is painted, not only what is held: a pixel of the page's ground.
	img := tt.Image()
	b := img.Bounds()
	r, g, bl, _ := img.At(b.Max.X-4, b.Max.Y/2).RGBA()
	if px := fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, bl>>8); px == "#000000" {
		t.Errorf("the first frame paints black at the page's edge, want the saved theme's %s", hexOf(want))
	}
}
