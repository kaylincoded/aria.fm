package main

import (
	"testing"
)

// The small differences from the frontend the QA fix run measured and left
// (aria.fm-i24e.23), each with the frontend's number beside what this
// window drew before.

// An Appearance tile is PreferencesModal.tsx's `flex h-[74px]` inside a 1px
// border, 76, over `mt-1.5` and a text-xs name: 98. The 74 was the border
// box here, so a tile was 96 and each row of the grid sat 2 higher than
// the last. The chosen tile's ring is outside its border and adds nothing.
func TestThemeTileIsTheFrontendsHeight(t *testing.T) {
	for _, w := range []int{1280, 420} {
		s, tt, _ := openPrefs(t, w, 800)
		s.prefs().tab = "appearance"
		settle(tt)
		shot(t, tt, "leftover-theme-tiles-"+itoa(w))
		choices := themeChoices(s.theme().ctx)
		columns := 3
		if w < bpSM {
			columns = 2
		}
		first := found(t, tt, choices[0].name)
		for i, choice := range choices[:2*columns] {
			tile := found(t, tt, choice.name)
			if !near1(tile.H, 98) {
				t.Errorf("%d wide: the %q tile is %.1f tall, the frontend's is 98", w, choice.name, tile.H)
			}
			// gap-3 between the rows.
			if want := first.Y + float32(i/columns)*(98+12); !near1(tile.Y, want) {
				t.Errorf("%d wide: the %q tile is at y=%.1f, the frontend's row is at %.1f", w, choice.name, tile.Y, want)
			}
		}
	}
}

// The compact bar's More sheet (NowPlayingBar.tsx:585-630): shuffle,
// repeat, lyrics and the queue button are `p-2` around a 16px glyph, 32
// square, spread `justify-around` in the sheet's 214 of room (w-60 less a
// 1px border and p-3 each side). The first three were the transport's p-1
// here, 24 square: smaller to hit, and each a few pixels off its place.
func TestMoreSheetButtonsAreTheFrontendsSize(t *testing.T) {
	s, tt, _ := newTestShell(t, 420, 800, false)
	s.moreOpen = true
	settle(tt)
	shot(t, tt, "leftover-more-sheet-420")
	queue := found(t, tt, "Toggle queue")
	// right-2, w-60, then the border and the padding.
	inner := float32(420 - 8 - 240 + 1 + 12)
	const room, button = 240 - 2 - 24, 32
	around := float32(room-4*button) / 4
	for i, label := range []string{"Enable shuffle", "Repeat off", "Toggle lyrics", "Toggle queue"} {
		b := found(t, tt, label)
		if !near1(b.W, button) || !near1(b.H, button) {
			t.Errorf("the sheet's %q is %.1f by %.1f, the frontend's is 32 by 32", label, b.W, b.H)
		}
		if want := inner + around/2 + float32(i)*(button+around); !near1(b.X, want) {
			t.Errorf("the sheet's %q is at x=%.2f, the frontend's at %.2f", label, b.X, want)
		}
		if !near1(b.Y, queue.Y) {
			t.Errorf("the sheet's %q is at y=%.1f, the queue button beside it at %.1f", label, b.Y, queue.Y)
		}
	}
}
