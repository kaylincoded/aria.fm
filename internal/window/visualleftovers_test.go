package window

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"aria.fm/internal/theme"
	"aria.fm/pkg/types"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The small differences from the 0.8.x app the QA fix run measured and left
// (aria.fm-i24e.23), each with the 0.8.x app's number beside what this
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
				t.Errorf("%d wide: the %q tile is %.1f tall, the 0.8.x app's is 98", w, choice.name, tile.H)
			}
			// gap-3 between the rows.
			if want := first.Y + float32(i/columns)*(98+12); !near1(tile.Y, want) {
				t.Errorf("%d wide: the %q tile is at y=%.1f, the 0.8.x app's row is at %.1f", w, choice.name, tile.Y, want)
			}
		}
	}
}

// The compact bar's More sheet (NowPlayingBar.tsx:585-630): shuffle,
// repeat, lyrics and the queue button are `p-2` around a 16px glyph, 32
// square, spread `justify-around` in the sheet's 214 of room (w-60 less a
// 1px border and p-3 each side). The first three were the transport's p-1
// here, 24 square: smaller to hit, and each a few pixels off its place.
//
// The devices button (aria.fm-0hrx.5) and the Now playing button
// (aria.fm-0hrx.7), which the 0.8.x app did not have, join them: devices
// before the queue's and Now playing last, as the bar has them. The
// lyrics toggle has left the sheet: lyrics open from the Now playing
// panel (aria.fm-0hrx.27). Five share the room, each the same size, in the
// same spread.
func TestMoreSheetButtonsAreTheFrontendsSize(t *testing.T) {
	s, tt, _ := newTestShell(t, 420, 800, false)
	s.moreOpen = true
	settle(tt)
	shot(t, tt, "leftover-more-sheet-420")
	queue := found(t, tt, "Toggle queue")
	// right-2, w-60, then the border and the padding.
	inner := float32(420 - 8 - 240 + 1 + 12)
	const room, button = 240 - 2 - 24, 32
	if _, ok := tt.Find("Toggle lyrics"); ok {
		t.Error("the sheet has a lyrics toggle")
	}
	labels := []string{"Enable shuffle", "Repeat off", "Toggle devices", "Toggle queue", "Toggle now playing"}
	around := float32(room-len(labels)*button) / float32(len(labels))
	for i, label := range labels {
		b := found(t, tt, label)
		if !near1(b.W, button) || !near1(b.H, button) {
			t.Errorf("the sheet's %q is %.1f by %.1f, the 0.8.x app's is 32 by 32", label, b.W, b.H)
		}
		if want := inner + around/2 + float32(i)*(button+around); !near1(b.X, want) {
			t.Errorf("the sheet's %q is at x=%.2f, its place in the spread is %.2f", label, b.X, want)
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
		t.Errorf("below xs the hamburger is at x=%.1f, %.1f wide; the 0.8.x app's is at 8, 24 wide", menu.X, menu.W)
	}
	if back := found(t, tt, "Back"); !near1(back.X, 32) {
		t.Errorf("below xs Back is at x=%.1f, the 0.8.x app's at 32", back.X)
	}
	// The search door at the far end has no such margin: px-3 from the edge.
	if search := found(t, tt, "Search"); !near1(search.X+search.W, 420-12) {
		t.Errorf("below xs Search ends at x=%.1f, the 0.8.x app's at %d", search.X+search.W, 420-12)
	}

	s, tt, _ = newTestShell(t, 800, 800, false)
	s.navAlbum("al-1")
	settleMotion(tt)
	shot(t, tt, "leftover-backbar-800")
	if back := found(t, tt, "Back"); !near1(back.X, sidebarW+8) {
		t.Errorf("at 800 wide Back is at x=%.1f, the 0.8.x app's at %d", back.X, sidebarW+8)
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
	// Asked is fetched: a warm whose load fails is not kept once nothing
	// asks for it (artwork.forget), so the map can't tell.
	rec := &fetchedImages{}
	s.art.images = rec
	asked := rec.fetched
	if !settleUntil(tt, func() bool { return asked(first) || asked(narrow) || asked(wide) }) {
		t.Fatal("signing in warmed none of the profile's images")
	}
	if !asked(first) || asked(narrow) || asked(wide) {
		t.Errorf("signing in warmed first %v, narrowest %v, widest %v; the 0.8.x app warms images[0] alone",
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

// The playlist dialogs' fields (playlistOps.tsx:174, 267, 278) are
// `bg-secondary/40 border border-border focus:border-muted-foreground/40`:
// a quiet border that brightens a step with the focus and has no hover
// state. MyGo's styled TextInput paints its own border over the element's
// at paint time, the theme's accent with the focus (near white since the
// accent became the foreground) and a mix toward the text under the
// pointer; and its TextArea is never under 80 tall, where three text-sm
// rows in py-2 and a border are 78.
func TestPlaylistDialogFieldsWearTheirOwnBorder(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	s.editPlaylist(&types.Playlist{ID: "pl-1", Name: "Night Drive", Description: "For the road"})
	settle(tt)
	shot(t, tt, "leftover-dialog-fields")
	k := &s.k
	ground := over(theme.WithAlpha(k.Secondary, 0.4), k.Card)
	focused, resting := over(theme.WithAlpha(k.MutedForeground, 0.4), ground), over(k.Border, ground)
	// The middle of a field's top border, on the pixel row it is drawn in
	// (a dialog centered in the window can start on a half pixel).
	edge := func(label string) color.RGBA {
		r := found(t, tt, label)
		return tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+0.5))
	}
	check := func(when, label string, want style.Color) {
		t.Helper()
		if got := edge(label); !near(got, want) {
			t.Errorf("%s, the %s field's border is %v: want %s (with the focus %s, without %s, the foreground %s)",
				when, label, got, hexOf(want), hexOf(focused), hexOf(resting), hexOf(k.Foreground))
		}
	}
	// Name has the focus as the dialog opens (autoFocus).
	check("as the dialog opens", "Name", focused)
	check("as the dialog opens", "Description", resting)
	if desc := found(t, tt, "Description"); !near1(desc.H, 78) {
		t.Errorf("the description is %.1f tall: rows=3 of text-sm in py-2 and a border are 78", desc.H)
	}
	if name := found(t, tt, "Name"); !near1(name.H, 38) {
		t.Errorf("the name field is %.1f tall: a text-sm line in py-2 and a border is 38", name.H)
	}
	// Under the pointer, without the focus: nothing changes.
	desc := found(t, tt, "Description")
	tt.MoveTo(ui.Point{X: desc.X + desc.W/2, Y: desc.Y + desc.H/2})
	settle(tt)
	check("under the pointer", "Description", resting)
	tt.ClickAt(ui.Point{X: desc.X + desc.W/2, Y: desc.Y + desc.H/2})
	settle(tt)
	shot(t, tt, "leftover-dialog-fields-description")
	check("with the focus in the description", "Description", focused)
	check("with the focus in the description", "Name", resting)

	// The new-playlist prompt's one field.
	s, tt, _ = newTestShell(t, 1280, 800, false)
	s.newPlaylistOpen = true
	settle(tt)
	check("in the new-playlist prompt", "Name", focused)
}

// wideMenu opens a context menu at x, y whose first row is long enough to
// widen it past its 220 minimum, with a submenu on its second.
func wideMenu(s *Shell, x, y float32) {
	build := func() []menuItem {
		return []menuItem{
			{label: "Remove from the longest playlist name there is"},
			{label: "Add to playlist", trailing: "submenu", submenu: []menuItem{{label: "First in the submenu"}, {label: "Second"}}},
			{label: "Last"},
		}
	}
	s.menu = menuState{open: true, x: x, y: y, build: build, items: build(), stamp: s.menuStamp(),
		sub: -1, active: -1, hover: -1, asked: map[string]bool{}}
}

// ContextMenu.tsx:284-288 hangs the submenu off the menu as measured:
// `left: pos.x + rootW + 4, top: submenu.top`, the parent row's top, and
// flipped `right: innerWidth - (pos.x - 4)`. Here it was put at the menu's
// 220 minimum less 4, so it lay over a wider menu by up to 64 (the menu
// grows to 280), and a flipped one over it by as much as it was wider than
// its own 200 minimum.
func TestSubmenuHangsBesideTheMenuAsMeasured(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, false)
	for _, at := range []struct {
		where string
		x     float32
		flip  bool
	}{
		{"with room to its right", 300, false},
		// rowRect.right + 220 + 8 > innerWidth - 4: no room, so it flips.
		{"near the window's right edge", 880, true},
	} {
		wideMenu(s, at.x, 200)
		settle(tt)
		s.openSubmenu(1)
		settle(tt)
		shot(t, tt, "leftover-submenu-flip-"+map[bool]string{false: "no", true: "yes"}[at.flip])
		long := found(t, tt, "Remove from the longest playlist name there is")
		parent := found(t, tt, "Add to playlist")
		first := found(t, tt, "First in the submenu")
		// A row is inside its card's 1px border and p-1.5.
		menuLeft, menuRight := long.X-7, long.X+long.W+7
		subLeft, subRight, subTop := first.X-7, first.X+first.W+7, first.Y-7
		if menuRight-menuLeft <= 240 {
			t.Fatalf("%s: the menu is %.1f wide, too near its 220 minimum to tell", at.where, menuRight-menuLeft)
		}
		if s.menu.subFlip != at.flip {
			t.Fatalf("%s: flipped %v, the 0.8.x app %v (the menu's row ends at x=%.1f of 1280)", at.where, s.menu.subFlip, at.flip, long.X+long.W)
		}
		if at.flip {
			if !near1(subRight, menuLeft-4) {
				t.Errorf("%s: the submenu ends at x=%.1f and the menu starts at %.1f; the 0.8.x app leaves 4 between them", at.where, subRight, menuLeft)
			}
		} else if !near1(subLeft, menuRight+4) {
			t.Errorf("%s: the submenu starts at x=%.1f and the menu ends at %.1f; the 0.8.x app leaves 4 between them", at.where, subLeft, menuRight)
		}
		if !near1(subTop, parent.Y) {
			t.Errorf("%s: the submenu's top is at y=%.1f; the 0.8.x app's is its parent row's top, %.1f", at.where, subTop, parent.Y)
		}
		s.closeMenu()
		settle(tt)
	}
}

// The palette's exit row is an item of the list (CommandPalette.tsx:854):
// `sticky bottom-[-8px] -mx-2 -mb-2 mt-1.5` inside the `max-h-[52vh]
// overflow-y-auto p-2` scroller, so the 52vh holds the rows and the exit
// row both, the row pinned to the scroller's bottom edge, 6 under the last
// row when nothing overflows. Here the scroller took the whole 52vh and
// the exit row was drawn under it: the panel was 41 taller with a long
// list (508 for 467 in a window 800 high) and 2 taller with a short one.
func TestPaletteExitRowIsInsideTheLists52vh(t *testing.T) {
	const band, border, exitH = 49, 1, 41 // py-3.5 text-sm and a rule; py-2.5 text-sm and a rule
	for _, h := range []int{800, 500} {
		_, tt, _ := openPalette(t, 1280, h, "night")
		shot(t, tt, "leftover-palette-results-"+itoa(h))
		panel := found(t, tt, "Command palette")
		exit := found(t, tt, "See all results for “night”")
		list := float32(h) * 0.52
		if want := border + band + list + border; !near1(panel.H, want) {
			t.Errorf("%d high: the palette is %.1f tall with a list that overflows, the 0.8.x app's %.1f", h, panel.H, want)
		}
		if !near1(exit.H, exitH) {
			t.Errorf("%d high: the exit row is %.1f tall, the 0.8.x app's %d", h, exit.H, exitH)
		}
		if !near1(exit.Y+exit.H, panel.Y+border+band+list) {
			t.Errorf("%d high: the exit row ends at y=%.1f; the list's 52vh ends at %.1f", h, exit.Y+exit.H, panel.Y+border+band+list)
		}
	}

	// A row the arrows bring up from under the list's end is shown whole
	// above the exit row. The 0.8.x app's ends under it: cmdk scrolls the
	// row to the scroller's edge, which the sticky exit row covers
	// (PARITY.md, kept native).
	s, tt, _ := openPalette(t, 1280, 800, "night")
	p := s.paletteState()
	for i := 0; i < 12 && p.sel != "album-ca-3"; i++ {
		tt.Key(0, ui.KeyDown)
		settle(tt)
	}
	shot(t, tt, "leftover-palette-arrowed-to-the-fold")
	row, exit := found(t, tt, "Nightjar"), found(t, tt, "See all results for “night”")
	if p.sel != "album-ca-3" || row.H < 50 || row.Y+row.H > exit.Y {
		t.Errorf("selected %q; its row is at y=%.1f, %.1f tall, and the exit row starts at %.1f: the selected row is not whole above it",
			p.sel, row.Y, row.H, exit.Y)
	}

	// Nothing but the exit row: the list's p-2 above it, its mt-1.5, and
	// the bottom padding its -mb-2 takes back.
	_, tt, _ = openPalette(t, 1280, 800, "zzz")
	shot(t, tt, "leftover-palette-exit-alone")
	panel := found(t, tt, "Command palette")
	exit = found(t, tt, "See all results for “zzz”")
	if want := float32(border + band + 8 + 6 + exitH + border); !near1(panel.H, want) {
		t.Errorf("the palette with the exit row alone is %.1f tall, the 0.8.x app's %.1f", panel.H, want)
	}
	if want := panel.Y + border + band + 8 + 6; !near1(exit.Y, want) {
		t.Errorf("the exit row alone is at y=%.1f, the 0.8.x app's at %.1f", exit.Y, want)
	}
}

// A palette row's artists are a `truncate` line (CommandPalette.tsx:580,
// 656: `<span className="truncate text-xs …">` around ArtistLinks, after
// "Album · " in an album's): the names that fit are drawn and the next
// is cut with an ellipsis, as a track row's is (aria.fm-kw5t.10). Here the line sat in a row
// beside the subtitle and was never narrower than all its names, so every
// name was drawn and the row's edge cut the last one mid-letter.
func TestPaletteArtistLineEndsWithAnEllipsis(t *testing.T) {
	const first, second, third = "Somewhere Far Away Forever", "Seven Long Winters Collective", "Guest"
	artists := []types.Artist{{ID: "ar-a", Name: first}, {ID: "ar-b", Name: second}, {ID: "ar-c", Name: third}}
	track := fixtureSongs[0]
	track.ID, track.URI, track.Name, track.Artists = "tr-wintering", track.URI+"-wintering", "Wintering Song", artists
	album := types.Album{ID: "al-wintering", Name: "Wintering Album", Artists: artists}
	open := func(w int, q string) *ui.Tester {
		s, tt, _ := newTestShell(t, w, 800, false)
		s.cache["user:tracks"] = &loaded{v: []types.SavedTrack{{Track: track}}, done: true}
		s.cache["user:albums"] = &loaded{v: []types.Album{album}, done: true}
		s.openPalette()
		settle(tt)
		tt.Type(q)
		settle(tt)
		tt.Advance(paletteDebounce + 20*time.Millisecond)
		settle(tt)
		return tt
	}
	has := func(tt *ui.Tester, text string) bool { _, ok := tt.Find(text); return ok }
	// The row is a 32px thumbnail in py-2 beside a text-sm line over one
	// text-xs line: 52. "Album · " ahead of the names is part of that one
	// line; its trailing space, which a text gives no width, was where it
	// broke in two ("Album" over "·"), at every width.
	oneLine := func(tt *ui.Tester, where, title string) {
		t.Helper()
		if row := found(t, tt, title); !near1(row.H, 52) {
			t.Errorf("%s is %.1f tall, the 0.8.x app's 52", where, row.H)
		}
		for _, text := range paletteTexts(tt) {
			if strings.HasPrefix(text, "Album ·") {
				if r := found(t, tt, text); !near1(r.H, 16) {
					t.Errorf("%s: %q is %.1f tall, more than its one text-xs line of 16", where, text, r.H)
				}
			}
		}
	}
	// 360 wide: the panel is 331, and the first name fits beside the
	// thumbnail. A track's buttons leave no room for any of the second; an
	// album has none, and room for part of it.
	for _, c := range []struct {
		kind, q, title string
		cut            bool
	}{
		{"a track", "wintering song", track.Name, false},
		{"an album", "wintering album", album.Name, true},
	} {
		tt := open(360, c.q)
		shot(t, tt, "leftover-palette-artists-360-"+strings.Fields(c.kind)[1])
		row := found(t, tt, c.title)
		if !has(tt, first) {
			t.Fatalf("%s's row: the first artist is gone: %q", c.kind, paletteTexts(tt))
		}
		cut, drawn := tt.Find(second)
		if drawn != c.cut {
			t.Errorf("%s's row: the second artist drawn %v, want %v", c.kind, drawn, c.cut)
		}
		if drawn && cut.X+cut.W > row.X+row.W-8 {
			t.Errorf("%s's row: %q runs to x=%.0f in a row that ends at %.0f", c.kind, second, cut.X+cut.W, row.X+row.W)
		}
		if has(tt, third) {
			t.Errorf("%s's row: an artist after the one that didn't fit is drawn", c.kind)
		}
		// The cut name has its own ellipsis.
		if has(tt, "…") == c.cut {
			t.Errorf("%s's row: a lone ellipsis is %v, want %v: %q", c.kind, c.cut, !c.cut, paletteTexts(tt))
		}
		oneLine(tt, c.kind+"'s row, 360 wide", c.title)

		// Wide enough for all three: every name, no ellipsis.
		tt = open(1280, c.q)
		oneLine(tt, c.kind+"'s row, 1280 wide", c.title)
		for _, name := range []string{first, second, third} {
			if !has(tt, name) {
				t.Errorf("%s's row, 1280 wide: %q is not drawn", c.kind, name)
			}
		}
		if has(tt, "…") {
			t.Errorf("%s's row, 1280 wide: every artist fits and the line still ends with an ellipsis", c.kind)
		}
		// A name narrower than its letters is drawn with an ellipsis.
		if whole := found(t, tt, second); drawn && (cut.W >= whole.W || cut.W < artistCutMin) {
			t.Errorf("%s's row, 360 wide: %q is %.0f wide and %.0f whole, want it cut and at least %d", c.kind, second, cut.W, whole.W, artistCutMin)
		}
	}
}

// Shift with an arrow on a focused slider steps it, as the arrow alone
// does. Chromium's range input takes an arrow whatever modifiers are held
// (run headless, 153: Shift, Ctrl or Alt with any arrow moves a range one
// step and fires input and change), and useGlobalShortcuts leaves a focused
// range its arrows (`inputType === "range" && e.key.startsWith("Arrow")`),
// so the volume moves a point and the seek line a second, committed on
// key-up like any arrow's. MyGo's slider answers the bare arrows only, and
// a shifted one did nothing at all.
func TestShiftArrowStepsTheFocusedSlider(t *testing.T) {
	s, tt, calls := newTestShell(t, 1280, 800, false)
	rec := &pbSeeks{Backend: s.b}
	s.b = rec

	r := found(t, tt, "Volume")
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	settle(tt)
	pbQuiet(calls)
	if !tt.Focused("Volume") {
		t.Fatal("setup: the volume slider doesn't have the focus")
	}
	for _, c := range []struct {
		name string
		key  ui.Key
		by   float64
	}{{"→", ui.KeyRight, 1}, {"←", ui.KeyLeft, -1}, {"↑", ui.KeyUp, 1}, {"↓", ui.KeyDown, -1}} {
		was := s.st.volume
		tt.Key(ui.Shift, c.key)
		settle(tt)
		if got := pbQuiet(calls); s.st.volume != was+c.by || !hasCall(got, "volume") {
			t.Errorf("Shift+%s on the focused volume slider: volume %v to %v, calls %q; a browser steps it by %v and the 0.8.x app sends it",
				c.name, was, s.st.volume, got, c.by)
		}
	}
	if len(rec.seeks) != 0 {
		t.Errorf("Shift with an arrow on the volume slider seeked: %v", rec.seeks)
	}

	s, tt, calls = newTestShell(t, 1280, 800, false)
	rec = &pbSeeks{Backend: s.b}
	s.b = rec
	focusSeek(t, tt)
	pbQuiet(calls)
	at := s.st.positionMs(testNow(tt))
	tt.Key(ui.Shift, ui.KeyRight)
	settle(tt)
	pbQuiet(calls)
	// The slider's own step, once, from where it stood: not the keymap's
	// five seconds, and not nothing.
	if len(rec.seeks) != 1 || rec.seeks[0] < at+1000 || rec.seeks[0] >= at+2000 {
		t.Fatalf("Shift+→ on the focused seek line from %d sent seeks %v; a browser steps it one second, committed on key-up", at, rec.seeks)
	}
	rec.seeks = nil
	tt.Key(ui.Shift, ui.KeyLeft)
	settle(tt)
	pbQuiet(calls)
	if len(rec.seeks) != 1 || rec.seeks[0] < at || rec.seeks[0] >= at+1000 {
		t.Errorf("Shift+← on the focused seek line sent seeks %v; want one second back, to %d", rec.seeks, at)
	}
	if s.st.dragging {
		t.Error("after the key-up the seek line is still held")
	}
}

// Preferences' pane is `flex-1 min-h-0 overflow-y-auto px-5 py-4`
// (PreferencesModal.tsx:148), and overflow-y: auto makes the other axis
// auto too: a row whose control runs past the pane's edge, as the
// display-scale stepper does in the 360 minimum window zoomed in, is
// reached by scrolling the pane sideways. Here the pane scrolled one way
// only and the stepper's + was cut off for good.
func TestPreferencesPaneScrollsSidewaysToAnOverrunControl(t *testing.T) {
	for _, zoom := range []float32{1.5} {
		s, tt, _ := openPrefs(t, 360, 480)
		s.setZoom(zoom, testNow(tt))
		settle(tt)
		tt.Advance(2 * zoomHold) // the readout leaves
		settle(tt)
		dialog := found(t, tt, "Preferences")
		// Whole inside the dialog's border, in the window's pixels.
		whole := func(label string) bool {
			r, ok := tt.Find(label)
			return ok && r.W > 0 && r.X >= dialog.X && r.X+r.W <= dialog.X+dialog.W-1
		}
		if whole("Increase display scale") {
			t.Fatalf("at %v%% the stepper's + already fits: nothing to scroll to", zoom*100)
		}
		label := found(t, tt, "Display scale")
		// A sideways scroll with the pointer over the pane, further than
		// there is to go.
		tt.Scroll(ui.Point{X: dialog.X + dialog.W/2, Y: dialog.Y + dialog.H/2}, 2000, 0)
		settle(tt)
		shot(t, tt, "leftover-prefs-360-scrolled-at-"+itoa(int(zoom*100)))
		if !whole("Increase display scale") {
			r, _ := tt.Find("Increase display scale")
			t.Errorf("at %v%% the pane scrolled sideways leaves the stepper's + at x=%.1f, %.1f wide, in a dialog that ends at %.1f: it can't be reached",
				zoom*100, r.X, r.W, dialog.X+dialog.W)
			continue
		}
		// The scroll ends where the furthest control does, the hotkey
		// hints' three-way one at the foot of the tab: flush with the
		// pane's scrollport, none of the pane's px-5 after it, as Chromium
		// ends a scroller on what overflows its content box (run headless
		// on this markup). The pane overflows downward too, so the
		// scrollport is the pane less its 10px scrollbar (globals.css), the
		// room it gives that bar while it has something to scroll
		// (aria.fm-i24e.33). Its last segment is 2 inside the control's
		// border and padding.
		tt.Scroll(ui.Point{X: dialog.X + dialog.W/2, Y: dialog.Y + dialog.H/2}, 0, 2000)
		settle(tt)
		shot(t, tt, "leftover-prefs-360-scrolled-to-hints-at-"+itoa(int(zoom*100)))
		last := found(t, tt, "Never")
		if edge := dialog.X + dialog.W - zoom - scrollGutter*zoom; !near1(last.X+last.W+3*zoom, edge) {
			t.Errorf("at %v%% the furthest control ends at x=%.1f at the end of the sideways scroll; the pane's edge is at %.1f",
				zoom*100, last.X+last.W+3*zoom, edge)
		}
		tt.Scroll(ui.Point{X: dialog.X + dialog.W/2, Y: dialog.Y + dialog.H/2}, 0, -2000)
		settle(tt)
		// Scrolled back, the label is where and as it was: the row is laid
		// out in the pane's width, not in the room there is to scroll.
		tt.Scroll(ui.Point{X: dialog.X + dialog.W/2, Y: dialog.Y + dialog.H/2}, -2000, 0)
		settle(tt)
		if back := found(t, tt, "Display scale"); back != label {
			t.Errorf("at %v%% the label was %v before the scroll and is %v after scrolling back", zoom*100, label, back)
		}
		tt.Scroll(ui.Point{X: dialog.X + dialog.W/2, Y: dialog.Y + dialog.H/2}, 2000, 0)
		settle(tt)
		// The stepper still works where it now is (+ is at its limit).
		if err := tt.Click("Decrease display scale"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if got := s.zoom().factor; got != 1.25 {
			t.Errorf("the stepper scrolled into view took the zoom from 1.5 to %v, want 1.25", got)
		}
	}

	// With room for every row, there is nowhere to scroll sideways to.
	_, tt, _ := openPrefs(t, 1280, 800)
	dialog, before := found(t, tt, "Preferences"), found(t, tt, "Display scale")
	tt.Scroll(ui.Point{X: dialog.X + dialog.W/2, Y: dialog.Y + dialog.H/2}, 2000, 0)
	settle(tt)
	if after := found(t, tt, "Display scale"); after != before {
		t.Errorf("1280 wide: a sideways scroll moved the pane's rows from %v to %v", before, after)
	}
}

// The sign-in stage's light (globals.css's .signin-light) is two faint
// rose glows over the stage's ground; its third layer, the vignette, is the
// ground's own color under them and changes nothing. A browser draws the
// gradients dithered a pixel at a time, which no eye resolves. Here the
// light was composed, dithered and all, in a bitmap an eighth of the
// stage's size and stretched: every dither cell came out 8 pixels across,
// and each color channel and the alpha rounded on its own, so a ground
// that is not black (Nord's #2e3440) showed a mottle of off-by-one blocks,
// even where no light falls at all.
func TestSignInLightLeavesNoTextureOnAnyGround(t *testing.T) {
	for _, ref := range []string{"", "builtin:nord", "builtin:gruvbox-dark", "builtin:everforest"} {
		f := newFixture()
		if ref != "" {
			f = fixtureWithTheme(ref)
		}
		s, tt := shellOverBackend(t, f, 1280, 800, func(s *Shell) { s.acct.signedIn = false })
		if !tt.HasText(signInHeadline) {
			t.Fatalf("%q: not on the sign-in stage: %q", ref, tt.Texts())
		}
		name := strings.TrimPrefix(ref, "builtin:")
		if name == "" {
			name = "default"
		}
		shot(t, tt, "leftover-signin-light-"+name)
		img, bg := tt.Image(), toRGBA(s.k.Background)

		// Above both glows (the nearer one ends at y=170 in a stage 800
		// high) and under the wordmark's band there is only the ground.
		off, worst := 0, bg
		for y := 48; y < 160; y++ {
			for x := 8; x < 1272; x++ {
				if px := img.RGBAAt(x, y); px != bg {
					off++
					worst = px
				}
			}
		}
		if off > 0 {
			t.Errorf("%s: %d pixels of the stage's top, where no light falls, are not the ground %v (one is %v)", name, off, bg, worst)
		}

		// Inside the larger glow, left of the mark and above the copy: the
		// light falls off evenly there, so the mean of each 8×8 block steps
		// evenly from one block to the next. A dither cell 8 pixels across
		// makes whole blocks jump a level against their neighbors.
		const x0, y0, cols, rows = 560, 184, 12, 10
		mean := func(bx, by, ch int) float64 {
			sum := 0
			for y := y0 + by*8; y < y0+by*8+8; y++ {
				for x := x0 + bx*8; x < x0+bx*8+8; x++ {
					px := img.RGBAAt(x, y)
					sum += int([3]uint8{px.R, px.G, px.B}[ch])
				}
			}
			return float64(sum) / 64
		}
		var jump float64
		lit := false
		for ch := range 3 {
			for by := range rows {
				for bx := 1; bx < cols-1; bx++ {
					a, b, c := mean(bx-1, by, ch), mean(bx, by, ch), mean(bx+1, by, ch)
					jump = max(jump, math.Abs(a-2*b+c))
					lit = lit || b != float64([3]uint8{bg.R, bg.G, bg.B}[ch])
				}
			}
		}
		if !lit {
			t.Errorf("%s: no light at all where the larger glow should fall", name)
		}
		if jump > 0.5 {
			t.Errorf("%s: inside the glow an 8×8 block's mean is %.2f of a level off the line between its neighbors': the dither shows as a texture (a per-pixel one stays under 0.5)", name, jump)
		}
	}
}

// Every page scrolls in a container that keeps a scrollbar's width free
// whether or not it has anything to scroll: App.tsx's <main> (Library,
// Search) and each PageStack card are `scrollbar-gutter: stable`, and
// globals.css makes a scrollbar 10px (`*::-webkit-scrollbar { width: 10px
// }`). So a page's content, its header included, ends 10 short of the
// window's edge plus its own padding. MyGo's scrollbar floats over the
// content and takes no room, and nothing held the 10 for it: every row ran
// 10 further right, and a grid's cards were 2 (five columns) to 5 (two)
// wider, each row of them that much taller.
//
// The numbers are the 0.8.x app's, read off its DOM on this fixture.
func TestPagesKeepTheScrollbarsGutter(t *testing.T) {
	check := func(what string, got, want float32) {
		t.Helper()
		if !near1(got, want) {
			t.Errorf("%s is %.2f, the 0.8.x app's is %.2f", what, got, want)
		}
	}

	// The Library's album grid at the widths the 0.8.x app's columns or
	// padding changed at: the first card's left edge, and where the row
	// ends, 10 short of the page's padding. The cards between are as many
	// as fit at cardMin or wider (aria.fm-0hrx.34), no longer the 0.8.x
	// app's count.
	for _, c := range []struct {
		w         int
		left, pad float32
	}{
		{1600, 248, 24},
		{1280, 248, 24},
		{1100, 248, 24},
		{800, 248, 24},
		{622, 72, 16},
		{420, 16, 16},
	} {
		s, tt, _ := newTestShell(t, c.w, 800, false)
		s.tab = "albums"
		settleMotion(tt)
		shot(t, tt, "leftover-gutter-albums-"+itoa(c.w))
		albums, _ := s.b.GetSavedAlbumsAll()
		cols := s.pageColumns()
		right := float32(c.w) - c.pad - scrollGutter
		first, last := found(t, tt, albums[0].Name), found(t, tt, albums[cols-1].Name)
		at := itoa(c.w) + " wide, " + itoa(cols) + " columns: "
		check(at+"the first album card's left edge", first.X, c.left)
		check(at+"the right edge of the row of cards", last.X+last.W, right)
		if want := (right - c.left - float32(cols-1)*cardGap) / float32(cols); !near1(first.W, want) {
			t.Errorf("%san album card is %.2f wide, want %.2f", at, first.W, want)
		}
		if first.Y != last.Y {
			t.Errorf("%s%q and %q are not one row", at, albums[0].Name, albums[cols-1].Name)
		}
	}

	// A track row's last cell, the duration (w-10 sm:w-12, right-aligned),
	// on each page that has rows, wide and narrow.
	search := func(s *Shell, tt *ui.Tester) {
		s.navigate(route{kind: "search"})
		settleMotion(tt)
		typeSearch(tt, "night", searchDebounce)
		settleMotion(tt)
	}
	nav := func(r route) func(*Shell, *ui.Tester) {
		return func(s *Shell, tt *ui.Tester) { s.navigate(r); settleMotion(tt) }
	}
	for _, c := range []struct {
		page, duration string
		open           func(*Shell, *ui.Tester)
		at1280, at420  float32
	}{
		{"Liked Songs", "3:43", func(*Shell, *ui.Tester) {}, 1238, 388},
		{"an album", "4:02", nav(route{kind: "album", id: "al-1"}), 1229, 379},
		{"a playlist", "3:43", nav(route{kind: "playlist", id: "pl-1"}), 1238, 388},
		{"a station", "3:43", nav(route{kind: "station", id: fixtureStationSeed}), 1238, 380},
		{"an artist", "3:43", nav(route{kind: "artist", id: fixtureArtistID}), 1229, 379},
		{"Search", "3:39", search, 1238, 380},
	} {
		for _, w := range []int{1280, 420} {
			s, tt, _ := newTestShell(t, w, 800, false)
			c.open(s, tt)
			shot(t, tt, "leftover-gutter-"+strings.ReplaceAll(c.page, " ", "-")+"-"+itoa(w))
			want := c.at1280
			if w == 420 {
				want = c.at420
			}
			d := found(t, tt, c.duration)
			check(itoa(w)+" wide, "+c.page+": the right edge of a row's duration", d.X+d.W, want)
			if c.page == "Liked Songs" {
				// The Library's header is inside the same scroller: its
				// px-4 sm:px-6, then the gutter.
				shuffle := found(t, tt, "Shuffle")
				check(itoa(w)+" wide: Shuffle's right edge", shuffle.X+shuffle.W, float32(w)-libraryPadX(float32(w))-10)
			}
		}
	}
}

// fetchedImages is an image cache that has nothing and remembers what it
// was asked for.
type fetchedImages struct {
	mu   sync.Mutex
	urls map[string]bool
}

func (f *fetchedImages) Image(_ context.Context, raw string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.urls == nil {
		f.urls = map[string]bool{}
	}
	f.urls[raw] = true
	return nil, errors.New("image cache: nothing here")
}

func (f *fetchedImages) FrostImage(ctx context.Context, raw string) ([]byte, error) {
	return f.Image(ctx, "frost:"+raw)
}

func (f *fetchedImages) fetched(url string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.urls[url]
}
