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
