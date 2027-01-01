package window

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"aria.fm/pkg/types"
)

// popularRows opens the fixture artist's page with tracks as its Popular
// list: rows with the track number, a wrapping title and, from 768 wide,
// the album column.
func popularRows(t *testing.T, w, h int, tracks ...types.Track) (*Shell, *ui.Tester, chan string) {
	t.Helper()
	s, tt, calls, rb := rowsShell(t, w, h, false)
	rb.top = tracks
	onShell(s, tt, func() { s.navigate(route{kind: "artist", id: fixtureArtistID}) })
	settle(tt)
	return s, tt, calls
}

// rowTrack is a fixture track with its name and album name replaced.
func rowTrack(i int, name, album string) types.Track {
	t := fixtureTopTracks[i]
	t.ID, t.URI = t.ID+"-row", t.URI+"-row"
	if name != "" {
		t.Name = name
	}
	if album != "" {
		t.Album.Name = album
	}
	return t
}

// rowHeart is where a row's heart is from 768 wide, by TrackRow's own
// geometry (every heart shares one label, so Find can't pick a row's): the
// duration is the row's last cell, 48 wide, and before it, a 12 gap apart,
// come the 26-wide add-to-queue button and the 26-wide heart.
func rowHeart(row ui.Rect) ui.Rect {
	const dur, gap, btn = 48, 12, 26
	right := row.X + row.W - 8 // the row's own padding
	x := right - dur - gap - btn - gap - btn
	return ui.Rect{X: x, Y: row.Y, W: btn, H: row.H}
}

// TrackRow's album column is `min-w-0 flex-1 truncate` with a `truncate
// max-w-full` button in it: a name wider than the column ends inside it
// (aria.fm-i24e.19.14).
func TestAlbumColumnStaysInItsCell(t *testing.T) {
	const long = "Creature In The Black Night (Deluxe Tenth Anniversary Edition) [Remastered and Expanded, With Demos and Live Sessions]"
	// From 768 the album column shows while the title keeps titleMin
	// beside it: at 800, with the sidebar out, it gives way
	// (aria.fm-0hrx.32), so the narrower width here is 960.
	for _, w := range []int{1100, 960} {
		_, tt, _ := popularRows(t, w, 800,
			rowTrack(0, "Plain Title", long),
			rowTrack(1, "Another Title", "Short"),
		)
		shot(t, tt, "row-long-album-"+itoa(w))
		album, ok := tt.Find(long)
		if !ok {
			t.Fatalf("%d: no album column for the long name: %q", w, tt.Texts())
		}
		row, ok := tt.Find("Plain Title")
		if !ok {
			t.Fatalf("%d: no row", w)
		}
		heart := rowHeart(row)
		t.Logf("%d: album x=%.0f..%.0f, heart x=%.0f, row ends x=%.0f", w, album.X, album.X+album.W, heart.X, row.X+row.W)
		if album.X+album.W > heart.X {
			t.Errorf("%d wide: the album name runs %.0fpx past the heart's left edge (ends x=%.0f, row ends x=%.0f)",
				w, album.X+album.W-heart.X, album.X+album.W, row.X+row.W)
		}
		if album.W < 40 {
			t.Errorf("%d wide: the album column is %.0fpx wide", w, album.W)
		}
	}
}

// unbreakable is a title with no break point: 135 letters.
const unbreakable = "Pneumonoultramicroscopicsilicovolcanoconiosis" +
	"Pneumonoultramicroscopicsilicovolcanoconiosis" +
	"Pneumonoultramicroscopicsilicovolcanoconiosis"

// A wrapping row's title is `line-clamp-2 break-words`: a title that is
// one unbroken run breaks inside the word and stops at two lines, in its
// own cell. The linked title (a button sized to its text) and the plain
// one both do (aria.fm-i24e.19.39). In a cell too narrow to wrap in, 420
// wide, the title keeps to one line and ends in an ellipsis rather than
// breaking letter by letter (aria.fm-0hrx.32).
func TestUnbreakableTitleBreaksAndClampsInAWrappingRow(t *testing.T) {
	for _, w := range []int{1100, 622, 420} {
		// Artist Popular: the title links to the album.
		_, tt, _ := popularRows(t, w, 800,
			rowTrack(0, unbreakable, ""),
			rowTrack(1, "Short", ""),
		)
		shot(t, tt, "row-unbreakable-linked-"+itoa(w))
		checkWrappedTitle(t, tt, "artist Popular", w, fmtTime(fixtureTopTracks[0].DurationMs))

		// The album page: the title is plain text.
		s, tt, _, rb := rowsShell(t, w, 800, false)
		rb.albumTitle = unbreakable
		onShell(s, tt, func() { s.navigate(route{kind: "album", id: "al-2"}) })
		settle(tt)
		shot(t, tt, "row-unbreakable-plain-"+itoa(w))
		checkWrappedTitle(t, tt, "album", w, "3:44")
	}
}

// checkWrappedTitle holds the row titled unbreakable to its cells: the
// duration (dur) still inside the row, the title on two lines, and none of
// it drawn across the gap before the heart.
func checkWrappedTitle(t *testing.T, tt *ui.Tester, page string, w int, dur string) {
	t.Helper()
	// The row's label is its track's name, and the row is drawn before the
	// title inside it, so Find gives the row.
	row, ok := tt.Find(unbreakable)
	if !ok {
		t.Fatalf("%s %d: no row: %q", page, w, tt.Texts())
	}
	d, ok := tt.Find(dur)
	if !ok {
		t.Fatalf("%s %d: no duration %s: %q", page, w, dur, tt.Texts())
	}
	if d.Y < row.Y || d.Y > row.Y+row.H {
		t.Fatalf("%s %d: %s at y=%.0f is not the row's (y=%.0f..%.0f)", page, w, dur, d.Y, row.Y, row.Y+row.H)
	}
	if d.X+d.W > row.X+row.W {
		t.Errorf("%s %d wide: the title pushed the duration out of the row: it ends at x=%.0f, the row at x=%.0f",
			page, w, d.X+d.W, row.X+row.W)
	}
	img := tt.Image()
	ink := func(r ui.Rect) (top, bottom int, any bool) {
		top, bottom = -1, -1
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+r.W); x++ {
				if img.RGBAAt(x, y).R > 170 {
					if top < 0 {
						top = y
					}
					bottom = y
					break
				}
			}
		}
		return top, bottom, top >= 0
	}
	// The heart is the 26-wide button before the duration, past the
	// add-to-queue button from 768; the gap before it is the row's (12 from
	// 640, 8 below).
	gap := float32(8)
	if w >= bpSM {
		gap = 12
	}
	heart := d.X - gap - 26
	if w >= bpMD {
		heart -= 26 + gap
	}
	if _, _, any := ink(ui.Rect{X: heart - gap + 2, Y: row.Y, W: gap - 4, H: row.H}); any {
		t.Errorf("%s %d wide: the title is drawn across the gap before the heart (x=%.0f)", page, w, heart-gap)
	}
	// The title starts after the row's padding, its 40 (36) lead and a gap.
	lead := float32(36 + 6)
	if w >= bpSM {
		lead = 40 + 8
	}
	top, bottom, any := ink(ui.Rect{X: row.X + lead + gap, Y: row.Y, W: 80, H: row.H})
	if !any {
		t.Fatalf("%s %d: no title drawn", page, w)
	}
	// A line of text-sm is about 11 of ink; two lines span a line height
	// more, three would span two more.
	if h := bottom - top + 1; w < bpXS && (h < 6 || h > 16) {
		t.Errorf("%s %d wide: the title's ink is %dpx tall, want one line (about 10)", page, w, h)
	} else if h := bottom - top + 1; w >= bpXS && (h < 24 || h > 40) {
		t.Errorf("%s %d wide: the title's ink is %dpx tall, want two lines (about 28 to 34)", page, w, h)
	}
}

// AlbumPage's hero lists the album's artists in a wrapping div
// (AlbumPage.tsx:256-272): an album credited to several shows every one of
// them, on as many lines as that takes, each a link that can be reached
// (aria.fm-i24e.19.39).
func TestAlbumHeroArtistsWrap(t *testing.T) {
	artists := []types.Artist{
		{ID: "ar-h1", Name: "The Midnight Collective Orchestra"},
		{ID: "ar-h2", Name: "Somewhere Far Away From Here"},
		{ID: "ar-h3", Name: "Dayseeker"},
		{ID: "ar-h4", Name: "A Featured Guest With A Long Name"},
		{ID: "ar-h5", Name: "Another Collaborator Entirely"},
		{ID: "ar-h6", Name: "Last One Listed"},
	}
	for _, w := range []int{1100, 622, 420} {
		s, tt, _, rb := rowsShell(t, w, 800, false)
		rb.albumArtists = artists
		onShell(s, tt, func() { s.navigate(route{kind: "album", id: "al-2"}) })
		settle(tt)
		shot(t, tt, "album-hero-artists-"+itoa(w))
		lines := map[float32]bool{}
		for _, a := range artists {
			r, ok := tt.Find(a.Name)
			if !ok {
				t.Errorf("%d wide: no link for %q", w, a.Name)
				continue
			}
			lines[r.Y] = true
			if r.X+r.W > float32(w) || r.W < 20 {
				t.Errorf("%d wide: %q is at x=%.0f..%.0f, cut off by the window's edge", w, a.Name, r.X, r.X+r.W)
			}
			// The whole name is drawn: its link is as wide as its text.
			if textW := measureSans(a.Name, textSM.px); r.W+1 < textW {
				t.Errorf("%d wide: %q is %.0f wide in a link %.0f wide: cut short", w, a.Name, textW, r.W)
			}
		}
		if len(lines) < 2 {
			t.Errorf("%d wide: six artists on %d line(s)", w, len(lines))
		}
		// The last one is a link that works.
		if err := tt.Click("Last One Listed"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if r := s.nav.current(); r.kind != "artist" || r.id != "ar-h6" {
			t.Errorf("%d wide: the last artist's link went to %+v", w, r)
		}
	}
}

// measureSans is the width of text on one line in the app's sans at size,
// in the body's tracking, as the app draws it.
func measureSans(text string, size float32) float32 {
	RegisterFonts()
	w := ui.ShapeText(text, style.Of(style.Font(fontFor(size)), style.FontSize(size), style.LetterSpacing(bodyTracking)), 0).Width
	return w
}

// TrackRow's goTrack leaves the one-shot focus hint before it navigates, so
// the album opens on the track whose title was clicked; the album column
// deliberately does not, as it means "take me to the album"
// (TrackRow.tsx:151-164, aria.fm-i24e.19.23).
func TestTitleClickOpensTheAlbumOnThatTrack(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 620, true)
	// The library's first rows. Find gives the row (its label is the
	// track's name); the title's own button starts after the row's
	// padding, cover and gap.
	row, ok := tt.Find("Sleeptalk")
	if !ok {
		t.Fatalf("no Sleeptalk among %q", tt.Texts())
	}
	tt.ClickAt(ui.Point{X: row.X + 8 + 40 + 12 + 10, Y: row.Y + 16})
	settle(tt)
	cur := s.nav.current()
	if cur.kind != "album" || cur.id != "al-0" {
		t.Fatalf("the title went to %+v", cur)
	}
	st := pageState(s, cur, func() *albumState { return &albumState{} })
	if st.focusURI != fixtureSongs[0].URI { // Sleeptalk's
		t.Errorf("the album page got no focus hint for the clicked title: focusURI %q", st.focusURI)
	}

	// The album column of another album's row: no hint.
	onShell(s, tt, func() { s.nav.back() })
	settle(tt)
	if err := tt.Click("Dark Sun"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	cur = s.nav.current()
	if cur.kind != "album" || cur.id != "al-2" {
		t.Fatalf("the album column went to %+v", cur)
	}
	if st := pageState(s, cur, func() *albumState { return &albumState{} }); st.focusURI != "" {
		t.Errorf("the album column left a focus hint: focusURI %q", st.focusURI)
	}
}

// A contextmenu event bubbles: on a row's heart, its add-to-queue button,
// its duration or its number it reaches the row's onContextMenu and opens
// the track's menu; on a hero's artist link, its Play button or its label
// it reaches the header's and opens the page's (aria.fm-i24e.19.48).
func TestRightClickOnARowsControlsOpensTheRowMenu(t *testing.T) {
	s, tt, _ := newTestShell(t, 1280, 800, true)
	onShell(s, tt, func() { s.navigate(route{kind: "album", id: "al-2"}) })
	settle(tt)
	row, ok := tt.Find("Neon Grave")
	if !ok {
		t.Fatal("no row")
	}
	dur, ok := tt.Find("4:00")
	if !ok {
		t.Fatalf("no duration: %q", tt.Texts())
	}
	y := row.Y + row.H/2
	// Right to left inside the row: duration (48), gap 12, add-to-queue
	// (26), gap 12, heart (26).
	spots := []struct {
		name string
		x    float32
	}{
		{"the duration", dur.X + dur.W/2},
		{"the add-to-queue button", dur.X - 12 - 13},
		{"the heart", dur.X - 12 - 26 - 12 - 13},
		{"the row's number", row.X + 8 + 20},
		{"empty row space", row.X + row.W/2},
	}
	for _, sp := range spots {
		onShell(s, tt, func() { s.closeMenu() })
		settle(tt)
		tt.RightClickAt(ui.Point{X: sp.x, Y: y})
		settle(tt)
		if !s.menu.open {
			t.Errorf("a right-click on %s opened no menu", sp.name)
			continue
		}
		if rowsItem(s.menu.items, "Add to queue") == nil {
			t.Errorf("a right-click on %s opened %q, not the track's menu", sp.name, rowsLabels(s.menu.items))
		}
	}
	onShell(s, tt, func() { s.closeMenu() })
	settle(tt)
	heroMenu := func(page, label, want string) {
		t.Helper()
		if err := tt.RightClick(label); err != nil {
			t.Errorf("%s hero %q: %v", page, label, err)
			return
		}
		settle(tt)
		switch {
		case !s.menu.open:
			t.Errorf("a right-click on the %s hero's %q opened no menu", page, label)
		case rowsItem(s.menu.items, want) == nil:
			t.Errorf("a right-click on the %s hero's %q opened %q, not the %s's menu", page, label, rowsLabels(s.menu.items), page)
		}
		onShell(s, tt, func() { s.closeMenu() })
		settle(tt)
	}
	for _, label := range []string{"Dayseeker", "Play", "SINGLE"} {
		heroMenu("album", label, "Copy link to album")
	}
	onShell(s, tt, func() { s.navigate(route{kind: "playlist", id: "pl-1"}) })
	settle(tt)
	heroMenu("playlist", "Play", "Copy link to playlist")
}

// The playing row's leading edge bar is `absolute left-0 top-1 bottom-1
// w-0.5` on the row itself (TrackRow.tsx:202-207): flush with the row's
// left edge at every width, and 4 short of its top and bottom
// (aria.fm-i24e.19.48).
func TestPlayingRowEdgeBarSpansTheRow(t *testing.T) {
	for _, w := range []int{1100, 420} {
		s, tt, _ := newTestShell(t, w, 800, false)
		row, ok := tt.Find("Pale Moonlight")
		if !ok {
			t.Fatalf("%d: no playing row: %q", w, tt.Texts())
		}
		shot(t, tt, "row-edge-bar-"+itoa(w))
		img := tt.Image()
		p := s.k.Primary
		isBar := func(x, y int) bool {
			c := img.RGBAAt(x, y)
			near := func(a, b uint8) bool { return int(a) > int(b)-40 && int(a) < int(b)+40 }
			return near(c.R, p.R) && near(c.G, p.G) && near(c.B, p.B)
		}
		// Where the bar is: the first primary column within 6px of the
		// row's left edge, on the row's middle line.
		mid := int(row.Y + row.H/2)
		left := -100
		for x := int(row.X) - 6; x <= int(row.X)+6; x++ {
			if isBar(x, mid) {
				left = x
				break
			}
		}
		if left != int(row.X) {
			t.Errorf("%d wide: the edge bar starts at x=%d, the row at x=%.0f", w, left, row.X)
			continue
		}
		top, bottom := mid, mid
		for isBar(left, top-1) {
			top--
		}
		for isBar(left, bottom+1) {
			bottom++
		}
		got, want := float32(bottom-top+1), row.H-8
		if got < want-2 || got > want+1 {
			t.Errorf("%d wide: the edge bar is %.0f tall in a row %.0f tall, want %.0f (4 short of each end)", w, got, row.H, want)
		}
	}
}

// rtlTitle reads right to left.
const rtlTitle = "مرحبا بالعالم أغنية"

// A title that reads right to left still starts at the left of its cell,
// beside the row's number and over its artist line, as the TSX's does in a
// left-to-right page (TrackRow.tsx:273-288): the plain title that fills
// its cell, and the second line of a linked one that wraps
// (aria.fm-i24e.19.48).
func TestRightToLeftTitleStaysAtTheLeft(t *testing.T) {
	// leftInk is the x of the leftmost bright pixel of the title in rows
	// y0..y1 of the row's text cell, and its top and bottom.
	scan := func(tt *ui.Tester, row ui.Rect, y0, y1 int) (left, top, bottom int) {
		img := tt.Image()
		cell := int(row.X) + 8 + 40 + 12
		left, top, bottom = -1, -1, -1
		for y := y0; y <= y1; y++ {
			for x := cell - 2; x < int(row.X+row.W)-150; x++ {
				if img.RGBAAt(x, y).R > 170 {
					if left < 0 || x < left {
						left = x
					}
					if top < 0 {
						top = y
					}
					bottom = y
					break
				}
			}
		}
		return left, top, bottom
	}
	const w = 1100

	// The album page: a plain title, as wide as its cell.
	s, tt, _, rb := rowsShell(t, w, 800, false)
	rb.albumTitle = rtlTitle
	onShell(s, tt, func() { s.navigate(route{kind: "album", id: "al-2"}) })
	settle(tt)
	shot(t, tt, "row-rtl-plain")
	row, ok := tt.Find(rtlTitle)
	if !ok {
		t.Fatalf("no row: %q", tt.Texts())
	}
	// The title finds the row's option of the album's list (aria.fm-q8sq),
	// its slice of the panel: the row is the panel's padding and edge (9)
	// in from it.
	cell := int(row.X) + 9 + 8 + 40 + 12
	if left, _, _ := scan(tt, row, int(row.Y), int(row.Y+row.H)); left < 0 || left > cell+6 {
		t.Errorf("album row: the right-to-left title starts at x=%d; its cell starts at x=%d", left, cell)
	}

	// Artist Popular: a linked title long enough to wrap.
	long := rtlTitle + " " + rtlTitle + " " + rtlTitle + " " + rtlTitle
	_, tt, _ = popularRows(t, w, 800, rowTrack(0, long, ""))
	shot(t, tt, "row-rtl-wrapped")
	row, ok = tt.Find(long)
	if !ok {
		t.Fatalf("no row: %q", tt.Texts())
	}
	cell = int(row.X) + 8 + 40 + 12
	_, top, bottom := scan(tt, row, int(row.Y), int(row.Y+row.H))
	if bottom-top < 22 {
		t.Fatalf("the long title did not wrap: ink %d..%d", top, bottom)
	}
	if left, _, _ := scan(tt, row, (top+bottom)/2+3, bottom); left < 0 || left > cell+6 {
		t.Errorf("artist row: the wrapped title's second line starts at x=%d; its cell starts at x=%d", left, cell)
	}
}

// A row's artists are one line of links. The first that doesn't fit whole
// is cut with an ellipsis, in the room there is, and the ones after it are
// not drawn (aria.fm-kw5t.10; the line used to drop it whole and end in
// ", …", aria.fm-i24e.19.48). Where only a letter or two of it would fit it
// is still dropped.
func TestArtistsThatDoNotFitEndWithAnEllipsis(t *testing.T) {
	const first, second, third = "Somewhere Far Away Forever", "Seven Long Winters Collective", "Guest"
	track := fixtureSongs[0]
	track.ID, track.URI, track.Name = track.ID+"-two", track.URI+"-two", "Two Artists"
	track.Artists = []types.Artist{{ID: "ar-a", Name: first}, {ID: "ar-b", Name: second}, {ID: "ar-c", Name: third}}
	open := func(w int) (*Shell, *ui.Tester) {
		s, tt, _ := newTestShell(t, w, 800, true)
		onShell(s, tt, func() { s.setLikedSongs(&types.SavedTracksPage{Items: []types.SavedTrack{{Track: track}}, Total: 1}) })
		settle(tt)
		return s, tt
	}
	has := func(tt *ui.Tester, text string) bool { _, ok := tt.Find(text); return ok }

	// 420 wide: the first name fits, the second doesn't.
	_, tt := open(420)
	shot(t, tt, "row-artists-ellipsis-420")
	if !has(tt, first) {
		t.Fatalf("the first artist is gone: %q", tt.Texts())
	}
	cut, ok := tt.Find(second)
	if !ok {
		t.Fatalf("the second artist is dropped whole, with room for part of it: %q", tt.Texts())
	}
	heart, ok := tt.Find("Remove from Liked Songs")
	if !ok {
		t.Fatalf("no heart: %q", tt.Texts())
	}
	if cut.X+cut.W > heart.X {
		t.Errorf("the second artist runs to x=%.0f, over the heart at %.0f", cut.X+cut.W, heart.X)
	}
	if has(tt, third) {
		t.Error("an artist after the one that didn't fit is drawn")
	}
	if tt.HasText("…") {
		t.Errorf("a second ellipsis follows the cut name's own: %q", tt.Texts())
	}

	// Wide enough for all three: every name, no ellipsis.
	_, tt = open(1280)
	shot(t, tt, "row-artists-ellipsis-1280")
	for _, name := range []string{first, second, third} {
		if !has(tt, name) {
			t.Errorf("1280 wide: %q is not drawn", name)
		}
	}
	if tt.HasText("…") {
		t.Error("1280 wide: every artist fits and the line still ends with an ellipsis")
	}
	// A name narrower than its letters is drawn with an ellipsis.
	if whole, _ := tt.Find(second); cut.W >= whole.W || cut.W < artistCutMin {
		t.Errorf("420 wide: the second artist is %.0f wide and %.0f whole, want it cut and at least %d", cut.W, whole.W, artistCutMin)
	}

	// The now-playing bar's artist line is the same line: at 622 wide its
	// cell holds the first two names, while the Library's row has room
	// for all three.
	s, tt := open(622)
	onShell(s, tt, func() {
		s.st.apply(&types.PlaybackState{Item: &track, IsPlaying: true, RepeatState: "off"}, testNow(tt))
	})
	settle(tt)
	shot(t, tt, "bar-artists-ellipsis-622")
	seen := map[string]int{}
	for _, x := range tt.Texts() {
		seen[x]++
	}
	// A link's name is on screen once: v0.11's Texts listed it twice, as
	// its label and as its text, where 1.0's lists a label naming an
	// element by what it shows as its text alone (aria.fm-gt8g).
	if seen[second] != 2 || seen[third] != 1 || seen["…"] != 1 {
		t.Errorf("622 wide: the row should show all three artists and the bar cut after the second: %q ×%d, %q ×%d, ellipsis ×%d",
			second, seen[second], third, seen[third], seen["…"])
	}

	// The window widens under a cut line: the names come back.
	_, tt = open(420)
	tt.Resize(1280, 800)
	settle(tt)
	if r, _ := tt.Find(second); r.W <= cut.W || !has(tt, third) || tt.HasText("…") {
		t.Errorf("after widening from 420 to 1280 the line is still cut: %q", tt.Texts())
	}
}

// An explicit song's E follows its title, in the title's own cell, and no
// column after it moves: the album, the heart and the duration stand where
// they do on a plain row. The E had a flex item of its own ahead of the
// heart on rows with no artist line, so it took its width out of the
// space the title and album cells share and moved the album over by half
// of it (aria.fm-0hrx.32).
func TestAnExplicitSongsEFollowsItsTitleAndMovesNoColumn(t *testing.T) {
	long := "A Title Long Enough To Run Out Of Its Cell Before The Album Column Begins, And Then Some More Words"
	for _, w := range []int{1280, 900} {
		// Each stage has one explicit song, so Find gives its E.
		for _, title := range []string{"Marked Song", long} {
			plain := rowTrack(0, "Plain Song", "Plain Album")
			plain.DurationMs = 201_000
			marked := rowTrack(1, title, "Marked Album")
			marked.DurationMs = 202_000
			marked.Explicit = true
			_, tt, _ := popularRows(t, w, 900, plain, marked)
			name := "row-explicit-columns-" + itoa(w)
			if title == long {
				name += "-long"
			}
			shot(t, tt, name)
			find := func(s string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(s)
				if !ok {
					t.Fatalf("%d: no %q among %q", w, s, tt.Texts())
				}
				return r
			}
			pa, ma := find("Plain Album"), find("Marked Album")
			if pa.X != ma.X {
				t.Errorf("%d wide: the album column is at x=%v on a plain row, %v on an explicit one (%q)", w, pa.X, ma.X, title)
			}
			pd, md := find("3:21"), find("3:22")
			if pd.X+pd.W != md.X+md.W {
				t.Errorf("%d wide: the duration ends at x=%v on a plain row, %v on an explicit one", w, pd.X+pd.W, md.X+md.W)
			}
			e := find("explicit")
			// The row's label is "<title>, explicit", so the bare title
			// finds the title's link, which is as wide as its text: the E
			// starts a small gap after it, on its first line.
			tr := find(title)
			if gap := e.X - (tr.X + tr.W); gap < explicitGap-0.5 || gap > explicitGap+0.5 {
				t.Errorf("%d wide: the E is at x=%v, %v after the title's end (%v), want %v", w, e.X, gap, tr.X+tr.W, explicitGap)
			}
			if mid := e.Y + e.H/2; mid < tr.Y || mid > tr.Y+20 {
				t.Errorf("%d wide: the E is centered at y=%v, off the title's first line from %v", w, mid, tr.Y)
			}
			// A title too long for its cell gives way to the E: the E is
			// drawn whole, before the album column.
			if e.W < 14 || e.X+e.W > ma.X {
				t.Errorf("%d wide: the E is at x=%v..%v, the album at %v", w, e.X, e.X+e.W, ma.X)
			}
		}
	}
}

// In a narrow page the title keeps a readable width, on one line: the
// album column, then the plays, then add-to-queue give way before the
// title is squeezed below titleMin, and a wrapping title stops wrapping
// rather than breaking a word over lines. The owner's ~340-wide page
// wrapped titles letter by letter ("I-", "DA-RK…") beside a full heart,
// plays and duration (aria.fm-0hrx.32).
func TestANarrowRowKeepsItsTitleReadable(t *testing.T) {
	const title = "Darker Than The Night Sky Above Us"
	for _, tc := range []struct {
		w    int
		mode string
	}{
		{520, ""},         // the rail: a page about 464 wide
		{800, "expanded"}, // md with the sidebar out: a 576 page, album column and all
		{1280, ""},        // room for everything: the album stays
	} {
		marked := rowTrack(0, title, "Long Album")
		marked.Explicit = true
		s, tt, _ := popularRows(t, tc.w, 900, marked, rowTrack(2, "Short", ""))
		if tc.mode != "" {
			onShell(s, tt, func() { s.sidebarMode = tc.mode })
			settle(tt)
		}
		shot(t, tt, "row-narrow-"+itoa(tc.w)+tc.mode)
		tr, ok := tt.Find(title)
		if !ok {
			t.Fatalf("%d: no title among %q", tc.w, tt.Texts())
		}
		if tr.W < titleMin-0.5 {
			t.Errorf("%d %s: the title is %v wide, under %v", tc.w, tc.mode, tr.W, titleMin)
		}
		if tr.H > 24 {
			t.Errorf("%d %s: the title is %v tall: it wrapped", tc.w, tc.mode, tr.H)
		}
		e, ok := tt.Find("explicit")
		if !ok || e.X < tr.X+tr.W {
			t.Errorf("%d %s: the E at %v is not after the title ending at %v", tc.w, tc.mode, e, tr.X+tr.W)
		}
		d, ok := tt.Find(fmtTime(marked.DurationMs))
		if !ok || d.X < e.X+e.W {
			t.Errorf("%d %s: the duration at %v is not after the E at %v", tc.w, tc.mode, d, e)
		}
		if tc.w == 1280 && !tt.HasText("Long Album") {
			t.Errorf("1280: the album column gave way with room to spare: %q", tt.Texts())
		}
	}
}

// The playing row's title is the page's white, not the accent, and casts
// the shadow its edge bar and eq bars do, so it reads over a photo-backed
// page (aria.fm-ewbl). Its title's ink is the theme's foreground, and
// under it is a shade darker than the row's own wash: the shadow.
func TestPlayingRowTitleIsWhiteWithAShadow(t *testing.T) {
	s, tt, _ := newTestShell(t, 1100, 800, false)
	row, ok := tt.Find("Pale Moonlight")
	if !ok {
		t.Fatalf("no playing row: %q", tt.Texts())
	}
	shot(t, tt, "playing-row-title")
	title := ui.Rect{X: row.X, Y: row.Y, W: row.W * 0.45, H: row.H}
	if !inkIn(tt, title, s.k.Foreground) {
		t.Errorf("the playing row's title is not drawn in the foreground %v", s.k.Foreground)
	}
	if inkIn(tt, ui.Rect{X: row.X + 40, Y: row.Y, W: row.W*0.45 - 40, H: row.H}, s.k.Primary) {
		t.Errorf("the playing row's title is still drawn in the accent %v", s.k.Primary)
	}
	// The title's own box: from its first to its last column of
	// foreground ink. A cover or the eq bars beside it are dark in their
	// own right and would pass for a shadow.
	img, fg := tt.Image(), toRGBA(s.k.Foreground)
	x0, x1, y0, y1 := 1<<30, -1, 1<<30, -1
	for y := int(title.Y); y < int(title.Y+title.H); y++ {
		for x := int(title.X); x < int(title.X+title.W); x++ {
			if closeTo(img.RGBAAt(x, y), fg) {
				x0, x1, y0, y1 = min(x0, x), max(x1, x), min(y0, y), max(y1, y)
			}
		}
	}
	if x1 < 0 {
		t.Fatalf("no foreground ink in the title box %v", title)
	}
	wash := img.RGBAAt(x1+12, (y0+y1)/2)
	darkest := 255
	for y := y0; y <= y1+3; y++ {
		for x := x0; x <= x1+1; x++ {
			if c := img.RGBAAt(x, y); int(c.R) < darkest {
				darkest = int(c.R)
			}
		}
	}
	t.Logf("title ink x %d-%d y %d-%d, darkest red %d, wash %v", x0, x1, y0, y1, darkest, wash)
	if darkest >= int(wash.R)-4 {
		t.Errorf("no shadow under the playing row's title: darkest red %d against the wash's %d", darkest, wash.R)
	}
}
