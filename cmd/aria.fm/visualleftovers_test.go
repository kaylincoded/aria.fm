package main

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"aria.fm/pkg/types"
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

// BackBar.tsx: the strip is `px-3 gap-1`, and both the hamburger (below xs)
// and Back wear `-ml-1`. So the hamburger starts 8 in, not 12, and Back
// starts where the hamburger ends (the margin takes the gap back), or 8
// into the strip where there is no hamburger. Neither had the margin here:
// the hamburger was at 12 and Back at 40 for 32 (236 for 232 at 800 wide).
func TestBackBarControlsStartWhereTheFrontendsDo(t *testing.T) {
	s, tt, _ := newTestShell(t, 420, 800, false)
	s.navAlbum("al-1")
	settleMotion(tt)
	shot(t, tt, "leftover-backbar-420")
	menu := found(t, tt, "Open navigation")
	if !near1(menu.X, 8) || !near1(menu.W, 24) {
		t.Errorf("below xs the hamburger is at x=%.1f, %.1f wide; the frontend's is at 8, 24 wide", menu.X, menu.W)
	}
	if back := found(t, tt, "Back"); !near1(back.X, 32) {
		t.Errorf("below xs Back is at x=%.1f, the frontend's at 32", back.X)
	}
	// The search door at the far end has no such margin: px-3 from the edge.
	if search := found(t, tt, "Search"); !near1(search.X+search.W, 420-12) {
		t.Errorf("below xs Search ends at x=%.1f, the frontend's at %d", search.X+search.W, 420-12)
	}

	s, tt, _ = newTestShell(t, 800, 800, false)
	s.navAlbum("al-1")
	settleMotion(tt)
	shot(t, tt, "leftover-backbar-800")
	if back := found(t, tt, "Back"); !near1(back.X, sidebarW+8) {
		t.Errorf("at 800 wide Back is at x=%.1f, the frontend's at %d", back.X, sidebarW+8)
	}
}

// Preferences ▸ Account draws `profile.images[0]` (PreferencesModal.tsx:443)
// and sign-in warms the same URL (userContext.ts:187): the first image as
// the provider lists them, which is its largest. This asked for the
// narrowest, a 64px picture where there is one, and warmed that.
func TestAccountAvatarIsTheProfilesFirstImage(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	// The first is neither the narrowest nor the widest here, so it is
	// told from both.
	first, narrow, wide := "fixture:avatar:first", "fixture:avatar:narrow", "fixture:avatar:wide"
	s.b.(*fixture).avatar = []types.Image{
		{URL: first, Width: 300, Height: 300},
		{URL: narrow, Width: 64, Height: 64},
		{URL: wide, Width: 640, Height: 640},
	}
	// Sign-in's warm, again, now that the profile has pictures.
	s.forget("account-profile")
	s.profileAsked, s.avatarWarmed = false, false
	asked := func(url string) bool { _, ok := s.art.m[url]; return ok }
	if !settleUntil(tt, func() bool { return asked(first) || asked(narrow) || asked(wide) }) {
		t.Fatal("signing in warmed none of the profile's images")
	}
	if !asked(first) || asked(narrow) || asked(wide) {
		t.Errorf("signing in warmed first %v, narrowest %v, widest %v; the frontend warms images[0] alone",
			asked(first), asked(narrow), asked(wide))
	}

	inks := map[string]color.RGBA{first: {0x20, 0xc0, 0x40, 0xff}, narrow: {0xc0, 0x20, 0x20, 0xff}, wide: {0x20, 0x40, 0xc0, 0xff}}
	for url, ink := range inks {
		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		draw.Draw(img, img.Bounds(), image.NewUniform(ink), image.Point{}, draw.Src)
		s.art.putImage(url, img)
	}
	s.preferencesOpen = true
	s.prefs().tab = "account"
	settle(tt)
	shot(t, tt, "leftover-account-avatar")
	// w-16 h-16, centered on the name and email beside it.
	name := found(t, tt, "Kaylin")
	px := tt.Image().RGBAAt(int(name.X)-16-32, int(name.Y)+int(name.H)/2)
	if px != inks[first] {
		t.Errorf("the avatar is drawn in %v: the first image is %v, the narrowest %v, the widest %v",
			px, inks[first], inks[narrow], inks[wide])
	}
}
