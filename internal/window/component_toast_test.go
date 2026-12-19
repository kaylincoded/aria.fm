package window

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// Toast.tsx's stack is `fixed top-4 right-4 flex flex-col gap-2 max-w-sm`:
// 384 is a maximum, so the stack is as wide as its widest toast, never wider
// than the window lets it be from right-4, and every toast in it stretches
// to that width.

// toastBox is the box of the toast carrying msg, worked out from its text:
// the 1px border, 12 of padding, the 13px glyph and an 8 gap come before
// it; an 8 gap, the 12px x (pulled 2 into its own padding), 12 of padding
// and the border after.
func toastBox(t *testing.T, tt *ui.Tester, msg string) ui.Rect {
	t.Helper()
	return toastBoxAt(t, tt, msg, 1)
}

// toastBoxAt is toastBox in a window at zoom z, where the tester reports
// rects in the window's own pixels.
func toastBoxAt(t *testing.T, tt *ui.Tester, msg string, z float32) ui.Rect {
	t.Helper()
	text, ok := tt.Find(msg)
	if !ok {
		t.Fatalf("no toast %q among %q", msg, tt.Texts())
	}
	left := text.X - (1+12+13+8)*z
	right := text.X + text.W + (8+12+12+1)*z
	return ui.Rect{X: left, Y: text.Y - (1+8)*z, W: right - left, H: text.H + 2*(1+8)*z}
}

func TestToastStaysInsideANarrowWindow(t *testing.T) {
	const msg = "Couldn't save setting: write settings.json.tmp: permission denied"
	for _, w := range []int{360, 400, 420} {
		s, tt, _ := newTestShell(t, w, 640, false)
		onShell(s, tt, func() { s.toast(msg, toastError, "") })
		settle(tt)
		shot(t, tt, "toast-long-"+itoa(w))
		box := toastBox(t, tt, msg)
		if box.X < 0 {
			t.Errorf("at %d wide the toast starts at x=%v, off the window's left edge: Toast.tsx's max-w-sm shrinks to the window", w, box.X)
		}
		// right-4, and as wide as the window allows up to 384.
		if want := float32(min(384, w-16)); box.W != want || box.X+box.W != float32(w-16) {
			t.Errorf("at %d wide the toast spans %v..%v (%v wide), want %v wide ending at %d", w, box.X, box.X+box.W, box.W, want, w-16)
		}
	}
}

// The window the stack shrinks to is the laid-out one: 590px at 150% is
// 393 DIPs, narrower than the 400 a 384 stack needs.
func TestToastStaysInsideAZoomedWindow(t *testing.T) {
	const msg = "Couldn't save setting: write settings.json.tmp: permission denied"
	s, tt, _ := newTestShell(t, 590, 640, false)
	onShell(s, tt, func() { s.setZoom(1.5, testNow(tt)) })
	onShell(s, tt, func() { s.toast(msg, toastError, "") })
	settle(tt)
	shot(t, tt, "toast-long-590-at-150")
	box := toastBoxAt(t, tt, msg, 1.5)
	if box.X < 0 {
		t.Errorf("at 590 wide and 150%% the toast starts at x=%v, off the window's left edge", box.X)
	}
	// right-4 at 150% is 24 of the window's pixels.
	if got, want := box.X+box.W, float32(590-24); got < want-0.5 || got > want+0.5 {
		t.Errorf("the toast ends at x=%v, want right-4 at 150%% (%v)", got, want)
	}
}

func TestShortToastHugsItsText(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.toast("Cache cleared", toastInfo, "cache") })
	settle(tt)
	shot(t, tt, "toast-short-1280")
	box := toastBox(t, tt, "Cache cleared")
	if got := box.X + box.W; got != 1280-16 {
		t.Errorf("the toast ends at x=%v, want right-4 (%d)", got, 1280-16)
	}
	if box.W >= 384 {
		t.Errorf("a short toast is %v wide; max-w-sm is a maximum, not a width: Toast.tsx's hugs its text", box.W)
	}
	// Hugging: a shorter message is a narrower toast.
	s2, tt2, _ := newTestShell(t, 1280, 800, false)
	onShell(s2, tt2, func() { s2.toast("Saved", toastInfo, "") })
	settle(tt2)
	if shorter := toastBox(t, tt2, "Saved"); shorter.W >= box.W {
		t.Errorf("\"Saved\" is %v wide and \"Cache cleared\" %v: the toast does not follow its text", shorter.W, box.W)
	}
}

// The stack is a column, so its toasts stretch to the widest of them.
func TestToastStackSharesTheWidestToastsWidth(t *testing.T) {
	const long = "Could not play: the track is not available in your market and the fallback also failed to resolve"
	s, tt, _ := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.toast("Added to queue", toastInfo, "queue") })
	onShell(s, tt, func() { s.toast("Link copied", toastInfo, "link") })
	settle(tt)
	a, b := toastBox(t, tt, "Added to queue"), toastBox(t, tt, "Link copied")
	if a.X != b.X || a.W != b.W || a.W >= 384 {
		t.Errorf("two short toasts: %v and %v, want one width, the wider one's text", a, b)
	}
	onShell(s, tt, func() { s.toast(long, toastError, "") })
	settle(tt)
	shot(t, tt, "toast-stack-1280")
	for _, msg := range []string{"Added to queue", "Link copied", long} {
		if box := toastBox(t, tt, msg); box.X != 1280-16-384 || box.W != 384 {
			t.Errorf("%q spans %v..%v, want the stack's 384 from right-4", msg, box.X, box.X+box.W)
		}
	}
	first, last := toastBox(t, tt, "Added to queue"), toastBox(t, tt, long)
	if first.Y != 16 || last.Y <= first.Y {
		t.Errorf("stack order: first at y=%v, last at y=%v, want the first at top-4 and the newest last", first.Y, last.Y)
	}
}

// Dismissing a toast with more under it: the rest of that frame is still
// drawn right, each toast once (aria.fm-i24e.19.50). The tester panics on
// two elements under one key, which is what the app logged.
func TestDismissingAToastLeavesTheOthersWhole(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.toast("one", toastInfo, "") })
	onShell(s, tt, func() { s.toast("two", toastError, "") })
	onShell(s, tt, func() { s.toast("three", toastWarn, "") })
	settle(tt)
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("clicking the first toast's Dismiss with two more under it: %v", r)
			}
		}()
		// The first Dismiss in the frame is the first toast's.
		if err := tt.Click("Dismiss"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}()
	if tt.HasText("one") || !tt.HasText("two") || !tt.HasText("three") || len(s.toasts.items) != 2 {
		t.Errorf("after dismissing the first of three: %+v", s.toasts.items)
	}
	// The two left close up: the second is now at top-4.
	if box := toastBox(t, tt, "two"); box.Y != 16 {
		t.Errorf("the toast left on top sits at y=%v, want top-4", box.Y)
	}
	// And the middle one of the two, from the middle of the list.
	onShell(s, tt, func() { s.toast("four", toastInfo, "") })
	settle(tt)
	three, _ := tt.Find("three")
	tt.ClickAt(ui.Point{X: 1280 - 16 - 1 - 12 - 6, Y: three.Y + three.H/2})
	settle(tt)
	if got := labeledCount(tt, "Dismiss"); tt.HasText("three") || got != 2 {
		t.Errorf("after dismissing the middle toast: %d left, %+v", got, s.toasts.items)
	}
}

// Toast.tsx's add(): an identical toast still on screen "returns the handle
// and leaves the countdown alone" (190-195), so an error re-fired every 2s
// leaves 5s after it first showed and comes back, where refreshing the
// countdown kept it up for as long as it repeated (aria.fm-i24e.19.50).
func TestRepeatedToastKeepsItsCountdown(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	const msg = "upstream 503: try again"
	var id int
	onShell(s, tt, func() { id = s.toast(msg, toastError, "") })
	settle(tt)
	until := s.toasts.items[0].until
	if until.IsZero() {
		t.Fatal("the toast has no countdown")
	}
	time.Sleep(15 * time.Millisecond)
	if again := s.toast(msg, toastError, ""); again != id {
		t.Errorf("the repeat is toast %d, want the one showing (%d)", again, id)
	}
	settle(tt)
	if len(s.toasts.items) != 1 {
		t.Fatalf("the repeat stacked: %+v", s.toasts.items)
	}
	if got := s.toasts.items[0].until; !got.Equal(until) {
		t.Errorf("the repeat moved the toast's end by %v; Toast.tsx leaves a duplicate's countdown alone", got.Sub(until))
	}
	// So it leaves on time whatever was re-fired meanwhile, and the next
	// repeat is a toast of its own.
	tt.Advance(toastTTL + time.Second)
	settle(tt)
	if tt.HasText(msg) {
		t.Error("the toast is still up past its 5s")
	}
	if again := s.toast(msg, toastError, ""); again == id || len(s.toasts.items) != 1 {
		t.Errorf("after it left, the repeat did not raise a new toast: %+v", s.toasts.items)
	}
}

// Toast.tsx's stack is z-50. The dialogs under it (Preferences z-30, What's
// New and the playlist dialogs z-40, Credits z-50 and earlier in the tree)
// leave a toast readable; the palette and the context menu (z-60) and the
// sign-out confirm and the zoom readout (z-70) are over it
// (aria.fm-i24e.19.50).
func TestToastsDrawUnderThePaletteAndTheSignOutConfirm(t *testing.T) {
	const msg = "Could not play: nope"
	// The toast's border, mid-way along its top edge: destructive at 60%.
	edge := func(tt *ui.Tester) (r, g, b uint8) {
		box := toastBox(t, tt, msg)
		px := tt.Image().RGBAAt(int(box.X+box.W/2), int(box.Y))
		return px.R, px.G, px.B
	}
	s, tt, _ := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.toast(msg, toastError, "") })
	settle(tt)
	plainR, _, _ := edge(tt)
	if plainR < 100 {
		t.Fatalf("the toast's edge reads red %d with nothing over it: the probe is off the border", plainR)
	}

	for _, over := range []struct {
		name string
		open func(s *Shell)
	}{
		{"palette", func(s *Shell) { s.openPalette() }},
		{"sign-out", func(s *Shell) { s.confirmSignOut = true }},
	} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		onShell(s, tt, func() { s.toast(msg, toastError, "") })
		onShell(s, tt, func() { over.open(s) })
		settle(tt)
		tt.Advance(400 * time.Millisecond)
		settle(tt)
		shot(t, tt, "toast-under-"+over.name)
		// Under a scrim of 60% and more, the edge keeps well under half
		// its red.
		if r, _, _ := edge(tt); r > plainR/2 {
			t.Errorf("with the %s open the toast's edge is still red %d of %d: the toast is drawn over the scrim, where Toast.tsx's z-50 is under it", over.name, r, plainR)
		}
	}

	// A dialog below z-50 leaves the toast on top.
	s, tt, _ = newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.toast(msg, toastError, "") })
	onShell(s, tt, func() { s.preferencesOpen = true })
	settle(tt)
	if r, _, _ := edge(tt); r != plainR {
		t.Errorf("with Preferences open the toast's edge is red %d, want %d: Preferences is z-30, under the toasts", r, plainR)
	}
}

// The modals under Toast.tsx's z-50 leave a toast on top whichever opened
// first, the ones MyGo opens as dialogs included: MyGo stacks overlays in
// the order they open (aria.fm-gt8g).
func TestToastsStayOverTheDialogsOpenedAfterThem(t *testing.T) {
	const msg = "Could not play: nope"
	edge := func(tt *ui.Tester) uint8 {
		box := toastBox(t, tt, msg)
		return tt.Image().RGBAAt(int(box.X+box.W/2), int(box.Y)).R
	}
	s, tt, _ := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.toast(msg, toastError, "") })
	settle(tt)
	plainR := edge(tt)
	for _, under := range []struct {
		name string
		open func(s *Shell)
	}{
		{"preferences", func(s *Shell) { s.preferencesOpen = true }},
		{"credits", func(s *Shell) { s.creditsFor = &types.Track{ID: "t1", URI: "spotify:track:t1", Name: "Song"} }},
		{"new playlist", func(s *Shell) { s.newPlaylistOpen = true }},
		{"report", func(s *Shell) { s.openReport("") }},
	} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		onShell(s, tt, func() { s.toast(msg, toastError, "") })
		settle(tt)
		onShell(s, tt, func() { under.open(s) })
		settle(tt)
		tt.Advance(400 * time.Millisecond)
		settle(tt)
		if r := edge(tt); r != plainR {
			t.Errorf("with %s opened after the toast, its edge is red %d, want %d: the dialog covers the toast", under.name, r, plainR)
		}
	}
}

// The frame's texts come in the order they are built, which is the order
// they stack in.
func textIndex(tt *ui.Tester, s string) int {
	for i, x := range tt.Texts() {
		if x == s {
			return i
		}
	}
	return -1
}

func TestToastsDrawUnderTheMenuAndTheZoomReadout(t *testing.T) {
	const msg = "Could not play: nope"
	s, tt, _ := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.toast(msg, toastError, "") })
	if err := tt.RightClick("Neon Grave"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if toast, menu := textIndex(tt, msg), textIndex(tt, "Start radio"); toast < 0 || menu < 0 || toast > menu {
		t.Errorf("the toast is built at %d and the context menu at %d: ContextMenu.tsx is z-60, over the toasts", toast, menu)
	}

	for _, signedIn := range []bool{true, false} {
		s, tt, _ = newTestShell(t, 360, 640, false)
		onShell(s, tt, func() { s.acct.signedIn = signedIn })
		onShell(s, tt, func() { s.toast(msg, toastError, "") })
		onShell(s, tt, func() { s.setZoom(1.1, testNow(tt)) })
		settle(tt)
		shot(t, tt, fmt.Sprintf("toast-under-zoom-hud-%v", signedIn))
		if toast, hud := textIndex(tt, msg), textIndex(tt, "Scale:"); toast < 0 || hud < 0 || toast > hud {
			t.Errorf("signed in %v: the toast is built at %d and the zoom readout at %d: ZoomHud.tsx is z-70, over the toasts", signedIn, toast, hud)
		}
	}
}

// A toast that arrives while the palette or the sign-out confirm is already
// open stays under it, as Toast.tsx's z-50 is under their z-60 and z-70
// whichever came first: MyGo stacks overlays in the order they open
// (aria.fm-gt8g.18).
func TestToastsArrivingUnderAnOpenPaletteOrSignOutConfirm(t *testing.T) {
	const msg = "Could not play: nope"
	edge := func(tt *ui.Tester) uint8 {
		box := toastBox(t, tt, msg)
		return tt.Image().RGBAAt(int(box.X+box.W/2), int(box.Y)).R
	}
	s, tt, _ := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.toast(msg, toastError, "") })
	settle(tt)
	plainR := edge(tt)
	if plainR < 100 {
		t.Fatalf("the toast's edge reads red %d with nothing over it: the probe is off the border", plainR)
	}
	for _, over := range []struct {
		name string
		open func(s *Shell)
	}{
		{"palette", func(s *Shell) { s.openPalette() }},
		{"sign-out", func(s *Shell) { s.confirmSignOut = true }},
	} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		onShell(s, tt, func() { over.open(s) })
		settle(tt)
		tt.Advance(400 * time.Millisecond)
		settle(tt)
		onShell(s, tt, func() { s.toast(msg, toastError, "") })
		settle(tt)
		shot(t, tt, "toast-after-"+over.name)
		if r := edge(tt); r > plainR/2 {
			t.Errorf("a toast arriving with the %s open draws its edge red %d of %d: it is over the scrim, where Toast.tsx's z-50 is under it", over.name, r, plainR)
		}
	}
}

// The zoom readout is over a toast that arrives while it shows, as
// ZoomHud.tsx's z-70 is over Toast.tsx's z-50 (aria.fm-gt8g.25).
func TestZoomReadoutStaysOverAToastArrivingAfterIt(t *testing.T) {
	const msg = "Couldn't save setting: write settings.json.tmp: permission denied"
	s, tt, _ := newTestShell(t, 590, 640, false)
	onShell(s, tt, func() { s.setZoom(1.5, testNow(tt)) })
	settle(tt)
	onShell(s, tt, func() { s.toast(msg, toastError, "") })
	settle(tt)
	shot(t, tt, "zoom-hud-over-later-toast")
	if toast, hud := textIndex(tt, msg), textIndex(tt, "Scale:"); toast < 0 || hud < 0 || toast > hud {
		t.Errorf("the toast is built at %d and the zoom readout at %d: ZoomHud.tsx is z-70, over a toast that came after it", toast, hud)
	}
	if n := scaleInk(tt); n < 10 {
		t.Errorf("\"Scale:\" shows %d pixels of its gray ink: the toast covers the readout", n)
	}

	// And over the palette and the sign-out confirm opened after it,
	// whose scrims would dim its ink (ZoomHud.tsx is z-70, later in the
	// tree than both).
	for _, over := range []struct {
		name string
		open func(s *Shell)
	}{
		{"palette", func(s *Shell) { s.openPalette() }},
		{"sign-out", func(s *Shell) { s.confirmSignOut = true }},
	} {
		s, tt, _ := newTestShell(t, 1280, 800, false)
		onShell(s, tt, func() { s.setZoom(1.1, testNow(tt)) })
		settle(tt)
		onShell(s, tt, func() { over.open(s) })
		settle(tt)
		tt.Advance(400 * time.Millisecond)
		settle(tt)
		shot(t, tt, "zoom-hud-over-later-"+over.name)
		if n := scaleInk(tt); n < 10 {
			t.Errorf("with the %s opened after the zoom readout, \"Scale:\" shows %d pixels of its gray ink: the %s's scrim is over it", over.name, n, over.name)
		}
	}
}

// scaleInk counts the pixels of "Scale:"'s muted-foreground ink, a gray,
// in its rect: none where something covers or dims the readout.
func scaleInk(tt *ui.Tester) int {
	hud, ok := tt.Find("Scale:")
	if !ok {
		return 0
	}
	img := tt.Image()
	gray := 0
	for y := int(hud.Y); y < int(hud.Y+hud.H); y++ {
		for x := int(hud.X); x < int(hud.X+hud.W); x++ {
			px := img.RGBAAt(x, y)
			hi, lo := max(px.R, px.G, px.B), min(px.R, px.G, px.B)
			if hi > 90 && hi-lo < 20 {
				gray++
			}
		}
	}
	return gray
}

// The toasts outlive the sign-in stage, and keep their place over a dialog
// the signed-in view opens after it (layers.go, aria.fm-gt8g.18).
func TestToastsStayOverADialogOpenedAfterSignIn(t *testing.T) {
	const msg = "Could not play: nope"
	edge := func(tt *ui.Tester) uint8 {
		box := toastBox(t, tt, msg)
		return tt.Image().RGBAAt(int(box.X+box.W/2), int(box.Y)).R
	}
	s, tt, _ := newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.toast(msg, toastError, "") })
	settle(tt)
	plainR := edge(tt)

	s, tt, _ = newTestShell(t, 1280, 800, false)
	onShell(s, tt, func() { s.acct.signedIn = false })
	settle(tt)
	onShell(s, tt, func() { s.toast(msg, toastError, "") })
	settle(tt)
	onShell(s, tt, func() { s.acct.signedIn = true })
	settle(tt)
	onShell(s, tt, func() { s.preferencesOpen = true })
	settle(tt)
	tt.Advance(400 * time.Millisecond)
	settle(tt)
	shot(t, tt, "toast-over-preferences-after-sign-in")
	if r := edge(tt); r != plainR {
		t.Errorf("with Preferences opened after signing in, the toast's edge is red %d, want %d: the dialog covers the toast", r, plainR)
	}
}
