package window

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A control shown only under the pointer shows too while the keyboard is
// on it (aria.fm-upc2): a track row's add-to-queue and an album card's
// Play, which Tab reached invisible, ring and all.
func TestControlsShownOnHoverShowUnderTheKeyboard(t *testing.T) {
	for _, label := range []string{"Add to queue", "Play Sleeptalk (Deluxe)"} {
		t.Run(label, func(t *testing.T) {
			_, h := openArtist(t, 1280, 1400)
			tt := h.tt
			arrive(tt)
			// The frame before Tab reaches it, the stop before it (in the
			// same row or card, so nothing scrolls) having the focus.
			var off *image.RGBA
			for range 600 {
				off = cloneRGBA(tt.Image())
				tt.Key(0, ui.KeyTab)
				tt.Frame()
				if tt.Focused(label) {
					break
				}
			}
			settle(tt)
			b := revealedAt(t, tt, label)
			shot(t, tt, "focusreveal-"+label)
			on := tt.Image()
			scale := float32(off.Bounds().Dx()) / 1280
			// Inside the control, clear of its ring.
			in := ui.Rect{X: (b.X + 4) * scale, Y: (b.Y + 4) * scale, W: (b.W - 8) * scale, H: (b.H - 8) * scale}
			n := diffIn(on, off, in)
			t.Logf("%q: %d pixels apart in %+v", label, n, in)
			if n < 20 {
				t.Errorf("%q at %+v draws the same with the focus and without (%d pixels apart): hidden under the keyboard", label, b, n)
			}
		})
	}
}

// revealedAt is where the control named label is. A card's Play is in
// what assistive technology reads; a row's add-to-queue is not (a row
// reads as one button, aria.fm-2eep), so it is found from its tooltip,
// which centers over it, and the row it is in, whose middle it shares.
func revealedAt(t *testing.T, tt *ui.Tester, label string) ui.Rect {
	t.Helper()
	if n, ok := tt.AccessNamed(label); ok && n.Role == ui.RoleButton && n.Bounds.W > 0 {
		return n.Bounds
	}
	tip := place(t, tt, label)
	for _, n := range tt.AccessAll() {
		b := n.Bounds
		if n.Role == ui.RoleButton && b.H > 40 && b.Y > tip.Y && b.Y < tip.Y+tip.H+30 {
			cx, cy := tip.X+tip.W/2, b.Y+b.H/2
			return ui.Rect{X: cx - 13, Y: cy - 13, W: 26, H: 26}
		}
	}
	t.Fatalf("no row under %q's tooltip at %+v", label, tip)
	return ui.Rect{}
}

func cloneRGBA(img *image.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	copy(out.Pix, img.Pix)
	return out
}
